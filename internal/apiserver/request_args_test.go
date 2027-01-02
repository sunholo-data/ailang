package apiserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const requestArgsModule = `module test/api/routes

import std/json (Json, encode)

@raw
@route("POST", "/hook")
export func hook(req: {body: string, headers: Json, method: string, path: string, query: Json}) -> string = "hook ${encode(req.headers)}"

@raw
export func loose(req: {body: string, headers: Json, method: string, path: string, query: Json}) -> string = "loose ${encode(req.headers)}"

@raw
@route("POST", "/ask")
export func ask(req: string) -> string = req

export func hdr(_headers: string) -> string = _headers

export func last(x: string, _headers: Json) -> string = "last ${x} ${encode(_headers)}"

export func first(_headers: Json, x: string) -> string = "first ${x} ${encode(_headers)}"

export func plain(x: string) -> string = "plain ${x}"
`

func requestArgsServer(t *testing.T, cfg Config) *httptest.Server {
	t.Helper()
	srv, err := identityServer(t, "routes", requestArgsModule, cfg)
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.buildRoutes())
	t.Cleanup(hs.Close)
	return hs
}

func rawPost(t *testing.T, url, body string) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("X-Real", "1")
	req.Header.Set(identityHeader, "client")
	req.Header.Set(admittedHeader, "client")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var b strings.Builder
	if err := res.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func a2aSend(t *testing.T, base, fn, args string) string {
	t.Helper()
	return rawPost(t, base+"/a2a/", `{"jsonrpc":"2.0","id":1,"method":"tasks/send","params":{"id":"1","metadata":{"skill_id":"test.api.routes.`+fn+`"},"message":{"role":"user","parts":[{"type":"data","data":{"args":`+args+`}}]}}}`)
}

const clientRequest = `{"body":"","headers":{"X-Client":"1"},"method":"POST","path":"/hook","query":{}}`

// A @raw handler takes the HTTP request itself, so it is served only where
// there is one: at its @route path.
func TestRawServedOnlyAtItsRoute(t *testing.T) {
	for _, routesOnly := range []bool{false, true} {
		hs := requestArgsServer(t, Config{MCP: true, A2A: true, RoutesOnly: routesOnly})
		if got := a2aSend(t, hs.URL, "hook", "["+clientRequest+"]"); strings.Contains(got, "X-Client") || !strings.Contains(got, "not found") {
			t.Errorf("routesOnly=%v a2a: %s", routesOnly, got)
		}
		for _, path := range []string{"/mcp/", listedMCPPath} {
			if got := rawPost(t, hs.URL+path, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"hook","arguments":{"args":[`+clientRequest+`]}}}`); strings.Contains(got, "X-Client") || !strings.Contains(got, "unknown tool") {
				t.Errorf("routesOnly=%v %s: %s", routesOnly, path, got)
			}
			if got := rawPost(t, hs.URL+path, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); strings.Contains(got, `"hook"`) {
				t.Errorf("%s lists a @raw handler", path)
			}
		}
		if _, card := httpDo(t, http.MethodGet, hs.URL+"/.well-known/agent.json", ""); strings.Contains(card, "routes.hook") {
			t.Error("the agent card lists a @raw handler")
		}
		if got := rawPost(t, hs.URL+"/hook", "x"); !strings.Contains(got, "hook ") || !strings.Contains(got, "X-Real") {
			t.Errorf("its route: %s", got)
		}
	}
}

// On A2A, _headers is the headers of the request, never an argument.
func TestA2AHeadersComeFromTheRequest(t *testing.T) {
	hs := requestArgsServer(t, Config{A2A: true})
	for name, c := range map[string][3]string{
		"sent":             {"last", `["v",{"X-Client":"1"}]`, "last v"},
		"left out":         {"last", `["v"]`, "last v"},
		"first, sent":      {"first", `[{"X-Client":"1"},"v"]`, "first v"},
		"other tool works": {"plain", `["v"]`, "plain v"},
	} {
		got := a2aSend(t, hs.URL, c[0], c[1])
		if !strings.Contains(got, c[2]) || strings.Contains(got, "X-Client") || strings.Contains(got, "Ailang") || (c[0] != "plain" && !strings.Contains(got, "X-Real")) {
			t.Errorf("%s: %s", name, got)
		}
	}
	// The value for x is missing; the headers must not take its place.
	if got := a2aSend(t, hs.URL, "first", `["v"]`); strings.Contains(got, `"completed"`) {
		t.Errorf("one argument for two: %s", got)
	}
}

// Without @route a @raw handler has no address at all.
func TestRawWithoutRouteIsNotServed(t *testing.T) {
	for _, routesOnly := range []bool{false, true} {
		hs := requestArgsServer(t, Config{MCP: true, A2A: true, RoutesOnly: routesOnly})
		for surface, got := range map[string]string{
			"address": rawPost(t, hs.URL+"/api/test/api/routes/loose", `{"args":[`+clientRequest+`]}`),
			"a2a":     a2aSend(t, hs.URL, "loose", "["+clientRequest+"]"),
			"mcp":     rawPost(t, hs.URL+"/mcp/", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"loose","arguments":{"args":[`+clientRequest+`]}}}`),
			"connect": rawPost(t, hs.URL+listedMCPPath, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"loose","arguments":{"args":[`+clientRequest+`]}}}`),
		} {
			if strings.Contains(got, "X-Client") || strings.Contains(got, "loose {") {
				t.Errorf("routesOnly=%v %s: %s", routesOnly, surface, got)
			}
		}
		for _, path := range []string{"/api/_meta/openapi.json", "/api/_meta/modules/test/api/routes", "/.well-known/agent.json"} {
			if _, body := httpDo(t, http.MethodGet, hs.URL+path, ""); !strings.Contains(body, "{") || strings.Contains(body, "loose") {
				t.Errorf("%s lists it: %.300s", path, body)
			}
		}
	}
}

func TestA2AMessageTakesText(t *testing.T) {
	for fn, ok := range map[string]bool{"ask": false, "hdr": false, "plain": true} {
		srv, err := identityServer(t, "routes", requestArgsModule, Config{A2A: true, A2AMessage: fn})
		if err != nil {
			t.Fatal(err)
		}
		if err := srv.ValidateA2A(); (err == nil) != ok {
			t.Errorf("%s: error = %v", fn, err)
		}
	}
}

// A route never sees a value that a client sent under the gate's own headers.
func TestRoutesHideGateHeaders(t *testing.T) {
	hs := requestArgsServer(t, Config{})
	for _, path := range []string{"/hook", "/api/test/api/routes/last"} {
		if got := rawPost(t, hs.URL+path, `{"x":"v"}`); !strings.Contains(got, "X-Real") || strings.Contains(got, "X-Ailang") {
			t.Errorf("%s: %s", path, got)
		}
	}
}
