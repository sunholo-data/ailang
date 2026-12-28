package apiserver

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
)

// M-SERVEAPI-ENTRY-SURFACE: serve-api projects only entry modules (files named
// on the CLI or living under named directories) onto auto-generated surfaces
// (MCP tools, MCP resources, HTTP /api/, OpenAPI, A2A, /api/_meta/modules).
// Imported local dependency modules stay loaded and callable internally, while
// opting onto surfaces explicitly via @mcp, --mcp-include, --include-imports,
// or @route.

const entryFixtureLib = `module lib

export func buildBasicAuth(clientId: string, clientSecret: string) -> string =
  "basic:${clientId}:${clientSecret}"

export func getStats(secret: string) -> string =
  "stats:${secret}"

export func signHook(secret: string, payload: string) -> string =
  "sig:${secret}:${payload}"
`

const entryFixtureMCP = `module mcp

import lib (buildBasicAuth, getStats)

export func hello(name: string) -> string =
  "hello:${name}"

export func toolListStats(id: string) -> string =
  getStats(buildBasicAuth(id, "env-secret"))
`

func writeEntryFixture(t *testing.T, mcpSrc, libSrc string) (string, string, string) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	libPath := filepath.Join(dir, "lib.ail")
	mcpPath := filepath.Join(dir, "mcp.ail")
	if err := os.WriteFile(libPath, []byte(libSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mcpPath, []byte(mcpSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, mcpPath, libPath
}

func muxDo(t *testing.T, h http.Handler, method, path, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr.Code, rr.Body.String()
}

func muxMCPRPC(t *testing.T, h http.Handler, path, method string, params any) map[string]any {
	t.Helper()
	msg, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(msg))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("MCP %s %s status=%d body=%s", method, path, rr.Code, rr.Body.String())
	}
	decoded := rpcMessage(t, rr.Body.String())
	if errObj, hasErr := decoded["error"]; hasErr && errObj != nil {
		t.Fatalf("MCP %s returned JSON-RPC error: %v", method, errObj)
	}
	res, ok := decoded["result"].(map[string]any)
	if !ok {
		t.Fatalf("MCP %s result is not an object: %#v", method, decoded)
	}
	return res
}

func muxMCPToolNames(t *testing.T, h http.Handler, path string) []string {
	t.Helper()
	res := muxMCPRPC(t, h, path, "tools/list", map[string]any{})
	raw, _ := res["tools"].([]any)
	names := make([]string, 0, len(raw))
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			if n, ok := m["name"].(string); ok {
				names = append(names, n)
			}
		}
	}
	sort.Strings(names)
	return names
}

