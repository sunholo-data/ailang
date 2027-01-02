package apiserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/effects"
)

// Declared access and startup warnings.

const accessModule = routeHead + `
@route("GET", "/me")
export func me(_auth: McpIdentity) -> string = _auth.subject

@access("public")
@route("GET", "/open")
export func open() -> string = "open"

@access("handler")
@raw
@route("POST", "/hook")
export func hook(req: {body: string}) -> string = req.body

@route("GET", "/forgot")
export func forgot() -> string = "x"

export func helper() -> string = "x"

@noexpose
@nomcp
export func hidden() -> string = "x"
`

const publicBind = "0.0.0.0"

func accessServer(t *testing.T, src string, cfg Config) *Server {
	t.Helper()
	srv, err := identityServer(t, "routes", src, cfg)
	if err != nil {
		t.Fatalf("LoadModules: %v", err)
	}
	return srv
}

// startError is what Start returns when it refuses. A Start that goes on to
// serve would block for ever, so that fails the test instead.
func startError(t *testing.T, srv *Server) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- srv.Start() }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Start did not refuse: the server is running")
		return nil
	}
}

// TST-SRVID-06: on any address, loopback included, --require-access refuses to start and
// names each undeclared export, before it listens.
func TestRequireAccessRefusesUndeclared(t *testing.T) {
	srv := accessServer(t, accessModule, Config{Bind: publicBind, RequireAccess: true})
	err := startError(t, srv)
	if err == nil {
		t.Fatal("Start succeeded")
	}
	for _, want := range []string{"2 export(s)", "test/api/routes/forgot", "test/api/routes/helper"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q: %v", want, err)
		}
	}
	for _, not := range []string{"routes/me", "routes/open", "routes/hook", "routes/hidden", "routes/verifyToken"} {
		if strings.Contains(err.Error(), not) {
			t.Errorf("error names %q: %v", not, err)
		}
	}
}

