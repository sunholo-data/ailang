package apiserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const keyedRoutesModule = `module test/api/routes

@route("GET", "/")
export func root() -> string = "ran"

@route("GET", "/api/{tenant}/reset")
export func tenant() -> string = "ran"

@route("GET", "/.well-known/mine")
export func known() -> string = "ran"

@route("GET", "/api/_mine")
export func mine() -> string = "ran"
`

// The API key is skipped only by routes declared under an open prefix, not by
// requests that merely start with one.
func TestAPIKeyFollowsTheRoute(t *testing.T) {
	t.Setenv("TEST_ROUTE_KEY", "k")
	srv, err := identityServer(t, "routes", keyedRoutesModule, Config{APIKeyHeader: "X-Key", APIKeyEnv: "TEST_ROUTE_KEY", A2A: true})
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.buildRoutes())
	t.Cleanup(hs.Close)
	for path, want := range map[string]int{
		"/": 401, "/other": 401, "/.well-known/other": 401,
		"/api/acme/reset": 401, "/api/_x/reset": 401, "/api/_x": 401,
		"/.well-known/mine": 200, "/api/_mine": 200,
		"/api/_health": 200, "/api/_meta/modules": 200, "/.well-known/agent-card.json": 200,
	} {
		if code, body := httpDo(t, http.MethodGet, hs.URL+path, ""); code != want {
			t.Errorf("GET %s without a key = %d, want %d: %.200s", path, code, want, body)
		}
	}
	for _, path := range []string{"/", "/api/_x/reset", "/.well-known/other"} {
		req, _ := http.NewRequest(http.MethodGet, hs.URL+path, nil)
		req.Header.Set("X-Key", "k")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s with the key = %d", path, resp.StatusCode)
		}
	}
}
