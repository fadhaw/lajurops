package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FadhlanHawali/lajurops/internal/auth"
	"github.com/FadhlanHawali/lajurops/internal/config"
	"github.com/FadhlanHawali/lajurops/internal/keycloak"
	"github.com/FadhlanHawali/lajurops/internal/store"
)

func TestIsPublicAddress(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "0.1.2.3",
		"192.0.0.8", "198.18.0.1", "240.0.0.1", "255.255.255.255", "224.0.0.1", "::1", "::", "fe80::1", "fe80::1%eth0", "fc00::1", "fec0::1",
		"::ffff:10.0.0.1", "::ffff:127.0.0.1", "::7f00:1", "64:ff9b::a9fe:a9fe", "64:ff9b:1::1", "2002:7f00:1::", "2001::1", "ff02::1"} {
		if isPublicAddress(netip.MustParseAddr(s)) {
			t.Errorf("%s counts as public", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "1.1.1.1", "140.82.112.3", "::ffff:8.8.8.8", "2606:4700::1111", "2a00:1450:4001::1"} {
		if !isPublicAddress(netip.MustParseAddr(s)) {
			t.Errorf("%s counts as internal", s)
		}
	}
}

// A value that can't be encoded is an error, not an empty 200.
func TestWriteJSONReportsFailure(t *testing.T) {
	rec := httptest.NewRecorder()
	writeJSON(rec, http.StatusOK, math.Inf(1))
	if rec.Code != 500 || !json.Valid(rec.Body.Bytes()) {
		t.Errorf("%d %q, want a JSON 500", rec.Code, rec.Body)
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := securityHeaders(config.Config{OIDCIssuer: "https://sso.example.com/auth/realms/x"})(http.NotFoundHandler())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/x", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "connect-src 'self' https://sso.example.com;") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("CSP = %s", csp)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("headers = %v", rec.Header())
	}
}

// fakeKC is a Keycloak with users that can be changed, recording calls.
type fakeKC struct {
	enabled, admin map[string]bool
	profile        map[string]keycloak.User
	calls          []string
}

func (f *fakeKC) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/token") {
		json.NewEncoder(w).Encode(map[string]any{"access_token": "t", "expires_in": 300})
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/admin/realms/r/")
	f.calls = append(f.calls, r.Method+" "+p)
	seg := strings.Split(p, "/")
	role := []keycloak.Role{{ID: "rid", Name: "lajurops-admin"}}
	switch {
	case p == "roles/lajurops-admin":
		json.NewEncoder(w).Encode(role[0])
	case p == "roles/lajurops-admin/users":
		out := []keycloak.User{}
		for id := range f.admin {
			out = append(out, keycloak.User{ID: id})
		}
		json.NewEncoder(w).Encode(out)
	case seg[0] == "users" && len(seg) >= 2:
		id := seg[1]
		if _, ok := f.enabled[id]; !ok {
			w.WriteHeader(404)
			return
		}
		switch {
		case r.Method == "DELETE" && len(seg) == 2:
			delete(f.enabled, id)
		case r.Method == "PUT" && len(seg) == 2:
			var u keycloak.User
			json.NewDecoder(r.Body).Decode(&u)
			f.enabled[id] = u.Enabled
		case r.Method == "DELETE" && strings.HasSuffix(p, "role-mappings/realm"):
			delete(f.admin, id)
		case r.Method == "GET" && strings.HasSuffix(p, "/composite"):
			if !f.admin[id] {
				role = nil
			}
			json.NewEncoder(w).Encode(role)
		case r.Method == "GET":
			u := f.profile[id]
			u.Enabled = f.enabled[id]
			json.NewEncoder(w).Encode(u)
		}
	}
}

