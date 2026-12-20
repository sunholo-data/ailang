package apiserver

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const legacyArgsModule = `module test/api/legacy

import std/json (Json, getString)
import std/option (Some, None)

pure func headerVal(headers: Json, name: string) -> string =
  match getString(headers, name) {
    Some(v) => v,
    None => ""
  }

export func withHeaders(a: string, _headers: Json) -> string =
  "${a}:${headerVal(_headers, "X-Test")}"

@optional("b")
export func withOptional(a: string, b: string) -> string =
  "${a}|${b}"

@optional("n")
export func withOptionalInt(a: string, n: int) -> string =
  "${a}:${show(n)}"

@optional("b")
export func withOptionalAndHeaders(a: string, b: string, _headers: Json) -> string =
  "${a}|${b}|${headerVal(_headers, "X-Test")}"

export func withRequired(a: string, b: string) -> string =
  "${a}+${b}"
`

func loadLegacyArgsServer(t *testing.T) (*MCPServer, map[string]ExportInfo) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AILANG_STDLIB_PATH", filepath.Join(root, "std"))
	tmpDir := t.TempDir()
	apiDir := filepath.Join(tmpDir, "test", "api")
	if err := os.MkdirAll(apiDir, 0o755); err != nil {
		t.Fatal(err)
	}
	modPath := filepath.Join(apiDir, "legacy.ail")
	if err := os.WriteFile(modPath, []byte(legacyArgsModule), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := New(tmpDir, Config{Port: "0", MCP: true})
	t.Cleanup(func() { srv.Close() })
	if err := srv.LoadModules([]string{modPath}); err != nil {
		t.Fatalf("LoadModules: %v", err)
	}
	exports := make(map[string]ExportInfo)
	srv.mu.RLock()
	for _, mod := range srv.modules {
		for _, exp := range mod.Exports {
			exports[exp.Name] = exp
		}
	}
	srv.mu.RUnlock()
	return NewMCPServer(srv), exports
}

func mcpCallReqWithHeaders(toolName, argsJSON string, headers http.Header) *mcp.CallToolRequest {
	return &mcp.CallToolRequest{
		Params: &mcp.CallToolParamsRaw{
			Name:      toolName,
			Arguments: json.RawMessage(argsJSON),
		},
		Extra: &mcp.RequestExtra{Header: headers},
	}
}

func TestMCPHandler_LegacyArgs_HeadersAndOptional(t *testing.T) {
	ms, exports := loadLegacyArgsServer(t)

	hdr := http.Header{}
	hdr.Set("X-Test", "tok123")

	cases := []struct {
		name      string
		fn        string
		argsJSON  string
		headers   http.Header
		wantErr   bool
		wantSub   string
		rejectSub string
	}{
		{
			name:     "omitted _headers binds from request",
			fn:       "withHeaders",
			argsJSON: `{"args": ["x"]}`,
			headers:  hdr,
			wantSub:  "x:tok123",
		},
		{
			name:      "explicit _headers slot is overwritten with request headers",
			fn:        "withHeaders",
			argsJSON:  `{"args": ["x", {"X-Test": "spoof"}]}`,
			headers:   hdr,
			wantSub:   "x:tok123",
			rejectSub: "spoof",
		},
		{
			name:     "omitted @optional string is zero-padded",
			fn:       "withOptional",
			argsJSON: `{"args": ["x"]}`,
			wantSub:  "x|",
		},
		{
			name:     "explicit @optional string is preserved",
			fn:       "withOptional",
			argsJSON: `{"args": ["x", "custom"]}`,
			wantSub:  "x|custom",
		},
		{
			name:     "omitted @optional int is zero-padded",
			fn:       "withOptionalInt",
			argsJSON: `{"args": ["x"]}`,
			wantSub:  "x:0",
		},
		{
			name:     "explicit @optional int is preserved",
			fn:       "withOptionalInt",
			argsJSON: `{"args": ["x", 7]}`,
			wantSub:  "x:7",
		},
		{
			name:     "omitted @optional and _headers both bind",
			fn:       "withOptionalAndHeaders",
			argsJSON: `{"args": ["x"]}`,
			headers:  hdr,
			wantSub:  "x||tok123",
		},
		{
			name:     "explicit @optional with omitted _headers both bind",
			fn:       "withOptionalAndHeaders",
			argsJSON: `{"args": ["x", "alt"]}`,
			headers:  hdr,
			wantSub:  "x|alt|tok123",
		},
		{
			name:     "missing required param is still rejected",
			fn:       "withRequired",
			argsJSON: `{"args": ["x"]}`,
			wantErr:  true,
			wantSub:  "missing required parameter(s): b",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exp, ok := exports[tc.fn]
			if !ok {
				t.Fatalf("missing export %q", tc.fn)
			}
			handler := ms.makeToolHandler("test/api/legacy", exp)
			res, err := handler(context.Background(), mcpCallReqWithHeaders(tc.fn, tc.argsJSON, tc.headers))
			if err != nil {
				t.Fatalf("handler returned go error: %v", err)
			}
			text := mcpResultText(t, res)
			if res.IsError != tc.wantErr {
				t.Fatalf("IsError = %v, want %v (text=%q)", res.IsError, tc.wantErr, text)
			}
			if !strings.Contains(text, tc.wantSub) {
				t.Errorf("result %q does not contain %q", text, tc.wantSub)
			}
			if tc.rejectSub != "" && strings.Contains(text, tc.rejectSub) {
				t.Errorf("result %q unexpectedly contains %q", text, tc.rejectSub)
			}
		})
	}
}
