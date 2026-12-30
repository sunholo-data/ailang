package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrintHelp_DocumentsEntrySurfaceFlagsAndAnnotations(t *testing.T) {
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	PrintHelp()
	_ = w.Close()
	os.Stdout = orig

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatal(err)
	}
	out := buf.String()

	for _, want := range []string{"@noexpose", "@nomcp", "@mcp", "--mcp-include", "--include-imports"} {
		if !strings.Contains(out, want) {
			t.Errorf("serve-api --help missing %q", want)
		}
	}
}

func TestRun_UnknownMCPIncludeFailsStartup(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	modPath := filepath.Join(dir, "app.ail")
	if err := os.WriteFile(modPath, []byte("module app\nexport func hi(x: string) -> string = x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := Run([]string{"--mcp", "--mcp-include", "nosuchmodule", modPath}, nil)
	if err == nil {
		t.Fatal("expected error for unknown --mcp-include target, got nil")
	}
	if !strings.Contains(err.Error(), "nosuchmodule") {
		t.Errorf("expected error mentioning nosuchmodule, got: %v", err)
	}
}
