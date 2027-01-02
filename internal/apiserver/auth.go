package apiserver

import (
	"crypto/subtle"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/httpjson"
	"log"
	"net/http"
	"strings"
)

// authMiddleware wraps a handler with API key authentication.
// If no API key is configured (apiKeyHeader or apiKeyEnv is empty), returns the handler unchanged.
// Routes declared under /api/_ (meta, health) and /.well-known/ (discovery) bypass auth.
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
		// The matched route decides, not the request path: a wildcard, "/" or
		// "/api/" route also receives paths under the open prefixes.
		if strings.HasPrefix(r.Pattern, "/api/_") ||
			strings.HasPrefix(r.Pattern, "/.well-known/") {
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
