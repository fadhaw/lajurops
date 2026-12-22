package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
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

// Who may call which on-call endpoint, and what they get to see.
func TestOnCallAccess(t *testing.T) {
	url := os.Getenv("PLANNER_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PLANNER_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := store.New(pool)
	if set, err := st.OnCallSettings(ctx, false); err != nil {
		t.Fatal(err)
	} else if set.Configured {
		t.Skip("this database already has an on-call schedule")
	}

	suffix := fmt.Sprint(time.Now().UnixNano())
	user := func(name string, admin bool) auth.Principal {
		sub := "itest-oca-" + name + "-" + suffix
		u, err := st.UpsertUser(ctx, sub, name+suffix, "", name)
		if err != nil {
			t.Fatal(err)
		}
		return auth.Principal{User: u, Sub: sub, IsAdmin: admin}
	}
	admin, m1, m2, other := user("admin", true), user("one", false), user("two", false), user("other", false)
	var teams []string
	t.Cleanup(func() {
		for _, table := range []string{"oncall_days", "oncall_members", "oncall_teams", "oncall_settings"} {
			pool.Exec(ctx, `DELETE FROM `+table)
		}
		for _, w := range teams {
			st.DeleteWorkspace(ctx, w)
		}
		pool.Exec(ctx, `DELETE FROM users WHERE keycloak_sub LIKE $1`, "itest-oca-%-"+suffix)
	})
	for i := range 3 {
		w, err := st.CreateWorkspace(ctx, store.WorkspaceInput{Key: fmt.Sprintf("P%c%s", 'A'+i, suffix[len(suffix)-6:]), Name: "team"}, "")
		if err != nil {
			t.Fatal(err)
		}
		teams = append(teams, w.ID)
	}

	// Keycloak is not configured: nothing here may need it.
	a := &API{cfg: config.Config{DefaultWorkspaceRole: "viewer"}, store: st}
	var as auth.Principal
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(auth.WithPrincipal(req.Context(), as)))
		})
	})
	a.routes(r)
	call := func(p auth.Principal, method, path string, body any, want int) string {
		t.Helper()
		as = p
		var buf bytes.Buffer
		if body != nil {
			json.NewEncoder(&buf).Encode(body)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, path, &buf))
		if rec.Code != want {
			t.Errorf("%s %s as %s: status %d, want %d: %s", method, path, p.DisplayName, rec.Code, want, rec.Body)
		}
		return strings.TrimSpace(rec.Body.String())
	}
	has := func(what, body, part string) {
		t.Helper()
		if !strings.Contains(body, part) {
			t.Errorf("%s: %s\ndoesn't contain %s", what, body, part)
		}
	}

	// Not set up yet: everyone gets answers, only admins can set it up.
	has("days", call(m1, "GET", "/oncall/days", nil, 200), `"configured":false,"tz":"Asia/Jakarta","source":"excel","pasted_at":null,"pasted_by":null,"teams":[],"days":[]`)
	if got := call(m1, "GET", "/oncall/clashes", nil, 200); got != "[]" {
		t.Errorf("clashes = %s", got)
	}
	has("settings", call(m1, "GET", "/oncall/settings", nil, 200), `"teams":[],"pic4":[],"pic5_id":null,"suggested":null`)
	has("admin's settings", call(admin, "GET", "/oncall/settings", nil, 200), `"suggested":{`)
	members := func(list ...auth.Principal) []map[string]any {
		out := []map[string]any{}
		for _, p := range list {
			out = append(out, map[string]any{"user_id": p.ID, "active": true})
		}
		return out
	}
	settings := map[string]any{"source": "excel", "tz": "UTC", "turn_days": 3, "min_rest": 2, "pic4": members(), "pic5_id": nil, "teams": []map[string]any{
		{"workspace_id": teams[0], "members": members(m1, m2)}, {"workspace_id": teams[1], "members": members(other)}, {"workspace_id": teams[2], "members": members()}}}
	call(m1, "PUT", "/oncall/settings", settings, 403)
	has("saved settings", call(admin, "PUT", "/oncall/settings", settings, 200), `"configured":true`)
	settings["source"] = "app"
	call(admin, "PUT", "/oncall/settings", settings, 400)

	// Importing.
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }
	row := func(line, from int, people ...any) map[string]any {
		return map[string]any{"line": line, "start": day(from), "end": day(from + 2), "people": people}
	}
	in := map[string]any{"rows": []any{row(1, 5, m1.ID, other.ID, nil, nil, nil), row(2, 15, m2.ID, nil, nil, nil, nil)}, "initials": map[string]string{}, "notify": false}
	call(m1, "POST", "/oncall/import?dry_run=true", in, 403)
	call(m1, "POST", "/oncall/import", in, 403)
	has("no version", call(admin, "POST", "/oncall/import", in, 409), `"code":"oncall_changed"`)
	var pre struct{ Version string }
	json.Unmarshal([]byte(call(admin, "POST", "/oncall/import?dry_run=true", in, 200)), &pre)
	in["version"] = pre.Version
	bad := map[string]any{"rows": []any{row(1, 5, nil, nil, nil, nil, nil)}, "version": pre.Version}
	has("errors in a preview", call(admin, "POST", "/oncall/import?dry_run=true", bad, 200), `"code":"nobody"`)
	call(admin, "POST", "/oncall/import", bad, 400)
	has("import", call(admin, "POST", "/oncall/import", in, 200), `"saved":true`)
	has("schedule for members", call(other, "GET", "/oncall/days?from="+day(5)+"&to="+day(5), nil, 200), `"user_id":"`+m1.ID+`"`)
	call(m1, "GET", "/oncall/days?from=yesterday", nil, 400)

	// Clashes: m1 has work in two workspaces and can open only one of them.
	if err := st.SetUserAccess(ctx, m1.ID, map[string]string{teams[2]: "none"}); err != nil {
		t.Fatal(err)
	}
	work := func(ws, title string, n int, who auth.Principal) {
		start, _ := time.Parse(time.DateOnly, day(n))
		start = start.Add(9 * time.Hour)
		end := start.Add(time.Hour)
		if _, err := st.CreateTask(ctx, store.TaskInput{WorkspaceID: ws, Title: title, Type: "hourly", Priority: "high", StartAt: &start, EndAt: &end, AssigneeIDs: []string{who.ID}}, ""); err != nil {
			t.Fatal(err)
		}
	}
	work(teams[0], "open work", 5, m1)
	work(teams[2], "hidden work", 6, m1)
	work(teams[0], "other's work", 5, other)
	body := call(admin, "GET", "/oncall/clashes", nil, 200)
	for _, title := range []string{"open work", "hidden work", "other's work"} {
		has("admin's clashes", body, title)
	}
	body = call(m1, "GET", "/oncall/clashes", nil, 200)
	has("own clashes", body, "open work")
	if strings.Contains(body, "hidden work") || strings.Contains(body, "other's work") {
		t.Errorf("m1 sees too much: %s", body)
	}
	if got := call(m2, "GET", "/oncall/clashes", nil, 200); got != "[]" {
		t.Errorf("m2's clashes = %s", got)
	}

	// Swaps: own turns only, unless admin.
	swaps := "/oncall/swaps?turn=" + day(5) + "&pic="
	has("own swaps", call(m1, "GET", swaps+"1", nil, 200), `"user_id":"`+m2.ID+`"`)
	has("admin's swaps", call(admin, "GET", swaps+"1", nil, 200), `"user_id":"`+m2.ID+`"`)
	has("admin's swaps for a person", call(admin, "GET", swaps+"1&user="+m1.ID, nil, 200), `"user_id":"`+m2.ID+`"`)
	call(admin, "GET", swaps+"1&user="+m2.ID, nil, 404)
	call(m2, "GET", swaps+"1", nil, 403)
	call(m2, "GET", swaps+"1&user="+m1.ID, nil, 403)
	call(admin, "GET", swaps+"3", nil, 404)
	call(admin, "GET", swaps+"5", nil, 400)
	call(admin, "GET", "/oncall/swaps?turn=x&pic=1", nil, 400)
	// m2 is busy: m1 learns nothing about it.
	work(teams[0], "m2's secret", 6, m2)
	if got := call(m1, "GET", swaps+"1", nil, 200); strings.Contains(got, "secret") || strings.Contains(got, day(6)) {
		t.Errorf("swaps tell about hidden work: %s", got)
	}

	// Free teammates, for the task form: members may ask about anyone they assign.
	free := "/oncall/free?user=" + m1.ID + "&start=" + day(5)
	has("free teammates", call(other, "GET", free+"T09:00:00Z&end="+day(5)+"T10:00:00Z", nil, 200), m2.ID)
	if got := call(m1, "GET", free+"T09:00:00Z&end="+day(6)+"T09:30:00Z", nil, 200); got != "[]" {
		t.Errorf("m2 is busy on the second day, but free = %s", got)
	}
	call(m1, "GET", free+"&end=", nil, 400)

	// Initials.
	path := "/users/" + m1.ID + "/initial"
	code := "Z" + string(rune('A'+time.Now().UnixNano()/1000%26)) + string(rune('A'+time.Now().UnixNano()/26000%26))
	call(m1, "PATCH", path, map[string]any{"initial": code}, 403)
	for _, wrong := range []string{"", "ab", "abc", "ABCD", "AB1"} {
		call(admin, "PATCH", path, map[string]any{"initial": wrong}, 400)
	}
	has("set initials", call(admin, "PATCH", path, map[string]any{"initial": code}, 200), `"initial":"`+code+`"`)
	has("taken initials", call(admin, "PATCH", "/users/"+m2.ID+"/initial", map[string]any{"initial": code}, 400), code+" is already used by one")
	has("me, though the signed-in user is cached", call(m1, "GET", "/me", nil, 200), `"initial":"`+code+`"`)
	has("users", call(m2, "GET", "/users", nil, 200), `"initial":"`+code+`"`)
	call(admin, "PATCH", "/users/00000000-0000-4000-8000-000000000000/initial", map[string]any{"initial": nil}, 404)
	call(admin, "PATCH", "/users/nope/initial", map[string]any{"initial": nil}, 404)

	// The Users page gets them with the Keycloak users.
	kc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		one := map[string]any{"id": m1.Sub, "username": m1.Username, "enabled": true}
		var out any = map[string]any{"access_token": "x", "expires_in": 60}
		switch p := req.URL.Path; {
		case strings.HasSuffix(p, "/users/count"):
			out = 1
		case strings.HasSuffix(p, "/users/"+m1.Sub):
			out = one
			if req.Method == http.MethodPut {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		case strings.Contains(p, "/roles/"):
			out = []any{}
		case strings.HasSuffix(p, "/users"):
			out = []any{one}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	}))
	defer kc.Close()
	a.kc, a.auth = keycloak.New(kc.URL, "test", "client", "secret", kc.Client()), &auth.Authenticator{}
	want := `"user_id":"` + m1.ID + `","initial":"` + code + `"`
	has("admin's user list", call(admin, "GET", "/admin/users", nil, 200), want)
	has("one user", call(admin, "PATCH", "/admin/users/"+m1.Sub, map[string]any{}, 200), want)
	has("cleared initials", call(admin, "PATCH", path, map[string]any{"initial": nil}, 200), `"initial":null`)

	has("deleting a team's workspace", call(admin, "DELETE", "/workspaces/"+teams[0], nil, 400), "on-call teams")
}
