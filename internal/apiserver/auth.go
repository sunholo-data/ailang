package apiserver

import (
	"crypto/subtle"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/httpjson"
	"log"
	"net/http"
	"strings"
)

// apiKeyExempt reports whether path answers without the service's API key.
func apiKeyExempt(path string) bool {
	return strings.HasPrefix(path, "/api/_") || strings.HasPrefix(path, "/.well-known/")
}

// authMiddleware wraps a handler with API key authentication.
// If no API key is configured (apiKeyHeader or apiKeyEnv is empty), returns the handler unchanged.
// Requests to meta/health endpoints (/api/_*) and discovery (/.well-known/*) bypass auth.
// /api/*, custom @route handlers, /mcp/, and /a2a/ are gated when an API key is configured.
func (s *Server) authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	if s.apiKeyHeader == "" || s.apiKeyEnv == "" {
		return next // no auth configured
	}

	expected := config.Raw(s.apiKeyEnv)
	if expected == "" {
		log.Fatalf("serve-api: --api-key-env %q is set but the environment variable is empty or not defined", s.apiKeyEnv)
	}

	return func(w http.ResponseWriter, r *http.Request) {
		// Exempt meta, health, and well-known discovery endpoints from auth
		if apiKeyExempt(r.URL.Path) {
			next(w, r)
			return
		}

		// Check the configured header
		key := r.Header.Get(s.apiKeyHeader)

		// Also accept standard Authorization: Bearer <token>
		if key == "" {
			authHeader := r.Header.Get("Authorization")
			if strings.HasPrefix(authHeader, "Bearer ") {
				key = strings.TrimPrefix(authHeader, "Bearer ")
			}
		}

		if key == "" || subtle.ConstantTimeCompare([]byte(key), []byte(expected)) != 1 {
			httpjson.Write(w, http.StatusUnauthorized, FunctionCallResponse{
				Error: "unauthorized: invalid or missing API key",
			})
			return
		}

		next(w, r)
	}
}
