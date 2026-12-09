package apiserver

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sunholo-data/ailang/internal/effects"
)

// The MCP part of the 1.x stable-surface gate (m-v1-release-gates §4.7).
//
// .surface-golden/mcp.json records every hosted tool as a client sees it in
// tools/list — listed from a real server over the three tool directories, on
// both surfaces — with its tier. tools/stable_surface/ compares the file with
// the same file at the last final release: a Stable tool that disappears,
// leaves a surface, loses or re-types a parameter, gains a required one,
// changes its hints, or drops tier fails CI. This test keeps the file fresh.

var updateSurfaceGolden = flag.Bool("update-surface-golden", false, "rewrite .surface-golden/mcp.json from the tool directories")

const mcpSurfacePath = ".surface-golden/mcp.json"

// mcpDeployments are the hosted services, as deployed: the docs server
// (docker/Dockerfile.mcp), the IAM executor (docker/Dockerfile.executor-mcp's
// CMD) and the public OAuth executor (ailang-multivac
// terraform/cloud_run_executor_mcp.tf: --mcp-connect-only, --oauth-issuer and
// the extra executor_oauth/ dir). A tool's "surfaces" set names the services
// that list it; a Stable tool may not leave one.
var mcpDeployments = []struct {
	name        string
	dirs        []string
	connectOnly bool
}{
	{"docs", []string{"mcp_tools/"}, false},
	{"iam", []string{"mcp_tools/", "executor_tools/"}, false},
	{"oauth", []string{"mcp_tools/", "executor_tools/", "executor_oauth/"}, true},
}

type surfaceSnapshot struct {
	Schema  string        `json:"schema"`
	Surface string        `json:"surface"`
	Items   []surfaceItem `json:"items"`
}

type surfaceItem struct {
	Name    string              `json:"name"`
	Tier    string              `json:"tier"`
	Attrs   map[string]string   `json:"attrs,omitempty"`
	Kept    map[string][]string `json:"kept,omitempty"`
	Bounded map[string][]string `json:"bounded,omitempty"`
}

func TestMCPSurfaceGolden(t *testing.T) {
	if runtime.GOOS == "windows" {
		// The snapshot does not depend on the OS, and the Linux test job keeps it
		// fresh. Loading the tool dirs under serve-api is unproven on Windows: the
		// only other test that does (TestDocsTools_EveryToolSucceeds) skips there.
		t.Skip("platform-independent snapshot; kept fresh by the Linux test job")
	}
	// Resolved before renderMCPSurface moves the working directory to the root.
	path, err := filepath.Abs(filepath.Join("..", "..", mcpSurfacePath))
	if err != nil {
		t.Fatal(err)
	}
	want := renderMCPSurface(t)
	if *updateSurfaceGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read %s: %v\nRun 'make freeze-surface' to generate it.", mcpSurfacePath, readErr)
	}
	norm := func(b []byte) string { return strings.ReplaceAll(string(b), "\r\n", "\n") }
	if norm(got) != norm(want) {
		t.Errorf("%s is stale: a hosted MCP tool changed.\nRun 'make freeze-surface' and commit the result; "+
			"make check-stable-surface then says whether the change breaks a Stable tool.", mcpSurfacePath)
	}
}

func renderMCPSurface(t *testing.T) []byte {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AILANG_STDLIB_PATH", filepath.Join(root, "std"))
	t.Setenv("AILANG_RELAX_MODULES", "1")
	t.Chdir(root) // imports resolve from the working directory, as in the images (/srv)

	items := map[string]*surfaceItem{}
	for _, dep := range mcpDeployments {
		cfg := Config{Port: "0", MCP: true, RoutesOnly: true, EffCtx: effects.NewEffContext(nil)}
		if dep.connectOnly {
			cfg.MCPConnectOnly, cfg.OAuthIssuer = true, "https://issuer.invalid"
		}
		srv := New(root, cfg)
		t.Cleanup(func() { _ = srv.Close() })
		if err := srv.LoadModules(dep.dirs); err != nil {
			t.Fatalf("%s: LoadModules: %v", dep.name, err)
		}
		experimental := map[string]bool{"submit_feedback": feedbackToolExperimental}
		for _, mod := range srv.modules {
			for _, e := range mod.Exports {
				if e.MCPName != "" && e.IsExperimental {
					experimental[e.MCPName] = true
				}
			}
		}
		// A connect-only service lists its tools on the gated surface only.
		for _, tool := range listMCPTools(t, newMCPServer(srv, dep.connectOnly)) {
			tier := "stable"
			if experimental[tool.Name] {
				tier = "experimental"
			}
			params, required := schemaParams(t, tool.InputSchema)
			hints := hintsOf(t, tool.Annotations)
			it := items[tool.Name]
			if it == nil {
				it = &surfaceItem{Name: tool.Name, Tier: tier, Attrs: map[string]string{"hints": hints},
					Kept: map[string][]string{"params": params}, Bounded: map[string][]string{"required": required}}
				items[tool.Name] = it
			} else if it.Tier != tier || it.Attrs["hints"] != hints {
				t.Errorf("tool %s differs between services: tier %s/%s, hints %s/%s", tool.Name, it.Tier, tier, it.Attrs["hints"], hints)
			}
			// The listed surface drops @mcp_secret params; the agent surface
			// (/mcp/) carries the full schema, so it wins when both exist.
			if !dep.connectOnly {
				it.Kept["params"], it.Bounded["required"] = params, required
			}
			it.Kept["surfaces"] = append(it.Kept["surfaces"], dep.name)
		}
	}

	names := make([]string, 0, len(items))
	for n := range items {
		names = append(names, n)
	}
	sort.Strings(names)
	snap := surfaceSnapshot{Schema: "ailang.surface/v1", Surface: "mcp"}
	for _, n := range names {
		it := items[n]
		sort.Strings(it.Kept["surfaces"])
		snap.Items = append(snap.Items, *it)
	}
	if len(snap.Items) == 0 {
		t.Fatal("no MCP tools listed: the snapshot would be empty")
	}
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(raw, '\n')
}