// TST-SRVID-07, and the cases in which the same service may start.
func TestRequireAccessAllows(t *testing.T) {
	t.Setenv("ACCESS_TEST_KEY", "k")
	for name, cfg := range map[string]Config{
		"no flag":    {Bind: publicBind},
		"shared key": {Bind: publicBind, RequireAccess: true, APIKeyHeader: "X-Key", APIKeyEnv: "ACCESS_TEST_KEY"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := accessServer(t, accessModule, cfg).ValidateAccess(); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("routes only", func(t *testing.T) {
		srv := accessServer(t, strings.Replace(accessModule, `@route("GET", "/forgot")`, "", 1), Config{Bind: publicBind, RequireAccess: true, RoutesOnly: true})
		if err := srv.ValidateAccess(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("watch refused", func(t *testing.T) {
		for _, bind := range []string{publicBind, "127.0.0.1"} {
			err := accessServer(t, accessModule, Config{Bind: bind, RequireAccess: true, Watch: true}).ValidateAccess()
			if err == nil || !strings.Contains(err.Error(), "--watch") {
				t.Errorf("%s: error = %v", bind, err)
			}
		}
	})
}

// The addresses that are easy to miss: each is reachable with no credential
// although the HTTP function surface or the shared key suggests otherwise.
func TestUndeclaredCoversEveryHTTPSurface(t *testing.T) {
	t.Setenv("ACCESS_TEST_KEY", "k")
	key := Config{Bind: publicBind, APIKeyHeader: "X-Key", APIKeyEnv: "ACCESS_TEST_KEY"}
	t.Run("websocket", func(t *testing.T) {
		src := `module test/api/routes
import std/stream (StreamConn)
@route("WS", "/live")
export func live(client: StreamConn) -> unit ! {Stream} = ()
`
		if got := accessServer(t, src, Config{Bind: publicBind}).undeclaredExports(); !slices.Equal(got, []string{"test/api/routes/live"}) {
			t.Errorf("undeclared = %v", got)
		}
	})
	t.Run("gated tool is also an open endpoint", func(t *testing.T) {
		src := routeHead + "\n@mcp_auth(\"oauth2\")\nexport func tool() -> string = \"x\"\n"
		if got := accessServer(t, src, Config{Bind: publicBind, MCP: true}).undeclaredExports(); !slices.Equal(got, []string{"test/api/routes/tool"}) {
			t.Errorf("undeclared = %v", got)
		}
	})
	t.Run("shared key does not cover /mcp/connect/", func(t *testing.T) {
		src := routeHead + "\nexport func tool() -> string = \"x\"\n"
		cfg := key
		if got := accessServer(t, src, cfg).undeclaredExports(); len(got) != 0 {
			t.Errorf("without MCP: undeclared = %v", got)
		}
		cfg.MCP = true
		srv := accessServer(t, src, cfg)
		if got := srv.undeclaredExports(); !slices.Equal(got, []string{"test/api/routes/tool"}) {
			t.Errorf("with MCP: undeclared = %v", got)
		}
		// The premise: the tool answers there with no key.
		hs := httptest.NewServer(srv.buildRoutes())
		defer hs.Close()
		if st, _, body := rpc(t, hs.URL+listedMCPPath, "", "tools/call", call("tool", map[string]any{})); st != 200 || strings.Contains(body, `"isError":true`) {
			t.Errorf("/mcp/connect/ call without a key: %d %s", st, body)
		}
	})
	t.Run("shared key does not cover exempt paths", func(t *testing.T) {
		src := routeHead + "\n@route(\"GET\", \"/.well-known/data\")\nexport func wk() -> string = \"x\"\n\n@route(\"POST\", \"/api/_admin/reset\")\nexport func admin() -> string = \"x\"\n"
		srv := accessServer(t, src, key)
		if got := srv.undeclaredExports(); !slices.Equal(got, []string{"test/api/routes/admin", "test/api/routes/wk"}) {
			t.Errorf("undeclared = %v", got)
		}
		hs := httptest.NewServer(srv.buildRoutes())
		defer hs.Close()
		if st, body := httpDo(t, http.MethodGet, hs.URL+"/.well-known/data", ""); st != 200 {
			t.Errorf("premise, no key: %d %s", st, body)
		}
	})
	t.Run("ui resource", func(t *testing.T) {
		src := "module test/api/routes\n\n@mcp_ui_resource(\"ui://t/page.html\")\n@noexpose\n@nomcp\nexport func page() -> string = \"<p>x</p>\"\n"
		cfg := key
		cfg.MCP = true
		if got := accessServer(t, src, cfg).undeclaredExports(); !slices.Equal(got, []string{"test/api/routes/page"}) {
			t.Errorf("undeclared = %v", got)
		}
		declared := strings.Replace(src, "@noexpose", "@access(\"public\")\n@noexpose", 1)
		if got := accessServer(t, declared, cfg).undeclaredExports(); len(got) != 0 {
			t.Errorf("declared: undeclared = %v", got)
		}
	})
	t.Run("noauth tool is public, not keyed", func(t *testing.T) {
		src := routeHead + "\n@mcp_auth(\"noauth\")\nexport func tool() -> string = \"x\"\n"
		cfg := key
		cfg.MCP = true
		srv := accessServer(t, src, cfg)
		for _, info := range srv.GetModules() {
			for _, e := range info.Exports {
				if e.Name == "tool" && srv.accessClass(e) != accessPublic {
					t.Errorf("class = %q", srv.accessClass(e))
				}
			}
		}
	})
	t.Run("a2a message handler", func(t *testing.T) {
		src := "module test/api/routes\n\n@noexpose\n@nomcp\nexport func answer(text: string) -> string = text\n"
		srv := accessServer(t, src, Config{Bind: publicBind, A2A: true, A2AMessage: "answer"})
		if err := srv.ValidateA2A(); err != nil {
			t.Fatal(err)
		}
		if got := srv.undeclaredExports(); !slices.Equal(got, []string{"test/api/routes/answer"}) {
			t.Errorf("undeclared = %v", got)
		}
	})
}

// Behind a reverse proxy a public service listens on loopback, so
// --require-access refuses there too, before it listens.
func TestRequireAccessAppliesOnLoopback(t *testing.T) {
	srv := accessServer(t, accessModule, Config{Bind: "127.0.0.1", RequireAccess: true})
	if err := startError(t, srv); err == nil || !strings.Contains(err.Error(), "test/api/routes/forgot") {
		t.Fatalf("error = %v", err)
	}
}

// Under --mcp-connect-only some tools have no HTTP address. None of them is
// open without the author saying so: a tool is either gated or declared
// @mcp_auth("noauth"), so undeclaredExports has no MCP-only export to name.
func TestConnectOnlyToolsAreGatedOrDeclaredOpen(t *testing.T) {
	srv, _ := connectOnlyServer(t, Config{MCP: true, OAuthIssuer: gateIssuer, MCPConnectOnly: true, RequireAccess: true})
	if got := srv.undeclaredExports(); !slices.Equal(got, []string{"test/api/conn/oauthMeta"}) {
		t.Errorf("undeclared = %v, want the one HTTP route", got)
	}
	gated := NewListedMCPServer(srv).gated
	for _, info := range srv.GetModules() {
		for _, e := range info.Exports {
			if e.IsNoMCP || e.IsTokenVerifier {
				continue
			}
			if !gated[e.Name] && e.MCPAuth != mcpAuthNoAuth {
				t.Errorf("%s is open on /mcp/connect/ and nothing declares it", e.Name)
			}
		}
	}
}

// /api/_meta reports each export's class.
func TestMetaReportsAccessClass(t *testing.T) {
	hs := httptest.NewServer(accessServer(t, accessModule, Config{}).buildRoutes())
	defer hs.Close()
	_, body := httpDo(t, http.MethodGet, hs.URL+"/api/_meta/modules/test/api/routes", "")
	var info struct {
		Exports []struct{ Name, Access string }
	}
	if err := json.Unmarshal([]byte(body), &info); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range info.Exports {
		got[e.Name] = e.Access
	}
	want := map[string]string{"me": "verified", "open": "public", "hook": "handler", "forgot": "undeclared", "helper": "undeclared"}
	for name, class := range want {
		if got[name] != class {
			t.Errorf("%s: access = %q, want %q", name, got[name], class)
		}
	}
	if len(got) != len(want) {
		t.Errorf("exports = %v", got)
	}
}

func TestAccessLoadErrors(t *testing.T) {
	for name, c := range map[string]struct{ fn, want string }{
		"with _auth": {"@access(\"public\")\n@route(\"GET\", \"/me\")\nexport func me(_auth: McpIdentity) -> string = _auth.subject", "with _auth"},
		"twice":      {"@access(\"public\")\n@access(\"handler\")\nexport func f() -> string = \"x\"", "more than one @access"},
		"unknown":    {"@access(\"everyone\")\nexport func f() -> string = \"x\"", "unknown access class"},
		"no value":   {"@access\nexport func f() -> string = \"x\"", "PAR_"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := identityServer(t, "routes", routeHead+"\n"+c.fn+"\n", Config{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("LoadModules error = %v, want %q", err, c.want)
			}
		})
	}
}

// TST-SRVID-12, 16: one warning each for file and network access with no
// limit, on a public address only.
func TestPublicAddressWarnings(t *testing.T) {
	const quiet = "module test/api/routes\n\n@access(\"public\")\nexport func f() -> string = \"x\"\n"
	warnings := func(t *testing.T, bind, src string, setup func(*effects.EffContext)) []string {
		srv := accessServer(t, src, Config{Bind: bind})
		if setup != nil {
			setup(srv.effCtx)
		}
		return srv.publicAddressWarnings()
	}
	grant := func(caps ...string) func(*effects.EffContext) {
		return func(c *effects.EffContext) {
			c.Env.Sandbox = ""
			c.Net = effects.NewNetContext()
			for _, name := range caps {
				c.Grant(effects.NewCapability(name))
			}
		}
	}
	cases := []struct {
		name, bind, src string
		setup           func(*effects.EffContext)
		want            []string
	}{
		{"nothing to say", publicBind, quiet, grant(), nil},
		{"FS", publicBind, quiet, grant("FS"), []string{"AILANG_FS_SANDBOX"}},
		{"Net", publicBind, quiet, grant("Net"), []string{"--net-allow-domains"}},
		{"FS and Net", publicBind, quiet, grant("FS", "Net"), []string{"AILANG_FS_SANDBOX", "--net-allow-domains"}},
		{"confined", publicBind, quiet, func(c *effects.EffContext) {
			grant("FS", "Net")(c)
			c.Env.Sandbox = "/srv"
			c.Net.AllowedDomains = []string{"api.example.com"}
		}, nil},
		{"undeclared", publicBind, accessModule, grant(), []string{"test/api/routes/forgot, test/api/routes/helper"}},
		{"loopback", "127.0.0.1", accessModule, grant("FS", "Net"), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := warnings(t, c.bind, c.src, c.setup)
			if len(got) != len(c.want) {
				t.Fatalf("warnings = %q, want %d", got, len(c.want))
			}
			for i, want := range c.want {
				if !strings.Contains(got[i], want) {
					t.Errorf("warning %d = %q, want %q", i, got[i], want)
				}
			}
		})
	}
}
