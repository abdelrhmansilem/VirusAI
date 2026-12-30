package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// --- utils ---

// defaultCORSOrigins is the exact allowlist of engine origins (scheme+host+port)
// permitted to make credentialed cross-origin requests. Same-origin requests
// carry no Origin header and are never filtered. Port 3000 is intentionally NOT
// trusted by default (cwe-942): operators running a separate dev server can opt
// in via VIRUSAI_CORS_ORIGINS.
var defaultCORSOrigins = []string{
	"http://localhost:8790",
	"http://127.0.0.1:8790",
}

// VIRUSAI_CORS_ORIGINS extends the default allowlist with a comma-separated set
// of literal origins (e.g. "http://host:8080, https://dev.example:3000");
// surrounding spaces are trimmed. Comparison is literal on scheme+host+port,
// with the host compared case-insensitively. No ACAO header is emitted for a
// non-allowed origin.
func corsAllowedOrigin(origin string) bool {
	got, err := url.Parse(origin)
	if err != nil || got.Host == "" || (got.Scheme != "http" && got.Scheme != "https") {
		return false
	}
	allowed := append([]string(nil), defaultCORSOrigins...)
	if extra := strings.TrimSpace(os.Getenv("VIRUSAI_CORS_ORIGINS")); extra != "" {
		for _, o := range strings.Split(extra, ",") {
			if o = strings.TrimSpace(o); o != "" {
				allowed = append(allowed, o)
			}
		}
	}
	for _, a := range allowed {
		want, err := url.Parse(a)
		if err == nil && want.Scheme == got.Scheme && strings.EqualFold(want.Host, got.Host) {
			return true
		}
	}
	return false
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && corsAllowedOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS,PATCH")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type,Authorization")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")

		// Strict-Transport-Security on HTTPS or when forwarded by a TLS-terminating proxy (FR-02)
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains; preload")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

func atoiDefault(s string, d int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return d
}