func TestEntrySurface_DefaultExcludesImportedDependencies(t *testing.T) {
	dir, mcpPath, _ := writeEntryFixture(t, entryFixtureMCP, entryFixtureLib)

	srv := New(dir, Config{
		Port:           "0",
		MCP:            true,
		A2A:            true,
		NoFeedbackTool: true,
	})
	defer srv.Close()
	if err := srv.LoadModules([]string{mcpPath}); err != nil {
		t.Fatalf("LoadModules: %v", err)
	}

	mux := srv.buildRoutes()

	// 1. MCP tools/list must contain ONLY mcp.ail's exports.
	gotTools := muxMCPToolNames(t, mux, "/mcp/")
	wantTools := []string{"hello", "toolListStats"}
	if strings.Join(gotTools, ",") != strings.Join(wantTools, ",") {
		t.Errorf("MCP tools/list = %v, want %v", gotTools, wantTools)
	}

	// 2. HTTP /api/mcp/toolListStats succeeds (proving lib is still callable internally).
	code, body := muxDo(t, mux, http.MethodPost, "/api/mcp/toolListStats", `{"args":["u1"]}`)
	if code != http.StatusOK || !strings.Contains(body, "stats:basic:u1:env-secret") {
		t.Errorf("POST /api/mcp/toolListStats = %d %s, want 200 with internal lib call result", code, body)
	}

	// 3. HTTP /api/lib/* must return 404.
	for _, fn := range []string{"buildBasicAuth", "getStats", "signHook"} {
		code, body := muxDo(t, mux, http.MethodPost, "/api/lib/"+fn, `{"args":["a","b"]}`)
		if code != http.StatusNotFound {
			t.Errorf("POST /api/lib/%s = %d (body: %s), want 404", fn, code, body)
		}
	}

	// 4. OpenAPI must list /api/mcp/* and zero /api/lib/* paths.
	code, oaBody := muxDo(t, mux, http.MethodGet, "/api/_meta/openapi.json", "")
	if code != http.StatusOK {
		t.Fatalf("GET openapi.json = %d", code)
	}
	var spec struct {
		Paths map[string]any `json:"paths"`
	}
	if err := json.Unmarshal([]byte(oaBody), &spec); err != nil {
		t.Fatalf("unmarshal openapi: %v", err)
	}
	for p := range spec.Paths {
		if strings.Contains(p, "/lib/") {
			t.Errorf("OpenAPI leaked dependency path %q", p)
		}
	}
	if _, ok := spec.Paths["/api/mcp/hello"]; !ok {
		t.Errorf("OpenAPI missing /api/mcp/hello; paths=%v", spec.Paths)
	}

	// 5. /api/_meta/modules and /api/_meta/modules/lib must omit lib.
	code, metaBody := muxDo(t, mux, http.MethodGet, "/api/_meta/modules", "")
	if code != http.StatusOK {
		t.Fatalf("GET /api/_meta/modules = %d", code)
	}
	if strings.Contains(metaBody, `"lib"`) || strings.Contains(metaBody, "buildBasicAuth") {
		t.Errorf("/api/_meta/modules leaked dependency lib: %s", metaBody)
	}
	code, _ = muxDo(t, mux, http.MethodGet, "/api/_meta/modules/lib", "")
	if code != http.StatusNotFound {
		t.Errorf("GET /api/_meta/modules/lib = %d, want 404", code)
	}

	// 6. A2A card skills must omit lib.
	code, a2aBody := muxDo(t, mux, http.MethodGet, "/.well-known/agent.json", "")
	if code != http.StatusOK {
		t.Fatalf("GET agent.json = %d", code)
	}
	if strings.Contains(a2aBody, "buildBasicAuth") || strings.Contains(a2aBody, "getStats") {
		t.Errorf("A2A card leaked dependency lib: %s", a2aBody)
	}

	// 7. MCP resource ailang://meta/modules must omit lib.
	res := muxMCPRPC(t, mux, "/mcp/", "resources/read", map[string]any{"uri": metaModulesURI})
	rawContents, _ := res["contents"].([]any)
	if len(rawContents) == 0 {
		t.Fatalf("expected ailang://meta/modules resource content")
	}
	text, _ := rawContents[0].(map[string]any)["text"].(string)
	if strings.Contains(text, "buildBasicAuth") || strings.Contains(text, `"lib"`) {
		t.Errorf("ailang://meta/modules leaked dependency lib: %s", text)
	}

	// 8. Default banner lines name entry and dependency with opt-in hints (D6).
	banner := strings.Join(srv.entrySurfaceBannerLines(), "\n")
	for _, want := range []string{"Entry surface: mcp (2 exports)", "Loaded as dependencies (not exposed): lib (3 exports)", "@mcp", "--mcp-include", "--include-imports"} {
		if !strings.Contains(banner, want) {
			t.Errorf("banner missing %q:\n%s", want, banner)
		}
	}
}

func TestEntrySurface_MCPAnnotationOptsInSingleExport(t *testing.T) {
	libWithMCP := `module lib

export func buildBasicAuth(clientId: string, clientSecret: string) -> string =
  "basic:${clientId}:${clientSecret}"

export func getStats(secret: string) -> string =
  "stats:${secret}"

@mcp
export func signHook(secret: string, payload: string) -> string =
  "sig:${secret}:${payload}"
`
	mcpWithMCP := `module mcp

import lib (buildBasicAuth, getStats)

@mcp
export func hello(name: string) -> string =
  "hello:${name}"

export func toolListStats(id: string) -> string =
  getStats(buildBasicAuth(id, "env-secret"))
`
	dir, mcpPath, _ := writeEntryFixture(t, mcpWithMCP, libWithMCP)

	srv := New(dir, Config{Port: "0", MCP: true, NoFeedbackTool: true})
	defer srv.Close()
	if err := srv.LoadModules([]string{mcpPath}); err != nil {
		t.Fatalf("LoadModules: %v", err)
	}

	mux := srv.buildRoutes()

	gotTools := muxMCPToolNames(t, mux, "/mcp/")
	wantTools := []string{"hello", "signHook", "toolListStats"}
	if strings.Join(gotTools, ",") != strings.Join(wantTools, ",") {
		t.Errorf("MCP tools/list = %v, want %v", gotTools, wantTools)
	}

	// @mcp is MCP-only: HTTP /api/lib/signHook must still 404.
	if code, _ := muxDo(t, mux, http.MethodPost, "/api/lib/signHook", `{"args":["s","p"]}`); code != http.StatusNotFound {
		t.Errorf("POST /api/lib/signHook = %d, want 404", code)
	}
}

