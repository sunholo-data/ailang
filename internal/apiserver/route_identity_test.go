package apiserver

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// _auth on HTTP routes, end to end through
// buildRoutes. Every handler prints "ran", so a test can prove a refused call
// never reached the function.

const routeHead = `module test/api/routes

import std/io (println)
import std/option (Option, Some, None)
import std/string (startsWith, substring, length)
` + identVerifier

const routeModule = routeHead + `
@route("POST", "/orders")
export func orders(note: string, _auth: McpIdentity) -> string ! {IO} {
  println("ran");
  "${_auth.subject}|${note}"
}

@route("GET", "/me")
export func me(_auth: McpIdentity) -> string ! {IO} {
  println("ran");
  _auth.subject
}

@route("POST", "/first")
export func first(_auth: McpIdentity, note: string) -> string ! {IO} {
  println("ran");
  "${_auth.subject}|${note}"
}

@access("public")
@route("GET", "/open")
export func open() -> string ! {IO} = "open"
`

// captureOutput returns what the handlers of f's requests printed.
func captureOutput(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stdout
	os.Stdout = w
	func() {
		defer func() { os.Stdout = prev; _ = w.Close() }()
		f()
	}()
	b, _ := io.ReadAll(r)
	return string(b)
}

func routeServer(t *testing.T, src string, cfg Config) *httptest.Server {
	t.Helper()
	srv, err := identityServer(t, "routes", src, cfg)
	if err != nil {
		t.Fatalf("LoadModules: %v", err)
	}
	if err := srv.ValidateMCPIdentity(); err != nil {
		t.Fatalf("ValidateMCPIdentity: %v", err)
	}
	hs := httptest.NewServer(srv.buildRoutes())
	t.Cleanup(hs.Close)
	return hs
}

func bearer(t *testing.T, method, url, token, contentType, body string) (int, http.Header, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(b)
}

const jsonType = "application/json"

// TST-SRVID-01, 04, 27: with no token or a rejected one, the custom route and
// the automatic address both answer 401 and the function does not run.
func TestRouteIdentityRequiresToken(t *testing.T) {
	hs := routeServer(t, routeModule, Config{})
	for _, path := range []string{"/orders", "/api/test/api/routes/orders"} {
		for _, token := range []string{"", "nope", "empty"} {
			var st int
			var hdr http.Header
			out := captureOutput(t, func() {
				st, hdr, _ = bearer(t, http.MethodPost, hs.URL+path, token, jsonType, `{"note":"n"}`)
			})
			if st != http.StatusUnauthorized || strings.Contains(out, "ran") {
				t.Errorf("%s token %q: status %d, output %q", path, token, st, out)
			}
			if got := hdr.Get("WWW-Authenticate"); !strings.HasPrefix(got, "Bearer") || strings.Contains(got, "resource_metadata") {
				t.Errorf("%s token %q: WWW-Authenticate = %q", path, token, got)
			}
		}
	}
	// Control: the same address runs the function for a verified caller.
	out := captureOutput(t, func() {
		if st, _, body := bearer(t, http.MethodPost, hs.URL+"/orders", "tok-alice", jsonType, `{"note":"n"}`); st != 200 {
			t.Errorf("control: %d %s", st, body)
		}
	})
	if !strings.Contains(out, "ran") {
		t.Errorf("control: the handler's output was not captured: %q", out)
	}
}

// TST-SRVID-02: _auth is the verifier's subject, for every way to send the
// other arguments.
func TestRouteIdentityBindsSubject(t *testing.T) {
	hs := routeServer(t, routeModule, Config{})
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	_ = mw.WriteField("note", "n")
	_ = mw.Close()
	cases := []struct{ name, method, path, contentType, body, want string }{
		{"named", "POST", "/orders", jsonType, `{"note":"n"}`, "alice|n"},
		{"automatic address", "POST", "/api/test/api/routes/orders", jsonType, `{"note":"n"}`, "alice|n"},
		{"positional", "POST", "/orders", jsonType, `{"args":["n"]}`, "alice|n"},
		{"query args", "POST", "/orders?args=n", "", "", "alice|n"},
		{"multipart", "POST", "/orders", mw.FormDataContentType(), form.String(), "alice|n"},
		{"no arguments sent", "POST", "/orders", "", "", "alice|"},
		{"only _auth", "GET", "/me", "", "", "alice"},
		{"only _auth, unrelated query", "GET", "/me?x=1", "", "", "alice"},
		{"_auth first", "POST", "/first", jsonType, `{"note":"n"}`, "alice|n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st, _, body := bearer(t, c.method, hs.URL+c.path, "tok-alice", c.contentType, c.body)
			var resp FunctionCallResponse
			if err := json.Unmarshal([]byte(body), &resp); err != nil || st != 200 || resp.Result != c.want {
				t.Fatalf("%d %s, want result %q", st, body, c.want)
			}
		})
	}
}

