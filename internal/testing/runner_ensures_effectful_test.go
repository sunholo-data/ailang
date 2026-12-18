package testing

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// #2588: a property generated from `ensures` on an effectful function runs in
// the pure test harness, so it can never get its capability, and the runtime
// hint told users to pass `ailang test --caps FS`, a flag that does not exist.
// It must be skipped with a reason that names the routes that do work.
func TestRunEnsuresProperty_EffectfulFunctionIsSkippedWithRoute(t *testing.T) {
	src := `module ensures_test

import std/fs (readFileResult)
import std/result (Result)

export func read(path: string) -> Result[string, string] ! {FS}
  ensures { true }
{
  readFileResult(path)
}

export func main() -> int ! {} { 0 }
`
	result := runEnsuresFromSource(t, src)
	if len(result.Properties) == 0 {
		t.Fatalf("expected the ensures property, got none")
	}
	pr := result.Properties[0]
	if pr.Status != StatusSkip || pr.SkipKind != SkipKindEffectful {
		t.Fatalf("status=%v kind=%q error=%q, want skip/%s", pr.Status, pr.SkipKind, pr.Error, SkipKindEffectful)
	}
	for _, want := range []string{"FS", "ailang verify", "ailang run --caps FS"} {
		if !strings.Contains(pr.Error, want) {
			t.Errorf("skip reason %q does not mention %q", pr.Error, want)
		}
	}
	if strings.Contains(pr.Error, "Hint: Run with --caps") {
		t.Errorf("skip reason still points at a flag ailang test does not have: %q", pr.Error)
	}
}

func TestCapabilityEffects(t *testing.T) {
	for _, c := range []struct {
		src  string
		want string
	}{
		{"export func f(x: int) -> int ! {FS, Net} { x }", "FS,Net"},
		{"export func f(x: int) -> int ! {Debug} { x }", ""},
		{"export func f[e](x: int) -> int ! {e} { x }", ""},
		{"export pure func f(x: int) -> int { x }", ""},
	} {
		fd := parseOneFunc(t, "module m\n\n"+c.src+"\n")
		if got := strings.Join(capabilityEffects(fd), ","); got != c.want {
			t.Errorf("%s: capabilityEffects = %q, want %q", c.src, got, c.want)
		}
	}
}

func parseOneFunc(t *testing.T, src string) *ast.FuncDecl {
	t.Helper()
	p := parser.New(lexer.New(src, "m.ail"))
	file := p.ParseFile()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("parse %q: %v", src, errs)
	}
	for _, d := range file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			return fd
		}
	}
	for _, fd := range file.Funcs {
		return fd
	}
	t.Fatalf("no function in %q", src)
	return nil
}
