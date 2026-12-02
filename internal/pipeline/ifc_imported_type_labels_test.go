package pipeline

import (
	"os"
	"strings"
	"testing"
)

// A label declared on a field of a type is a source label for every value of
// that type (M-IFC-DECLARED-RECORD-LABELS) — whether the type is declared in
// the importer or imported. The imported half used to be ⊥: the interface
// carried the type's body label-free, so `piisink(d.body)` passed for an
// imported `Doc = {body: string<pii>, ...}` and was refused for a local one.

const ifcTLib = `module lib
type Priv = {s: string<pii>}
export type Doc = {body: string<pii>, title: string}
export type Wrap = W(string<pii>) | Plain(string)
export type Secret = string<pii>
export type Box[a] = {v: a, tag: string<pii>}
export type Nest = {p: Priv}
export func mkDoc() -> Doc = {body: "x", title: "t"}
`

// mid writes no label itself; its types carry Doc's through the name.
const ifcTMid = `module mid
import lib (Doc)
export type Outer = {d: Doc, n: int}
export type DocAlias = Doc
`

const ifcTFacade = `module facade
export import lib (Doc)
`

const ifcTSink = `import std/io (println)
func piisink(s: string{not pii}) -> unit ! {IO} = println(s)
`

var ifcTRows = []ifcXRow{
	{"imported record field (reported repro)", `import lib (Doc)
` + ifcTSink + `func use(d: Doc) -> unit ! {IO} = piisink(d.body)
export func main() -> unit ! {IO} = use({body: "x", title: "t"})`, `reaches parameter "s" which forbids it`},
	{"same-module record field (control)", ifcTSink + `type Doc = {body: string<pii>, title: string}
func use(d: Doc) -> unit ! {IO} = piisink(d.body)
export func main() -> unit ! {IO} = use({body: "x", title: "t"})`, `reaches parameter "s" which forbids it`},
	{"imported ADT constructor field", `import lib (Wrap, W, Plain)
` + ifcTSink + `func use(w: Wrap) -> unit ! {IO} = match w { W(s) => piisink(s), Plain(s) => piisink(s) }
export func main() -> unit ! {IO} = use(Plain("t"))`, "labelled <pii>"},
	{"type re-exported by a facade", `import facade (Doc)
` + ifcTSink + `func use(d: Doc) -> unit ! {IO} = piisink(d.body)
export func main() -> unit ! {IO} = use({body: "x", title: "t"})`, "labelled <pii>"},
	{"local alias of an imported type", `import lib (Doc)
` + ifcTSink + `type D2 = Doc
func use(d: D2) -> unit ! {IO} = piisink(d.body)
export func main() -> unit ! {IO} = use({body: "x", title: "t"})`, "labelled <pii>"},
	{"imported alias of an imported type", `import mid (DocAlias)
` + ifcTSink + `func use(d: DocAlias) -> unit ! {IO} = piisink(d.body)
export func main() -> unit ! {IO} = use({body: "x", title: "t"})`, "labelled <pii>"},
	{"generic imported type", `import lib (Box)
` + ifcTSink + `func use(b: Box[int]) -> unit ! {IO} = piisink(b.tag)
export func main() -> unit ! {IO} = use({v: 1, tag: "t"})`, "labelled <pii>"},
	{"label reached through an unlabelled module", `import mid (Outer)
` + ifcTSink + `func use(o: Outer) -> unit ! {IO} = piisink(o.d.body)
export func main() -> unit ! {IO} = use({d: {body: "x", title: "t"}, n: 1})`, "labelled <pii>"},
	{"module-alias qualified type", `import lib as L
` + ifcTSink + `func use(d: L.Doc) -> unit ! {IO} = piisink(d.body)
export func main() -> unit ! {IO} = use({body: "x", title: "t"})`, "labelled <pii>"},
	{"private type named by an exported one", `import lib (Nest)
` + ifcTSink + `func use(n: Nest) -> unit ! {IO} = piisink(n.p.s)
export func main() -> unit ! {IO} = use({p: {s: "x"}})`, "labelled <pii>"},
	{"imported non-record alias", `import lib (Secret)
` + ifcTSink + `func use(s: Secret) -> unit ! {IO} = piisink(s)
export func main() -> unit ! {IO} = use("x")`, "labelled <pii>"},

	{"unlabelled field of an imported record stays clean", `import lib (Doc)
` + ifcTSink + `func use(d: Doc) -> unit ! {IO} = piisink(d.title)
export func main() -> unit ! {IO} = use({body: "x", title: "t"})`, ""},
	{"local declaration shadows an imported name", `import lib (mkDoc)
` + ifcTSink + `type Doc = {body: string, title: string}
func use(d: Doc) -> unit ! {IO} = piisink(d.body)
export func main() -> unit ! {IO} = use({body: "x", title: "t"})`, ""},
	{"unlabelled sibling through an unlabelled module", `import mid (Outer)
` + ifcTSink + `func use(o: Outer) -> unit ! {IO} = piisink(o.d.title)
export func main() -> unit ! {IO} = use({d: {body: "x", title: "t"}, n: 1})`, ""},
}

func ifcTFixture(t *testing.T, app string) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("AILANG_NO_CACHE", "1")
	t.Setenv("AILANG_STDLIB_PATH", "")
	for name, src := range map[string]string{"lib.ail": ifcTLib, "mid.ail": ifcTMid, "facade.ail": ifcTFacade, "app.ail": "module app\n" + app + "\n"} {
		if err := os.WriteFile(name, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestIFCImportedTypeLabels(t *testing.T) {
	for _, row := range ifcTRows {
		t.Run(row.name, func(t *testing.T) {
			ifcTFixture(t, row.app)
			_, err := Run(Config{Mode: ModeCheck}, Source{Filename: "app.ail"})
			if row.want == "" {
				if err != nil {
					t.Fatalf("clean control rejected: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("labelled field reached a sink; want IFC error containing %q", row.want)
			}
			if msg := err.Error(); !strings.Contains(msg, "information-flow violation") || !strings.Contains(msg, row.want) || !strings.Contains(msg, "app.ail:") {
				t.Fatalf("want IFC error at app.ail containing %q, got: %v", row.want, err)
			}
		})
	}
}

// The labelled declarations travel in the cached interface: a library (and a
// label-free module naming its type) served from the compile cache still bind
// the importer.
func TestIFCImportedTypeLabelsWarmDependency(t *testing.T) {
	ifcTFixture(t, "import mid (Outer)\n"+ifcTSink+"export func main() -> unit ! {IO} = println(\"hi\")")
	t.Setenv("AILANG_NO_CACHE", "")
	t.Setenv("AILANG_CACHE_DIR", t.TempDir())
	cfg := Config{Mode: ModeCheck}
	src := Source{Filename: "app.ail"}
	if _, err := runModuleWithCacheDependencies(t.Context(), cfg, src, productionCacheDependencies()); err != nil {
		t.Fatalf("cold clean caller: %v", err)
	}
	leak := "module app\nimport mid (Outer)\n" + ifcTSink + "func use(o: Outer) -> unit ! {IO} = piisink(o.d.body)\nexport func main() -> unit ! {IO} = use({d: {body: \"x\", title: \"t\"}, n: 1})\n"
	if err := os.WriteFile("app.ail", []byte(leak), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := runModuleWithCacheDependencies(t.Context(), cfg, src, productionCacheDependencies())
	if err == nil || !strings.Contains(err.Error(), "labelled <pii>") {
		t.Fatalf("warm lib/mid, edited caller: leak accepted or wrong error: %v", err)
	}
}