// TST-SRVID-03: alice's token with an _auth naming bob is refused, wherever
// the value is put, and the function does not run.
func TestRouteIdentityNotForgeable(t *testing.T) {
	hs := routeServer(t, routeModule, Config{})
	const bob = `{"subject":"bob","client_id":"c","scopes":[]}`
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	_ = mw.WriteField("note", "n")
	_ = mw.WriteField("_auth", bob)
	_ = mw.Close()
	var file bytes.Buffer
	fw := multipart.NewWriter(&file)
	part, _ := fw.CreateFormFile("_auth", "a.json")
	_, _ = part.Write([]byte(bob))
	_ = fw.Close()
	cases := []struct{ name, method, path, contentType, body string }{
		{"body", "POST", "/orders", jsonType, `{"note":"n","_auth":` + bob + `}`},
		{"body, automatic address", "POST", "/api/test/api/routes/orders", jsonType, `{"note":"n","_auth":` + bob + `}`},
		{"positional", "POST", "/orders", jsonType, `{"args":["n",` + bob + `]}`},
		{"positional, other case", "POST", "/orders", jsonType, `{"ARGS":["n",` + bob + `]}`},
		{"positional, _auth first", "POST", "/first", jsonType, `{"args":[` + bob + `]}`},
		{"query", "GET", "/me?_auth=bob", "", ""},
		{"query args", "GET", "/me?args=bob", "", ""},
		{"multipart field", "POST", "/orders", mw.FormDataContentType(), form.String()},
		{"multipart file", "POST", "/orders", fw.FormDataContentType(), file.String()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var st int
			var body string
			out := captureOutput(t, func() {
				st, _, body = bearer(t, c.method, hs.URL+c.path, "tok-alice", c.contentType, c.body)
			})
			if st != http.StatusBadRequest || !strings.Contains(body, "_auth comes from the verified token") || strings.Contains(out, "ran") {
				t.Fatalf("%d %s (output %q)", st, body, out)
			}
		})
	}
	// Whatever a request slips past the refusal, the slot is overwritten.
	st, _, body := bearer(t, http.MethodPost, hs.URL+"/first", "tok-alice", jsonType, `"bob"`)
	if st != 200 || !strings.Contains(body, "alice|") || strings.Contains(body, "bob") {
		t.Errorf("single-value body: %d %s", st, body)
	}
}

// TST-SRVID-05: a verifier that fails is 503, never a pass.
func TestRouteIdentityVerifierFailure(t *testing.T) {
	src := `module test/api/routes

import std/io (println)
import std/option (Option, Some, None)

@mcp_token_verifier
export func verifyToken(token: string) -> Option[{subject: string, client_id: string, scopes: [string]}] ! {Net} =
  Some({ subject: show(1 / 0), client_id: token, scopes: [] })

@route("GET", "/me")
export func me(_auth: {subject: string, client_id: string, scopes: [string]}) -> string ! {IO} {
  println("ran");
  _auth.subject
}
`
	hs := routeServer(t, src, Config{})
	out := captureOutput(t, func() {
		if st, _, body := bearer(t, http.MethodGet, hs.URL+"/me", "tok-alice", "", ""); st != http.StatusServiceUnavailable {
			t.Errorf("status %d %s, want 503", st, body)
		}
	})
	if strings.Contains(out, "ran") {
		t.Error("the function ran without a verified caller")
	}
}

