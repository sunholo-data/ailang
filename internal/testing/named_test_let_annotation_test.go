package testing

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
)

// Regression suite for #2666: a `test "name" { }` body is printed back to
// AILANG source and compiled as its own function. The printer dropped a let's
// type annotation, so `let p: Point = {x: 1, y: 2}` became an anonymous record
// literal, which has no == in v1.0; the same body in a function was fine.

func letAnnotationFixtureSource(body string) string {
	return `module let_annotation_fixture

import std/option (Some)

export type Point = {x: int, y: int} deriving (Eq)

export pure func origin() -> Point = {x: 0, y: 0}

test "annotated let" {
` + body + `
}
`
}

func TestNamedTest_LetTypeAnnotationIsKept(t *testing.T) {
	for name, body := range map[string]string{
		"record":             `  let p: Point = {x: 1, y: 2}; p == p`,
		"option of record":   `  let p: Point = {x: 1, y: 2}; Some(p) == Some(p)`,
		"list of records":    `  let ps: [Point] = [{x: 1, y: 2}]; ps == ps`,
		"against a returned": `  let p: Point = {x: 0, y: 0}; Some(p) == Some(origin())`,
	} {
		t.Run(name, func(t *testing.T) {
			result := runInlineTestsOnSource(t, letAnnotationFixtureSource(body))
			if result.FailedTests != 0 || result.PassedTests != 1 {
				t.Errorf("passed=%d failed=%d; first error: %s",
					result.PassedTests, result.FailedTests, firstFailureError(result))
			}
		})
	}
}

// The printer itself: an annotated let keeps `name: Type`, standalone and
// with a body, and so does letrec.
func TestPrintAILANGSource_LetKeepsTypeAnnotation(t *testing.T) {
	point := &ast.SimpleType{Name: "Point"}
	val := &ast.Identifier{Name: "v"}
	cases := map[string]struct {
		expr ast.Expr
		want string
	}{
		"standalone": {&ast.Let{Name: "p", Type: point, Value: val}, "let p: Point = v"},
		"with body":  {&ast.Let{Name: "ps", Type: &ast.ListType{Element: point}, Value: val, Body: val}, "let ps: [Point] = v in\nv"},
		"letrec":     {&ast.LetRec{Name: "f", Type: point, Value: val, Body: val}, "letrec f: Point = v in\nv"},
		"untyped":    {&ast.Let{Name: "p", Value: val}, "let p = v"},
	}
	for name, c := range cases {
		if got := PrintAILANGSource(c.expr); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
