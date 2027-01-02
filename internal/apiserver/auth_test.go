package apiserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestAuthMiddleware_NoAuth(t *testing.T) {
	s := &Server{}
	handler := s.authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest("GET", "/api/test/func", nil)
	rr := httptest.NewRecorder()
	handler(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 with no auth configured, got %d", rr.Code)
	}
}

func TestAuthMiddleware_ValidKey(t *testing.T) {
	os.Setenv("TEST_API_KEY", "secret123")
	defer os.Unsetenv("TEST_API_KEY")

	s := &Server{apiKeyHeader: "x-api-key", apiKeyEnv: "TEST_API_KEY"}
	handler := s.authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest("POST", "/api/test/func", nil)
	req.Header.Set("x-api-key", "secret123")
	rr := httptest.NewRecorder()
	handler(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 with valid key, got %d", rr.Code)
	}
}

func TestAuthMiddleware_InvalidKey(t *testing.T) {
	os.Setenv("TEST_API_KEY", "secret123")
	defer os.Unsetenv("TEST_API_KEY")

	s := &Server{apiKeyHeader: "x-api-key", apiKeyEnv: "TEST_API_KEY"}
	handler := s.authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest("POST", "/api/test/func", nil)
	req.Header.Set("x-api-key", "wrongkey")
	rr := httptest.NewRecorder()
	handler(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 with invalid key, got %d", rr.Code)
	}
}

func TestAuthMiddleware_MissingKey(t *testing.T) {
	os.Setenv("TEST_API_KEY", "secret123")
	defer os.Unsetenv("TEST_API_KEY")

	s := &Server{apiKeyHeader: "x-api-key", apiKeyEnv: "TEST_API_KEY"}
	handler := s.authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest("POST", "/api/test/func", nil)
	rr := httptest.NewRecorder()
	handler(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 with missing key, got %d", rr.Code)
	}
}

func TestAuthMiddleware_BearerToken(t *testing.T) {
	os.Setenv("TEST_API_KEY", "secret123")
	defer os.Unsetenv("TEST_API_KEY")

	s := &Server{apiKeyHeader: "x-api-key", apiKeyEnv: "TEST_API_KEY"}
	handler := s.authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest("POST", "/api/test/func", nil)
	req.Header.Set("Authorization", "Bearer secret123")
	rr := httptest.NewRecorder()
	handler(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 with Bearer token, got %d", rr.Code)
	}
}

func TestAuthMiddleware_MetaEndpointBypass(t *testing.T) {
	os.Setenv("TEST_API_KEY", "secret123")
	defer os.Unsetenv("TEST_API_KEY")

	s := &Server{apiKeyHeader: "x-api-key", apiKeyEnv: "TEST_API_KEY"}
	handler := s.authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// serve registers path as a route of its own and requests it.
	serve := func(method, path string) int {
		mux := http.NewServeMux()
		mux.HandleFunc(path, handler)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(method, path, nil))
		return rr.Code
	}

	// Meta and discovery endpoints bypass auth
	bypassPaths := []string{"/api/_health", "/api/_meta/modules", "/.well-known/agent.json"}
	for _, path := range bypassPaths {
		if code := serve("GET", path); code != http.StatusOK {
			t.Errorf("expected 200 for %s (auth bypass), got %d", path, code)
		}
	}

	// MCP and A2A invoke exported functions and must NOT bypass API key auth
	gatedPaths := []string{"/mcp/", "/mcp", "/a2a/"}
	for _, path := range gatedPaths {
		if code := serve("POST", path); code != http.StatusUnauthorized {
			t.Errorf("expected 401 for %s without API key, got %d", path, code)
		}
	}

	// Without a matched route the key is required, whatever the path.
	rr := httptest.NewRecorder()
	handler(rr, httptest.NewRequest("GET", "/api/_health", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without a matched route, got %d", rr.Code)
	}
}

func TestBuildRoutes_APIKeyProtectsMCPAndA2A(t *testing.T) {
	t.Setenv("TEST_SERVEAPI_MCP_A2A_KEY", "topsecret")

	s := New(t.TempDir(), Config{
		MCP:          true,
		A2A:          true,
		APIKeyHeader: "x-api-key",
		APIKeyEnv:    "TEST_SERVEAPI_MCP_A2A_KEY",
	})
	routes := s.buildRoutes()

	// Discovery stays open
	{
		req := httptest.NewRequest("GET", "/.well-known/agent.json", nil)
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("GET /.well-known/agent.json: want 200, got %d", rr.Code)
		}
	}

	// /mcp/, /mcp, and /a2a/ require the API key when --api-key-env is configured
	for _, path := range []string{"/mcp/", "/mcp", "/a2a/"} {
		req := httptest.NewRequest("POST", path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Errorf("POST %s without key: want 401, got %d", path, rr.Code)
		}

		// With wrong key: still 401
		reqBad := httptest.NewRequest("POST", path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		reqBad.Header.Set("Content-Type", "application/json")
		reqBad.Header.Set("x-api-key", "wrong")
		rrBad := httptest.NewRecorder()
		routes.ServeHTTP(rrBad, reqBad)
		if rrBad.Code != http.StatusUnauthorized {
			t.Errorf("POST %s with wrong key: want 401, got %d", path, rrBad.Code)
		}

		// With valid key: passes auth (status != 401)
		reqOK := httptest.NewRequest("POST", path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		reqOK.Header.Set("Content-Type", "application/json")
		reqOK.Header.Set("x-api-key", "topsecret")
		rrOK := httptest.NewRecorder()
		routes.ServeHTTP(rrOK, reqOK)
		if rrOK.Code == http.StatusUnauthorized {
			t.Errorf("POST %s with valid key: unexpectedly got 401", path)
		}
	}
}