// A route that takes _auth does not start without a verifier that names a
// subject. --oauth-issuer and --mcp-http are not needed.
func TestRouteIdentityNeedsIdentityVerifier(t *testing.T) {
	const route = `
@route("GET", "/me")
export func me(_auth: {subject: string, client_id: string, scopes: [string]}) -> string = _auth.subject
`
	for name, c := range map[string]struct{ src, want string }{
		"none": {"module test/api/routes\n" + route, "needs one @mcp_token_verifier"},
		"bool": {"module test/api/routes\n\n@mcp_token_verifier\nexport func v(token: string) -> bool = true\n" + route, "returns bool, which names no subject"},
	} {
		t.Run(name, func(t *testing.T) {
			srv, err := identityServer(t, "routes", c.src, Config{})
			if err != nil {
				t.Fatal(err)
			}
			if err := startError(t, srv); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Start error = %v, want %q", err, c.want)
			}
		})
	}
}

// An _auth route is on HTTP only, unless it also asks to be a gated tool.
func TestRouteIdentityOffUngatedMCP(t *testing.T) {
	src := routeModule + `
@mcp_auth("oauth2")
@route("GET", "/both")
export func both(_auth: McpIdentity) -> string = _auth.subject
`
	hs := routeServer(t, src, Config{MCP: true})
	_, _, agent := rpc(t, hs.URL+"/mcp/", "", "tools/list", map[string]any{})
	if strings.Contains(agent, `"orders"`) || strings.Contains(agent, `"both"`) || !strings.Contains(agent, `"open"`) {
		t.Errorf("/mcp/ lists an _auth route or lacks the control: %s", agent)
	}
	_, _, listed := rpc(t, hs.URL+listedMCPPath, "", "tools/list", map[string]any{})
	if strings.Contains(listed, `"orders"`) || !strings.Contains(listed, `"both"`) {
		t.Errorf("/mcp/connect/ tools: %s", listed)
	}
	if st, _, _ := rpc(t, hs.URL+listedMCPPath, "", "tools/call", call("both", map[string]any{})); st != 401 {
		t.Errorf("gated tool without a token: %d", st)
	}
	if st, _, body := bearer(t, http.MethodGet, hs.URL+"/both", "tok-alice", "", ""); st != 200 || !strings.Contains(body, "alice") {
		t.Errorf("route: %d %s", st, body)
	}
}

// --mcp-connect-only keeps tools off plain HTTP; that wins over _auth.
func TestRouteIdentityConnectOnlyWins(t *testing.T) {
	src := routeModule + `
@nomcp
@route("GET", "/plain")
export func plain(_auth: McpIdentity) -> string = _auth.subject
`
	hs := routeServer(t, src, Config{MCP: true, MCPConnectOnly: true})
	if st, _, body := bearer(t, http.MethodPost, hs.URL+"/api/test/api/routes/orders", "tok-alice", jsonType, `{"note":"n"}`); st != 404 {
		t.Errorf("hidden export: %d %s", st, body)
	}
	if st, _, _ := bearer(t, http.MethodGet, hs.URL+"/plain", "", "", ""); st != 401 {
		t.Errorf("@nomcp route without a token: %d", st)
	}
	if st, _, body := bearer(t, http.MethodGet, hs.URL+"/plain", "tok-alice", "", ""); st != 200 {
		t.Errorf("@nomcp route: %d %s", st, body)
	}
}

// TST-SRVID-29: A2A has no verified caller, so it neither lists nor runs an
// _auth export.
func TestRouteIdentityClosedOnA2A(t *testing.T) {
	hs := routeServer(t, routeModule, Config{A2A: true})
	_, _, card := bearer(t, http.MethodGet, hs.URL+"/.well-known/agent.json", "", "", "")
	if strings.Contains(card, "orders") || !strings.Contains(card, "open") {
		t.Errorf("agent card: %s", card)
	}
	task := func(skill, args string) string {
		_, _, body := bearer(t, http.MethodPost, hs.URL+"/a2a/", "tok-alice", jsonType,
			`{"jsonrpc":"2.0","id":1,"method":"tasks/send","params":{"metadata":{"skill_id":"test.api.routes.`+skill+`"},"message":{"role":"user","parts":[{"type":"data","data":{"args":`+args+`}}]}}}`)
		return body
	}
	var body string
	out := captureOutput(t, func() { body = task("orders", `["n",{"subject":"bob","client_id":"c","scopes":[]}]`) })
	if strings.Contains(out, "ran") || !strings.Contains(body, "not found in module") {
		t.Errorf("A2A call: %s (output %q)", body, out)
	}
	if body := task("open", `[]`); !strings.Contains(body, "completed") {
		t.Errorf("control: %s", body)
	}
}

