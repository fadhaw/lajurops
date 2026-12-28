package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FadhlanHawali/lajurops/internal/config"
	"github.com/FadhlanHawali/lajurops/internal/store"
)

type signer struct {
	key *rsa.PrivateKey
	kid string
}

func newSigner(t *testing.T, kid string) signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return signer{key, kid}
}

func (s signer) sign(t *testing.T, claims map[string]any) string {
	t.Helper()
	sig, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: s.key, KeyID: s.kid}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(claims)
	jws, err := sig.Sign(b)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := jws.CompactSerialize()
	return out
}

// jwks serves the signer's public key and counts the fetches.
func jwks(t *testing.T, s signer) (string, *atomic.Int32) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: s.key.Public(), KeyID: s.kid, Use: "sig", Algorithm: "RS256"}}})
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/certs", &n
}

// Forged tokens must not make the server fetch the signing keys each time.
func TestForgedTokensDontFloodKeycloak(t *testing.T) {
	good, forger := newSigner(t, "k1"), newSigner(t, "k1")
	stranger := signer{forger.key, "unknown"}
	url, fetches := jwks(t, good)
	k := &keySet{url: url, hc: http.DefaultClient}
	ctx := context.Background()
	if _, err := k.VerifySignature(ctx, good.sign(t, map[string]any{"a": 1})); err != nil {
		t.Fatalf("a good token: %v", err)
	}
	for i := range 50 {
		s := forger
		if i%2 == 0 {
			s = stranger
		}
		if _, err := k.VerifySignature(ctx, s.sign(t, map[string]any{"i": i})); err == nil {
			t.Fatal("a forged token was accepted")
		}
	}
	if n := fetches.Load(); n != 1 {
		t.Errorf("keys fetched %d times for 50 forged tokens, want 1", n)
	}
	// A new key (rotation) is picked up once the interval has passed.
	k.fetched = time.Now().Add(-keysEvery)
	k.mu.Lock()
	k.keys = nil
	k.mu.Unlock()
	if _, err := k.VerifySignature(ctx, good.sign(t, map[string]any{"a": 2})); err != nil {
		t.Errorf("after rotation: %v", err)
	}
}

func TestKeysUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	k := &keySet{url: srv.URL, hc: http.DefaultClient}
	tok := newSigner(t, "k").sign(t, map[string]any{})
	for range 2 { // the second is answered from the remembered failure
		if _, err := k.VerifySignature(context.Background(), tok); err == nil || !keysUnavailable(err) {
			t.Errorf("err = %v, want keys unavailable", err)
		}
	}
}

// Runs against a real, migrated database (see internal/store's integration tests).
func TestMiddleware(t *testing.T) {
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
	key := newSigner(t, "k1")
	jwksURL, _ := jwks(t, key)
	const issuer = "http://localhost:8081/realms/lajurops"
	a := New(ctx, config.Config{OIDCIssuer: issuer, OIDCJWKSURL: jwksURL, OIDCClientID: "lajurops", AdminRole: "lajurops-admin"}, st, http.DefaultClient)

	sub := fmt.Sprintf("itest-auth-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE keycloak_sub = $1`, sub)
		pool.Exec(ctx, `DELETE FROM token_revocations WHERE keycloak_sub = $1`, sub)
	})
	var got Principal
	h := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = From(r.Context()) }))
	call := func(raw string) (int, string) {
		req := httptest.NewRequest("GET", "/api/me", nil)
		req.Header.Set("Authorization", "Bearer "+raw)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	token := func(iat time.Time, change map[string]any) string {
		c := map[string]any{"iss": issuer, "sub": sub, "aud": "account", "azp": "lajurops", "typ": "Bearer", "preferred_username": sub,
			"iat": iat.Unix(), "exp": iat.Add(15 * time.Minute).Unix(), "realm_access": map[string]any{"roles": []string{"lajurops-admin"}}}
		for k, v := range change {
			if v == nil {
				delete(c, k)
			} else {
				c[k] = v
			}
		}
		return key.sign(t, c)
	}
	active := func() (ok bool) {
		pool.QueryRow(ctx, `SELECT active AND deleted_at IS NULL FROM users WHERE keycloak_sub = $1`, sub).Scan(&ok)
		return
	}

	old := token(time.Now().Add(-time.Minute), nil)
	if code, body := call(old); code != 200 || !got.IsAdmin {
		t.Fatalf("a valid admin token: %d %s", code, body)
	}

	// Signed by Keycloak, but not an access token for this app.
	for name, change := range map[string]map[string]any{
		"ID token": {"typ": "ID", "aud": "lajurops"}, "no typ": {"typ": nil}, "other client": {"azp": "other"}, "no azp": {"azp": nil},
	} {
		if code, body := call(token(time.Now(), change)); code != 401 {
			t.Errorf("%s: %d %s, want 401", name, code, body)
		}
	}
	// What a stranger is told doesn't say where Keycloak is.
	if code, body := call(newSigner(t, "x").sign(t, map[string]any{"iss": issuer, "exp": time.Now().Add(time.Hour).Unix()})); code != 401 || strings.Contains(body, "http") {
		t.Errorf("forged token: %d %s", code, body)
	}

	// Each of these ends the old token, cached identity or not, and it can't
	// make the user active again; a token issued later can.
	for name, revoke := range map[string]func() error{
		"disabled": func() error { return st.SyncUser(ctx, sub, sub, "", "", false) },
		"deleted":  func() error { return st.MarkDeleted(ctx, sub) },
		"demoted":  func() error { return st.RevokeTokens(ctx, sub) },
	} {
		if err := revoke(); err != nil {
			t.Fatal(err)
		}
		was := active()
		for _, cached := range []bool{true, false} {
			if !cached {
				a.Forget(sub)
			}
			if code, body := call(old); code != 401 || !strings.Contains(body, `"token_revoked"`) {
				t.Errorf("%s (cached %v): %d %s, want 401 token_revoked", name, cached, code, body)
			}
		}
		if active() != was {
			t.Errorf("%s: a revoked token changed the user", name)
		}
		if code, body := call(token(time.Now().Add(2*time.Second), nil)); code != 200 || !active() {
			t.Errorf("%s: a newer token: %d %s, active %v", name, code, body, active())
		}
	}
	// Even once the user is removed for good.
	st.MarkDeleted(ctx, sub)
	pool.Exec(ctx, `DELETE FROM users WHERE keycloak_sub = $1`, sub)
	a.Forget(sub)
	if code, _ := call(old); code != 401 {
		t.Errorf("a removed user's token: %d, want 401", code)
	}
	var n int
	if pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE keycloak_sub = $1`, sub).Scan(&n); n != 0 {
		t.Error("a removed user came back")
	}
}
