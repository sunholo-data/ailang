package pipeline

import (
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/loader"
)

func TestScriptPathPrefersRelativeOrModuleID(t *testing.T) {
	absPath := filepath.Join(t.TempDir(), "cache", "pkg", "foo", "scr.ail")
	tests := []struct {
		name string
		mod  *loader.LoadedModule
		want string
	}{
		{
			name: "relative file path kept",
			mod:  &loader.LoadedModule{Path: "u/scr", File: &ast.File{Path: "u/scr.ail"}},
			want: "u/scr.ail",
		},
		{
			name: "absolute file path replaced by module path",
			mod:  &loader.LoadedModule{Path: "pkg/foo/scr", File: &ast.File{Path: absPath}},
			want: "pkg/foo/scr",
		},
		{
			name: "empty file falls back to module path",
			mod:  &loader.LoadedModule{Path: "pkg/foo/scr"},
			want: "pkg/foo/scr",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := scriptPath(tt.mod); got != tt.want {
				t.Fatalf("scriptPath() = %q, want %q", got, tt.want)
			}
		})
	}
}
