package apiserver

import (
	"bytes"
	"log"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestMCPImportedToolWarning(t *testing.T) {
	// main -> lib/a -> lib/b -> lib/c -> lib/d
	project := newColdStartTestServer(t)
	defer project.Close()
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	srv := New(root, Config{})
	defer srv.Close()
	if err := srv.LoadModules([]string{"main.ail", "lib/b.ail"}); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&buf)
	tools := listMCPTools(t, NewMCPServer(srv))
	seen := make(map[string]bool)
	for _, tool := range tools {
		seen[tool.Name] = true
	}
	for _, name := range []string{"mainRoute", "aRoute", "bRoute", "cRoute", "dRoute"} {
		if !seen[name] {
			t.Errorf("missing tool %s from tools/list: %v", name, seen)
		}
	}
	const warning = "MCP tools from imported modules"
	if !strings.Contains(buf.String(), warning+": lib/a, lib/c, lib/d.") || !strings.Contains(buf.String(), "@nomcp") {
		t.Errorf("expected only imports contributing tools and guidance, got %q", buf.String())
	}

	// Directory discovery includes files already compiled transitively.
	buf.Reset()
	NewMCPServer(project)
	if strings.Contains(buf.String(), warning) {
		t.Errorf("warned about explicitly included directory members: %s", buf.String())
	}
}

// #2924: imports are available to the wrapper, but must not become tools
// when the operator restricts registration to the selected files.
func TestMCPEntryOnly(t *testing.T) {
	project := newColdStartTestServer(t)
	defer project.Close()
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		paths []string
		want  []string
	}{
		{"files", []string{"main.ail", "lib/b.ail"}, []string{"mainRoute", "bRoute"}},
		{"directory", []string{"."}, []string{"mainRoute", "aRoute", "bRoute", "cRoute", "dRoute"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := New(root, Config{MCPEntryOnly: true, NoFeedbackTool: true})
			defer srv.Close()
			if err := srv.LoadModules(tc.paths); err != nil {
				t.Fatal(err)
			}
			for _, ms := range []*MCPServer{NewMCPServer(srv), NewListedMCPServer(srv)} {
				tools := listMCPTools(t, ms)
				if len(tools) != len(tc.want) {
					t.Errorf("listed=%v: got %d tools, want %v", ms.listed, len(tools), tc.want)
				}
				for _, tool := range tools {
					if !slices.Contains(tc.want, tool.Name) {
						t.Errorf("listed=%v: unexpected tool %q", ms.listed, tool.Name)
					}
				}
			}
		})
	}
}