// listMCPTools is tools/list as a client receives it, every page.
func listMCPTools(t *testing.T, ms *MCPServer) []*mcp.Tool {
	t.Helper()
	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()
	ss, err := ms.mcpServer.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "surface", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	var out []*mcp.Tool
	params := &mcp.ListToolsParams{}
	for {
		res, err := cs.ListTools(ctx, params)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, res.Tools...)
		if res.NextCursor == "" {
			return out
		}
		params = &mcp.ListToolsParams{Cursor: res.NextCursor}
	}
}

// schemaParams renders each input property as name=<its schema, without
// description or title> and returns the required names. Wording may change;
// a parameter's name and type may not.
func schemaParams(t *testing.T, schema any) (params, required []string) {
	t.Helper()
	raw, err := json.Marshal(schema)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Properties map[string]map[string]any `json:"properties"`
		Required   []string                  `json:"required"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	for name, prop := range s.Properties {
		stripWording(prop)
		p, err := json.Marshal(prop)
		if err != nil {
			t.Fatal(err)
		}
		params = append(params, name+"="+string(p))
	}
	sort.Strings(params)
	required = append([]string{}, s.Required...)
	sort.Strings(required)
	if params == nil {
		params = []string{}
	}
	return params, required
}

func stripWording(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	delete(m, "description")
	delete(m, "title")
	for _, child := range m {
		stripWording(child)
		if xs, ok := child.([]any); ok {
			for _, x := range xs {
				stripWording(x)
			}
		}
	}
}

// hintsOf renders a tool's behaviour hints (the title is wording, left out).
func hintsOf(t *testing.T, a *mcp.ToolAnnotations) string {
	t.Helper()
	if a == nil {
		return "none"
	}
	c := *a
	c.Title = ""
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestMCPTiersMatchStabilityDoc holds the promise and the code together: the
// "Stable MCP tools" and "Experimental MCP tools" tables of stability.md list
// exactly the tools .surface-golden/mcp.json (kept fresh by
// TestMCPSurfaceGolden) gives those tiers.
func TestMCPTiersMatchStabilityDoc(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", mcpSurfacePath))
	if err != nil {
		t.Fatal(err)
	}
	var snap surfaceSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	docRaw, err := os.ReadFile(filepath.Join("..", "..", "docs", "docs", "reference", "stability.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.ReplaceAll(string(docRaw), "\r\n", "\n")
	for _, tc := range []struct{ heading, tier string }{
		{"### Stable MCP tools", "stable"},
		{"### Experimental MCP tools", "experimental"},
	} {
		start := strings.Index(doc, tc.heading)
		if start < 0 {
			t.Fatalf("stability.md has no %q section", tc.heading)
		}
		section := doc[start+len(tc.heading):]
		if end := strings.Index(section, "\n#"); end >= 0 {
			section = section[:end]
		}
		var inDoc, inCode []string
		for _, line := range strings.Split(section, "\n") {
			if rest, ok := strings.CutPrefix(line, "| `"); ok {
				if name, _, ok := strings.Cut(rest, "`"); ok {
					inDoc = append(inDoc, name)
				}
			}
		}
		for _, it := range snap.Items {
			if it.Tier == tc.tier {
				inCode = append(inCode, it.Name)
			}
		}
		sort.Strings(inDoc)
		sort.Strings(inCode)
		if strings.Join(inDoc, ",") != strings.Join(inCode, ",") {
			t.Errorf("%s in stability.md and the %s tools in %s disagree:\n  doc:  %v\n  code: %v",
				tc.heading, tc.tier, mcpSurfacePath, inDoc, inCode)
		}
	}
}