// OpenAPI lists the route as needing a Bearer token and never as taking _auth.
func TestRouteIdentityOpenAPI(t *testing.T) {
	hs := routeServer(t, routeModule, Config{})
	_, _, body := bearer(t, http.MethodGet, hs.URL+"/api/_meta/openapi.json", "", "", "")
	var spec struct {
		Paths map[string]map[string]struct {
			Security    []map[string][]string `json:"security"`
			ParamNames  []string              `json:"x-ailang-param-names"`
			Responses   map[string]any        `json:"responses"`
			RequestBody json.RawMessage       `json:"requestBody"`
		} `json:"paths"`
		Components struct {
			SecuritySchemes map[string]any `json:"securitySchemes"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(body), &spec); err != nil {
		t.Fatal(err)
	}
	op, ok := spec.Paths["/orders"]["post"]
	if !ok {
		t.Fatalf("/orders is not in the spec: %s", body)
	}
	if len(op.Security) != 1 || spec.Components.SecuritySchemes["bearerAuth"] == nil || op.Responses["401"] == nil {
		t.Errorf("security = %v, schemes = %v, responses = %v", op.Security, spec.Components.SecuritySchemes, op.Responses)
	}
	if len(op.ParamNames) != 1 || op.ParamNames[0] != "note" || strings.Contains(string(op.RequestBody), "_auth") || !strings.Contains(string(op.RequestBody), "note") {
		t.Errorf("params = %v, body = %s", op.ParamNames, op.RequestBody)
	}
	if open := spec.Paths["/open"]["get"]; open.Security != nil {
		t.Errorf("/open needs a token in the spec: %v", open.Security)
	}
}

// A hot reload that gives a handler _auth must not serve it with the old
// metadata, which would read the identity from the request body.
func TestReloadChangingCallerRuleNeedsRestart(t *testing.T) {
	before := routeHead + `
@route("POST", "/who")
export func who(x: McpIdentity) -> string = x.subject
`
	srv, err := identityServer(t, "routes", before, Config{})
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.buildRoutes())
	t.Cleanup(hs.Close)
	path := srv.watchPaths[0]
	forge := func() (int, string) {
		st, _, body := bearer(t, http.MethodPost, hs.URL+"/who", "", jsonType, `{"x":{"subject":"bob","client_id":"c","scopes":[]}}`)
		return st, body
	}
	if st, body := forge(); st != 200 || !strings.Contains(body, "bob") {
		t.Fatalf("control before the reload: %d %s", st, body)
	}
	write := func(src string) {
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		srv.reloadFile(path)
	}
	write(strings.ReplaceAll(before, "who(x: McpIdentity) -> string = x.subject", "who(_auth: McpIdentity) -> string = _auth.subject"))
	if st, body := forge(); st != http.StatusServiceUnavailable || strings.Contains(body, "bob") || !strings.Contains(body, "restart the server") {
		t.Fatalf("after the reload: %d %s", st, body)
	}
	// An ordinary edit still reloads, and clears the refusal.
	write(strings.ReplaceAll(before, "= x.subject", `= "v2 ${x.subject}"`))
	if st, body := forge(); st != 200 || !strings.Contains(body, "v2 bob") {
		t.Fatalf("after reverting: %d %s", st, body)
	}
}

// An _auth route keeps the automatic address only without --routes-only, and
// that address has the same check.
func TestRouteIdentityAutomaticAddress(t *testing.T) {
	const auto = "/api/test/api/routes/me"
	open := routeServer(t, routeModule, Config{})
	if st, _, body := bearer(t, http.MethodPost, open.URL+auto, "", "application/json", "{}"); st != http.StatusUnauthorized {
		t.Errorf("no token: %d %s, want 401", st, body)
	}
	only := routeServer(t, routeModule, Config{RoutesOnly: true})
	if st, _, body := bearer(t, http.MethodPost, only.URL+auto, "", "application/json", "{}"); st != http.StatusNotFound {
		t.Errorf("--routes-only: %d %s, want 404", st, body)
	}
	if st, _, body := bearer(t, http.MethodGet, only.URL+"/me", "", "", ""); st != http.StatusUnauthorized {
		t.Errorf("--routes-only declared route: %d %s, want 401", st, body)
	}
}