func TestEntrySurface_MCPAndNoMCPHardError(t *testing.T) {
	conflictLib := `module lib

export func buildBasicAuth(a: string, b: string) -> string = a
export func getStats(s: string) -> string = s

@mcp
@nomcp
export func conflicted(x: string) -> string = x
`
	dir, mcpPath, _ := writeEntryFixture(t, entryFixtureMCP, conflictLib)

	srv := New(dir, Config{Port: "0", MCP: true, NoFeedbackTool: true})
	defer srv.Close()
	err := srv.LoadModules([]string{mcpPath})
	if err == nil {
		t.Fatal("expected registration error for @mcp + @nomcp on the same export, got nil")
	}
	if !strings.Contains(err.Error(), "lib") || !strings.Contains(err.Error(), "conflicted") {
		t.Errorf("error should name module and function, got: %v", err)
	}
}

func TestEntrySurface_MCPIncludePromotesAndValidates(t *testing.T) {
	dir, mcpPath, _ := writeEntryFixture(t, entryFixtureMCP, entryFixtureLib)

	// Valid --mcp-include promotes all exports of lib to MCP, keeping HTTP 404.
	srv := New(dir, Config{
		Port:           "0",
		MCP:            true,
		NoFeedbackTool: true,
		MCPInclude:     []string{"lib"},
	})
	defer srv.Close()
	if err := srv.LoadModules([]string{mcpPath}); err != nil {
		t.Fatalf("LoadModules: %v", err)
	}
	if err := srv.ValidateMCPInclude(); err != nil {
		t.Fatalf("ValidateMCPInclude(lib): %v", err)
	}

	mux := srv.buildRoutes()
	gotTools := muxMCPToolNames(t, mux, "/mcp/")
	wantTools := []string{"buildBasicAuth", "getStats", "hello", "signHook", "toolListStats"}
	if strings.Join(gotTools, ",") != strings.Join(wantTools, ",") {
		t.Errorf("MCP tools/list with --mcp-include lib = %v, want %v", gotTools, wantTools)
	}
	if code, _ := muxDo(t, mux, http.MethodPost, "/api/lib/getStats", `{"args":["s"]}`); code != http.StatusNotFound {
		t.Errorf("POST /api/lib/getStats with --mcp-include = %d, want 404 (MCP-only)", code)
	}

	// Unknown --mcp-include fails loudly on ValidateMCPInclude and StartMCP.
	badSrv := New(dir, Config{
		Port:           "0",
		MCP:            true,
		MCPOnly:        true,
		NoFeedbackTool: true,
		MCPInclude:     []string{"nosuchmodule"},
	})
	defer badSrv.Close()
	if err := badSrv.LoadModules([]string{mcpPath}); err != nil {
		t.Fatalf("LoadModules: %v", err)
	}
	err := badSrv.ValidateMCPInclude()
	if err == nil {
		t.Fatal("expected ValidateMCPInclude error for nosuchmodule, got nil")
	}
	if !strings.Contains(err.Error(), "nosuchmodule") || !strings.Contains(err.Error(), "lib") {
		t.Errorf("error should name missing target and loaded modules, got: %v", err)
	}
	if startErr := badSrv.StartMCP(); startErr == nil || !strings.Contains(startErr.Error(), "nosuchmodule") {
		t.Errorf("StartMCP with unknown --mcp-include = %v, want error naming nosuchmodule", startErr)
	}
}

