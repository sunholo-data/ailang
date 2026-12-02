package repl

import (
	"strings"
	"testing"
)

// A label declared on a field of a type registered by an earlier module binds
// the importer, as in the CLI (internal/pipeline/ifc_imported_type_labels_test.go
// holds the full matrix).
const replTLib = `module tlib
export type Doc = {body: string<pii>, title: string}
export type Wrap = W(string<pii>) | Plain(string)
export func title(d: Doc) -> string ! {} { d.title }
`

// tmid writes no label; Doc's travels through the name.
const replTMid = `module tmid
import tlib (Doc)
export type Outer = {d: Doc, n: int}
export func count(o: Outer) -> int ! {} { o.n }
`

// thlib's only label is on a function type's parameter (a demand, carried by
// no value); the CLI and the REPL publish it by one rule.
const replTHLib = `module thlib
export type Handler = (string<sqlsafe>) -> string
export func apply(h: Handler) -> string ! {} { h("select 1") }
`

func TestLoadModule_IFCImportedTypeLabels(t *testing.T) {
	sink := "func sink(s: string{not pii}) -> string ! {} { s }\n"
	for _, tc := range []struct {
		name, app, want string
	}{
		{"imported record field", "import tlib (Doc)\n" + sink + "export func leak(d: Doc) -> string ! {} { sink(d.body) }", "labelled <pii>"},
		{"imported ADT field", "import tlib (Wrap, W, Plain)\n" + sink + "export func leak(w: Wrap) -> string ! {} { match w { W(s) => sink(s), Plain(s) => sink(s) } }", "labelled <pii>"},
		{"through an unlabelled module", "import tmid (Outer)\n" + sink + "export func leak(o: Outer) -> string ! {} { sink(o.d.body) }", "labelled <pii>"},
		{"imported function type with a labelled parameter only", "import thlib (Handler)\nexport func run(h: Handler, x: string<arg>) -> string ! {} { h(x) }", "declared string<sqlsafe>, which does not cover it"},
		{"unlabelled field stays clean", "import tlib (Doc)\n" + sink + "export func ok(d: Doc) -> string ! {} { sink(d.title) }", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reg := NewModuleRegistry()
			for _, dep := range []struct{ name, src string }{{"tlib", replTLib}, {"tmid", replTMid}, {"thlib", replTHLib}} {
				if _, err := reg.LoadModule(dep.name, dep.src); err != nil {
					t.Fatalf("load %s: %v", dep.name, err)
				}
			}
			_, err := reg.LoadModule("app", "module app\n"+tc.app+"\n")
			if tc.want == "" {
				if err != nil {
					t.Fatalf("clean importer rejected: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "information-flow violation") || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want information-flow error containing %q, got %v", tc.want, err)
			}
		})
	}
}
