package api

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/FadhlanHawali/lajurops/internal/config"
)

// securityHeaders limits what a page of the app may load and who may embed
// it, so that a script or frame that shouldn't be there does nothing.
func securityHeaders(cfg config.Config) func(http.Handler) http.Handler {
	// keycloak-js talks to Keycloak from the page and checks for its cookies
	// in a frame.
	keycloak := ""
	if kc, _, ok := cfg.KeycloakURLAndRealm(); ok {
		if u, err := url.Parse(kc); err == nil && u.Host != "" {
			keycloak = " " + u.Scheme + "://" + u.Host
		}
	}
	csp := strings.Join([]string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob: https: http:", // images in Markdown can be anywhere
		"font-src 'self' data:",
		"connect-src 'self'" + keycloak,
		"frame-src 'self'" + keycloak,
		"frame-ancestors 'none'",
		"form-action 'self'" + keycloak,
		"base-uri 'self'",
		"object-src 'none'",
	}, "; ")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", csp)
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			if strings.HasPrefix(r.URL.Path, "/api/") {
				h.Set("Cache-Control", "no-store")
			}
			next.ServeHTTP(w, r)
		})
	}
}