func TestEntrySurface_IncludeImportsRestoresLegacyWithWarn(t *testing.T) {
	dir, mcpPath, _ := writeEntryFixture(t, entryFixtureMCP, entryFixtureLib)

	srv := New(dir, Config{
		Port:           "0",
		MCP:            true,
		A2A:            true,
		NoFeedbackTool: true,
		IncludeImports: true,
	})
	defer srv.Close()
	if err := srv.LoadModules([]string{mcpPath}); err != nil {
		t.Fatalf("LoadModules: %v", err)
	}

	mux := srv.buildRoutes()

	gotTools := muxMCPToolNames(t, mux, "/mcp/")
	wantTools := []string{"buildBasicAuth", "getStats", "hello", "signHook", "toolListStats"}
	if strings.Join(gotTools, ",") != strings.Join(wantTools, ",") {
		t.Errorf("MCP tools/list with --include-imports = %v, want %v", gotTools, wantTools)
	}
	if code, _ := muxDo(t, mux, http.MethodPost, "/api/lib/buildBasicAuth", `{"args":["u","p"]}`); code != http.StatusOK {
		t.Errorf("POST /api/lib/buildBasicAuth with --include-imports = %d, want 200", code)
	}
	code, metaBody := muxDo(t, mux, http.MethodGet, "/api/_meta/modules", "")
	if code != http.StatusOK || !strings.Contains(metaBody, `"lib"`) {
		t.Errorf("/api/_meta/modules with --include-imports = %d %s, want lib included", code, metaBody)
	}

	banner := strings.Join(srv.entrySurfaceBannerLines(), "\n")
	if !strings.Contains(banner, "WARN: --include-imports:") || !strings.Contains(banner, "lib (3 exports)") {
		t.Errorf("expected --include-imports WARN naming lib, got:\n%s", banner)
	}
}

func TestEntrySurface_RouteOnDependencyExempt(t *testing.T) {
	libWithRoute := `module lib

export func buildBasicAuth(a: string, b: string) -> string = a
export func getStats(s: string) -> string = s

@route("GET", "/dep/ping")
export func depPing() -> string = "pong"
`
	dir, mcpPath, _ := writeEntryFixture(t, entryFixtureMCP, libWithRoute)

	srv := New(dir, Config{Port: "0", MCP: true, NoFeedbackTool: true})
	defer srv.Close()
	if err := srv.LoadModules([]string{mcpPath}); err != nil {
		t.Fatalf("LoadModules: %v", err)
	}

	mux := srv.buildRoutes()

	// @route on dependency answers at its custom path.
	if code, body := muxDo(t, mux, http.MethodGet, "/dep/ping", ""); code != http.StatusOK || !strings.Contains(body, "pong") {
		t.Errorf("GET /dep/ping = %d %s, want 200 pong", code, body)
	}
	// Non-routed exports on dependency stay 404.
	if code, _ := muxDo(t, mux, http.MethodPost, "/api/lib/getStats", `{"args":["s"]}`); code != http.StatusNotFound {
		t.Errorf("POST /api/lib/getStats = %d, want 404", code)
	}
	// OpenAPI includes /dep/ping and omits /api/lib/*.
	_, oaBody := muxDo(t, mux, http.MethodGet, "/api/_meta/openapi.json", "")
	if !strings.Contains(oaBody, `"/dep/ping"`) {
		t.Errorf("OpenAPI missing /dep/ping: %s", oaBody)
	}
	if strings.Contains(oaBody, `"/api/lib/`) {
		t.Errorf("OpenAPI leaked unrouted dependency endpoint: %s", oaBody)
	}
	// MCP tools stay entry-only (depPing has @route, not @mcp).
	gotTools := muxMCPToolNames(t, mux, "/mcp/")
	wantTools := []string{"hello", "toolListStats"}
	if strings.Join(gotTools, ",") != strings.Join(wantTools, ",") {
		t.Errorf("MCP tools/list = %v, want %v", gotTools, wantTools)
	}
}

func TestEntrySurface_TokenVerifierInDependencyWorks(t *testing.T) {
	verifierLib := `module lib

@mcp_token_verifier
export func verifyTok(token: string) -> bool ! {IO} = token == "good"

export func secretHelper(x: string) -> string = x
`
	gatedMCP := `module mcp

import lib (secretHelper)

@mcp_auth("oauth2")
export func gatedTool(x: string) -> string = secretHelper(x)
`
	dir, mcpPath, _ := writeEntryFixture(t, gatedMCP, verifierLib)

	eff := effects.NewEffContext(nil)
	eff.Grant(effects.NewCapability("IO"))
	srv := New(dir, Config{
		Port:           "0",
		MCP:            true,
		MCPConnectOnly: true,
		OAuthIssuer:    gateIssuer,
		NoFeedbackTool: true,
		EffCtx:         eff,
	})
	defer srv.Close()
	if err := srv.LoadModules([]string{mcpPath}); err != nil {
		t.Fatalf("LoadModules: %v", err)
	}
	if err := srv.ValidateMCPConnectOnly(); err != nil {
		t.Fatalf("ValidateMCPConnectOnly should accept @mcp_token_verifier in dependency: %v", err)
	}

	mux := srv.buildRoutes()
	gotTools := muxMCPToolNames(t, mux, listedMCPPath)
	if strings.Join(gotTools, ",") != "gatedTool" {
		t.Errorf("listed MCP tools = %v, want [gatedTool]", gotTools)
	}
}

