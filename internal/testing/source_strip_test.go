package testing

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

func parseStripFixture(t *testing.T, name string) (string, string, *ast.File) {
	t.Helper()
	path := filepath.Join("testdata", "strip", name)
	sourceBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	source := string(sourceBytes)
	p := parser.New(lexer.New(source, path))
	file := p.ParseFile()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("parse %s: %v", path, errs)
	}
	return path, source, file
}

func TestStripTestBlocks_ParseErrorDetectorHasPositiveControl(t *testing.T) {
	tests := []struct {
		fixture       string
		strip         bool
		wantParseCode bool
	}{
		{fixture: "named_test_multiline.ail", strip: true},
		{fixture: "named_test_effectful.ail", strip: true},
		{fixture: "named_test_annotated.ail", strip: true},
		{fixture: "named_test_contract.ail", strip: true},
		// Known-positive control: the detector must observe a genuine parse error.
		{fixture: "malformed_control.ail", wantParseCode: true},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			path := filepath.Join("testdata", "strip", tt.fixture)
			sourceBytes, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			source := string(sourceBytes)
			p := parser.New(lexer.New(source, path))
			file := p.ParseFile()
			if tt.strip {
				if errs := p.Errors(); len(errs) > 0 {
					t.Fatalf("parse fixture before strip: %v", errs)
				}
				source, _ = new(Executor).stripTestBlocks(source, file)
				p = parser.New(lexer.New(source, path))
				p.ParseFile()
			}
			hasParseCode := strings.Contains(fmt.Sprint(p.Errors()), "PAR_NO_PREFIX_PARSE")
			if hasParseCode != tt.wantParseCode {
				t.Fatalf("PAR_NO_PREFIX_PARSE present = %v, want %v; errors: %v", hasParseCode, tt.wantParseCode, p.Errors())
			}
		})
	}
}
