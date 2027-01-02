package apiserver

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const argsModule = routeHead + `
@route("GET", "/a")
export func a(_auth: McpIdentity, limit: int) -> string = "limit=${show(limit)}"

@route("GET", "/rec")
export func rec(_auth: McpIdentity, q: {limit: int}) -> string = "q=${show(q.limit)}"

@route("POST", "/mid")
export func mid(x: string, _auth: McpIdentity, _headers: Json) -> string = "x=${x} sub=${_auth.subject} h=${encode(_headers)}"

@route("POST", "/h2")
export func h2(_auth: McpIdentity, _headers: Json) -> string = "h=${encode(_headers)}"

@route("POST", "/two")
export func two(x: int, y: int, _auth: McpIdentity) -> string = "x=${show(x)} y=${show(y)}"
`

// What a client sends reaches the function or is a 400. It never takes the
// place of _auth or _headers and is never dropped for a zero value.
func TestRouteIdentityArguments(t *testing.T) {
	hs := routeServer(t, strings.Replace(argsModule, "\nimport", "\nimport std/json (Json, encode)\nimport", 1), Config{})
	for name, c := range map[string]struct {
		method, path, body string
		status             int
		want               string
	}{
		"query for a scalar":        {"GET", "/a?limit=5", "", 400, "limit"},
		"query record":              {"GET", "/rec?limit=5", "", 200, "q=5"},
		"no arguments":              {"GET", "/a", "", 200, "limit=0"},
		"by name":                   {"POST", "/two", `{"x":1,"y":2}`, 200, "x=1 y=2"},
		"too few in the query":      {"POST", "/two?args=1", "", 400, "1 given, 2 expected"},
		"too few in the body":       {"POST", "/two", `{"args":[1]}`, 200, "x=1 y=0"}, // as on any route
		"by position":               {"POST", "/two", `{"args":[1,2]}`, 200, "x=1 y=2"},
		"headers, scalar body":      {"POST", "/h2", `"z"`, 200, "X-Probe"},
		"headers, array body":       {"POST", "/h2", `[1]`, 200, "X-Probe"},
		"headers, query":            {"POST", "/h2?z=1", "", 200, "X-Probe"},
		"headers after a parameter": {"POST", "/mid", `"v"`, 200, "X-Probe"},
		"client _headers ignored":   {"POST", "/mid", `{"x":"v","_headers":{"Forged":"1"}}`, 200, "X-Probe"},
	} {
		req, err := http.NewRequest(c.method, hs.URL+c.path, strings.NewReader(c.body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer tok-alice")
		req.Header.Set("X-Probe", "1")
		if c.body != "" {
			req.Header.Set("Content-Type", jsonType)
		}
		st, body := sendReq(t, req)
		if st != c.status || !strings.Contains(body, c.want) || strings.Contains(body, "Forged") {
			t.Errorf("%s: %d %s, want %d with %q", name, st, body, c.status, c.want)
		}
	}
}

func sendReq(t *testing.T, req *http.Request) (int, string) {
	t.Helper()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var b strings.Builder
	if _, err := io.Copy(&b, res.Body); err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, b.String()
}

// After an edit that changes who may call a function, no surface runs the new
// code: not before the reload is processed, and not after it is refused. The
// first edit empties the engine's cache, so a call would compile the file.
func TestChangedCallerRuleRunsNowhere(t *testing.T) {
	before := routeHead + `
@route("POST", "/who")
export func who(x: McpIdentity) -> string = "v1 ${x.subject}"
`
	after := strings.ReplaceAll(before, `who(x: McpIdentity) -> string = "v1 ${x.subject}"`, `who(_auth: McpIdentity) -> string = "v3 ${_auth.subject}"`)
	const id = `{"subject":"bob","client_id":"c","scopes":[]}`
	for _, processed := range []bool{false, true} {
		srv, err := identityServer(t, "routes", before, Config{MCP: true, A2A: true})
		if err != nil {
			t.Fatal(err)
		}
		hs := httptest.NewServer(srv.buildRoutes())
		path := srv.watchPaths[0]
		save := func(src string) {
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		save(before + "\n-- edited\n")
		srv.reloadFile(path)
		save(after)
		if processed {
			srv.reloadFile(path)
		}
		for surface, call := range map[string][2]string{
			"http": {"/who", `{"x":` + id + `}`},
			"a2a":  {"/a2a/", `{"jsonrpc":"2.0","id":1,"method":"tasks/send","params":{"id":"t","metadata":{"skill_id":"test.api.routes.who"},"message":{"role":"user","parts":[{"type":"data","data":{"args":[` + id + `]}}]}}}`},
			"mcp":  {"/mcp/", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"who","arguments":{"x":` + id + `}}}`},
		} {
			req, _ := http.NewRequest(http.MethodPost, hs.URL+call[0], strings.NewReader(call[1]))
			req.Header.Set("Content-Type", jsonType)
			req.Header.Set("Accept", "application/json, text/event-stream")
			st, body := sendReq(t, req)
			if strings.Contains(body, "v3") || !strings.Contains(body, "restart the server") {
				t.Errorf("processed=%v %s: %d %s", processed, surface, st, body)
			}
		}
		hs.Close()
	}
}

// Every run of an export goes through Server.call, which refuses a module that
// needs a restart.
func TestEngineCalledInOnePlace(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no source files: %v", err)
	}
	engineCall := regexp.MustCompile(`engine\.Call\w*\([^)]`)
	var found []string
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(f, "_test.go") && engineCall.Match(src) {
			found = append(found, f)
		}
	}
	if !slices.Equal(found, []string{"route_identity.go"}) {
		t.Errorf("the engine is called outside Server.call: %v", found)
	}
}