func TestEntrySurface_DirectoryModeAndMultiArg(t *testing.T) {
	// Directory mode: every file under the named directory is an entry module.
	t.Run("directory mode", func(t *testing.T) {
		dir, _, _ := writeEntryFixture(t, entryFixtureMCP, entryFixtureLib)
		srv := New(dir, Config{Port: "0", MCP: true, NoFeedbackTool: true})
		defer srv.Close()
		if err := srv.LoadModules([]string{dir}); err != nil {
			t.Fatalf("LoadModules(dir): %v", err)
		}
		for _, m := range srv.GetModules() {
			if !m.Entry {
				t.Errorf("module %q under named dir has Entry=false, want true", m.Path)
			}
		}
		if lines := srv.entrySurfaceBannerLines(); len(lines) != 0 {
			t.Errorf("expected no dependency banner lines in dir mode, got %v", lines)
		}
	})

	// Multi-arg: naming both mcp.ail and lib.ail marks both as entry even though
	// mcp.ail imports lib.ail during the first file's load.
	t.Run("multi-arg files", func(t *testing.T) {
		dir, mcpPath, libPath := writeEntryFixture(t, entryFixtureMCP, entryFixtureLib)
		srv := New(dir, Config{Port: "0", MCP: true, NoFeedbackTool: true})
		defer srv.Close()
		if err := srv.LoadModules([]string{mcpPath, libPath}); err != nil {
			t.Fatalf("LoadModules(mcp, lib): %v", err)
		}
		mux := srv.buildRoutes()
		gotTools := muxMCPToolNames(t, mux, "/mcp/")
		wantTools := []string{"buildBasicAuth", "getStats", "hello", "signHook", "toolListStats"}
		if strings.Join(gotTools, ",") != strings.Join(wantTools, ",") {
			t.Errorf("multi-arg MCP tools/list = %v, want %v", gotTools, wantTools)
		}
	})
}

func TestEntrySurface_SurfaceMemberTruthTable(t *testing.T) {
	entryMod := &ModuleInfo{Path: "mcp", Entry: true}
	depMod := &ModuleInfo{Path: "lib", Entry: false}

	plain := ExportInfo{Name: "f", Arity: 1}
	routed := ExportInfo{Name: "r", Arity: 1, RouteMethod: "GET", RoutePath: "/r"}
	noexpose := ExportInfo{Name: "h", Arity: 1, IsNoExpose: true}
	ws := ExportInfo{Name: "w", Arity: 1, RouteMethod: "WS", RoutePath: "/ws", IsWS: true}
	mcpOnly := ExportInfo{Name: "m", Arity: 1, IsMCP: true}

	tests := []struct {
		name           string
		routesOnly     bool
		includeImports bool
		mod            *ModuleInfo
		exp            ExportInfo
		want           bool
	}{
		{"entry plain default", false, false, entryMod, plain, true},
		{"entry plain routes-only", true, false, entryMod, plain, false},
		{"entry routed routes-only", true, false, entryMod, routed, true},
		{"entry noexpose", false, false, entryMod, noexpose, false},
		{"entry ws", false, false, entryMod, ws, false},
		{"dep plain default", false, false, depMod, plain, false},
		{"dep @mcp default (HTTP)", false, false, depMod, mcpOnly, false},
		{"dep @route default", false, false, depMod, routed, true},
		{"dep @route routes-only", true, false, depMod, routed, true},
		{"dep ws", false, false, depMod, ws, false},
		{"dep plain include-imports", false, true, depMod, plain, true},
		{"dep plain include-imports routes-only", true, true, depMod, plain, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &Server{routesOnly: tc.routesOnly, includeImports: tc.includeImports}
			if got := s.surfaceMember(tc.mod, tc.exp); got != tc.want {
				t.Errorf("surfaceMember() = %v, want %v", got, tc.want)
			}
		})
	}
}