// Runs against a real, migrated database (see internal/store's integration tests).
func TestAdminAndPrivacy(t *testing.T) {
	url := os.Getenv("PLANNER_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PLANNER_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := store.New(pool)
	kc := &fakeKC{enabled: map[string]bool{}, admin: map[string]bool{}, profile: map[string]keycloak.User{}}
	srv := httptest.NewServer(kc)
	defer srv.Close()
	cfg := config.Config{DefaultWorkspaceRole: "none", AdminRole: "lajurops-admin", AuthDisabled: true}
	a := &API{cfg: cfg, store: st, auth: auth.New(ctx, cfg, st, nil), kc: keycloak.New(srv.URL, "r", "c", "s", http.DefaultClient)}

	suffix := fmt.Sprint(time.Now().UnixNano())
	user := func(name string, admin bool) auth.Principal {
		sub := "itest-" + name + "-" + suffix
		u, err := st.UpsertUser(ctx, sub, name+suffix, name+"@example.com", name)
		if err != nil {
			t.Fatal(err)
		}
		kc.enabled[sub] = true
		kc.profile[sub] = keycloak.User{ID: sub, Username: name + suffix, Email: name + "@example.com", FirstName: name}
		if admin {
			kc.admin[sub] = true
		}
		t.Cleanup(func() {
			pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, u.ID)
			pool.Exec(ctx, `DELETE FROM token_revocations WHERE keycloak_sub = $1`, sub)
		})
		return auth.Principal{User: u, Sub: sub, IsAdmin: admin}
	}
	var as auth.Principal
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(auth.WithPrincipal(req.Context(), as)))
		})
	})
	a.routes(r)
	call := func(p auth.Principal, method, path, body string) (int, string) {
		as = p
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewBufferString(body)))
		return rec.Code, rec.Body.String()
	}
	revoked := func(p auth.Principal) bool {
		ok, err := st.TokenRevoked(ctx, p.Sub, time.Now().Add(-time.Second))
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	boss, second, bob := user("boss", true), user("second", true), user("bob", false)
	ed, outsider := user("ed", false), user("outsider", false)

	// Saving a profile doesn't sign anyone out; taking something away does.
	if code, body := call(boss, "PATCH", "/admin/users/"+bob.Sub, `{"first_name":"Bob","is_admin":false,"enabled":true}`); code != 200 || revoked(bob) {
		t.Errorf("editing a profile: %d %s, revoked %v", code, body, revoked(bob))
	}
	if code, body := call(boss, "PATCH", "/admin/users/"+second.Sub, `{"is_admin":false}`); code != 200 || !revoked(second) {
		t.Errorf("demoting: %d %s, revoked %v", code, body, revoked(second))
	}
	// second's principal still says admin, like a token issued before.
	if code, _ := call(second, "GET", "/admin/users/removed", ""); code != 403 {
		t.Errorf("a demoted admin's old token on an admin route: %d, want 403", code)
	}
	if code, body := call(boss, "PATCH", "/admin/users/"+bob.Sub, `{"password":"new-password"}`); code != 200 || !revoked(bob) ||
		!slices.Contains(kc.calls, "POST users/"+bob.Sub+"/logout") {
		t.Errorf("resetting a password: %d %s, revoked %v, calls %v", code, body, revoked(bob), kc.calls)
	}
	if code, _ := call(boss, "PATCH", "/admin/users/"+bob.Sub, `{"password":"short","enabled":false}`); code != 400 || !kc.enabled[bob.Sub] {
		t.Errorf("a refused password must not apply the rest: %d", code)
	}
	if code, _ := call(boss, "DELETE", "/admin/users/"+ed.Sub+"x", ""); code != 404 {
		t.Errorf("deleting nobody: %d, want 404", code)
	}
	kc.enabled[boss.Sub] = false
	if code, _ := call(boss, "GET", "/admin/users/removed", ""); code != 403 {
		t.Errorf("an admin disabled in Keycloak: %d, want 403", code)
	}
	kc.enabled[boss.Sub] = true

	// Email addresses are for admins; without a workspace, there's only you.
	key := "SE" + suffix[len(suffix)-6:]
	ws, err := st.CreateWorkspace(ctx, store.WorkspaceInput{Key: key, Name: key}, boss.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workspaces WHERE key LIKE $1`, key+"%") })
	if err := st.SetUserAccess(ctx, ed.ID, map[string]string{ws.ID: "editor"}); err != nil {
		t.Fatal(err)
	}
	if _, body := call(boss, "GET", "/users", ""); !strings.Contains(body, "bob@example.com") {
		t.Error("an admin doesn't see email addresses")
	}
	if _, body := call(ed, "GET", "/users", ""); strings.Contains(body, "bob@example.com") || !strings.Contains(body, "bob"+suffix) || !strings.Contains(body, "ed@example.com") {
		t.Errorf("a member's user list: %s", body)
	}
	var list []store.User
	_, body := call(outsider, "GET", "/users", "")
	if json.Unmarshal([]byte(body), &list); len(list) != 1 || list[0].ID != outsider.ID {
		t.Errorf("a member without a workspace sees %d users", len(list))
	}

	// One bad date must not empty everybody's lists.
	if code, body := call(ed, "POST", "/tasks", `{"workspace_id":"`+ws.ID+`","title":"x","type":"daily","end_at":"9999-12-31T23:00:00-10:00"}`); code != 400 {
		t.Errorf("a date in the year 10000: %d %s, want 400", code, body)
	}
	if code, body := call(ed, "GET", "/search?q="+strings.Repeat("a+", 200), ""); code != 400 {
		t.Errorf("a 400-character search: %d %s, want 400", code, body)
	}

	// An editor's backup can't put words in someone's mouth.
	doc := `{"format":"lajurops-workspace","version":1,"workspace":{"key":"` + key + `X","name":"x"},
		"users":[{"ref":"b","username":"boss` + suffix + `","display_name":"The Boss"},{"ref":"e","username":"ed` + suffix + `"}],
		"tasks":[{"ref":"t","number":1,"title":"t","type":"daily","status":"todo","priority":"medium","reporter":"b"}],
		"comments":[{"task":"t","author":"b","body":"Approved by me","created_at":"2026-01-01T00:00:00Z"},{"task":"t","author":"e","body":"mine","created_at":"2026-01-02T00:00:00Z"}]}`
	for _, c := range []struct {
		by    auth.Principal
		trust bool
	}{{ed, false}, {boss, true}} {
		code, body := call(c.by, "POST", "/workspaces/import", doc)
		var res store.ImportResult
		if json.Unmarshal([]byte(body), &res); code != 201 || res.Workspace == nil {
			t.Fatalf("import: %d %s", code, body)
		}
		tasks, _ := st.ListTasks(ctx, store.TaskFilter{WorkspaceID: res.Workspace.ID})
		cs, err := st.ListComments(ctx, tasks[0].ID)
		if err != nil || len(cs) != 2 {
			t.Fatalf("comments = %v, %v", cs, err)
		}
		if kept := cs[0].AuthorID != nil; kept != c.trust || !cs[0].Imported || cs[0].ImportedAuthor != "The Boss" {
			t.Errorf("trust %v: someone else's comment = %+v", c.trust, cs[0])
		}
		if cs[1].AuthorID == nil || *cs[1].AuthorID != ed.ID {
			t.Errorf("trust %v: ed's own comment = %+v", c.trust, cs[1])
		}
		if kept := tasks[0].ReporterID != nil; kept != c.trust {
			t.Errorf("trust %v: reporter kept = %v", c.trust, kept)
		}
		if err := st.DeleteWorkspace(ctx, res.Workspace.ID); err != nil {
			t.Fatal(err)
		}
	}
}
