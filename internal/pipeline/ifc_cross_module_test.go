package pipeline

import (
	"os"
	"strings"
	"testing"
)

// M-IFC-CROSS-MODULE M3 (#1134): a library's IFC contract — sink refinements,
// positive parameter labels, declared/intrinsic return labels and Declassify
// authority — binds its importers exactly as it binds callers in its own module.

const ifcXLib = `module lib
import std/secret (secret)
export pure func gate(body: string{not email}) -> string { body }
export pure func fromInbox(raw: string) -> string<email> { raw }
export func fetch(ref: string) -> string ! {Secret} { secret(ref, "test") }
export pure func q(s: string<sqlsafe>) -> string { s }
export func scrub(raw: string) -> string ! {Declassify[label=email]} { raw }
export func bare(raw: string) -> string ! {Declassify} { raw }
export pure func ident(x: string) -> string { x }
export func apply(f: string -> string, x: string) -> string { f(x) }
export pure func safe(raw: string) -> string<sqlsafe> { raw }
export type Q = { q: string<sqlsafe>, note: string }
export pure func qList(xs: [string<sqlsafe>]) -> int { 0 }
export pure func qRec(r: { q: string<sqlsafe> }) -> int { 0 }
export pure func qNamed(r: Q) -> int { 0 }
export pure func qTup(t: (string<sqlsafe>, int)) -> int { 0 }
export pure func gateList(xs: [string{not email}]) -> int { 0 }
-- #2187: unannotated wrappers and HOFs whose parameter rules are inferred.
export pure func wrapGate(x: string) -> string { gate(x) }
export pure func wrapQ(x: string) -> string { q(x) }
pure func qClean(s: string<clean>) -> string { s }
export pure func wrapBoth(x: string) -> string { let _ = q(x); qClean(x) }
export pure func feedEmail(f: (string) -> string) -> string { f(fromInbox("e")) }
-- #2196: function-typed parameter return bounds exported across modules.
export pure func takeSafeFn(f: (string) -> string<sqlsafe>) -> int { 0 }
export pure func takeNoEmailFn(f: (string) -> string{not email}) -> int { 0 }
`

// mid re-exports lib's taint and inferred sink demands through unannotated wrappers.
const ifcXMid = `module mid
import lib (fetch, wrapGate)
export func get(ref: string) -> string ! {Secret} { fetch(ref) }
export pure func forwardGate(x: string) -> string { wrapGate(x) }
`

type ifcXRow struct {
	name string
	app  string
	want string // "" = must compile; otherwise a substring of the IFC error
}

var ifcXRows = []ifcXRow{
	{"selective sink (#1134 repro)", `import lib (gate)
pure func src(raw: string) -> string<email> { raw }
export func main() -> string { gate(src("evil")) }`, `reaches parameter "body" of imported function lib.gate`},
	{"imported source into imported sink", `import lib (gate, fromInbox)
export func main() -> string { gate(fromInbox("evil")) }`, "forbids it (string{not email})"},
	{"renamed import", `import lib (gate as g, fromInbox)
export func main() -> string { g(fromInbox("evil")) }`, "imported function lib.gate"},
	{"qualified module alias", `import lib as L
export func main() -> string { L.gate(L.fromInbox("evil")) }`, "imported function lib.gate"},
	{"declared return into local sink", `import lib (fromInbox)
pure func sink(b: string{not email}) -> string { b }
export func main() -> string { sink(fromInbox("evil")) }`, `parameter "b" which forbids it`},
	{"intrinsic return into local sink", `import lib (fetch)
pure func sink(b: string{not secret}) -> string { b }
export func main() -> string ! {Secret} { sink(fetch("op://x")) }`, "labelled <secret>"},
	{"transitive intrinsic through mid", `import mid (get)
pure func sink(b: string{not secret}) -> string { b }
export func main() -> string ! {Secret} { sink(get("op://x")) }`, "labelled <secret>"},
	{"imported Check C", `import lib (q, fromInbox)
export func main() -> string { q(fromInbox("evil")) }`, "does not cover it"},
	{"transparent import joins args", `import lib (gate, ident, fromInbox)
export func main() -> string { gate(ident(fromInbox("evil"))) }`, "forbids it"},
	{"closure body taint", `import lib (gate, fromInbox)
export func main() -> string { let f = \u. fromInbox("evil") in gate(f(0)) }`, "forbids it"},
	{"local unannotated wrapper", `import lib (gate, fromInbox)
func forward(x: string) -> string { gate(x) }
export func main() -> string { forward(fromInbox("evil")) }`, "forbids it"},
	{"imported sink as HOF argument", `import lib (apply, gate, fromInbox)
export func main() -> string { apply(gate, fromInbox("evil")) }`, "forbids it"},
	{"imported sink via alias", `import lib (gate, fromInbox)
export func main() -> string { let g = gate in g(fromInbox("evil")) }`, "forbids it"},
	{"scoped declassifier does not cover other labels", `import lib (scrub, fetch)
pure func sink(b: string{not secret}) -> string { b }
export func main() -> string ! {Secret, Declassify[label=email]} { sink(scrub(fetch("op://x"))) }`, "labelled <secret>"},
	// #2185 review: a label or refinement nested in an imported parameter's
	// type binds the importer too (ifc_param_bound.go).
	{"imported list element Check C", `import lib (qList, fromInbox)
export func main() -> int { qList([fromInbox("evil")]) }`, `parameter "xs" of imported function lib.qList`},
	{"imported record field Check C", `import lib (qRec, fromInbox)
export func main() -> int { qRec({ q: fromInbox("evil") }) }`, "does not cover it"},
	{"imported declared record Check C", `import lib (qNamed, fromInbox)
export func main() -> int { qNamed({ q: fromInbox("evil"), note: "" }) }`, "does not cover it"},
	{"imported tuple element Check C", `import lib (qTup, fromInbox)
export func main() -> int { qTup((fromInbox("evil"), 1)) }`, "does not cover it"},
	{"imported list element sink", `import lib (gateList, fromInbox)
export func main() -> int { gateList([fromInbox("evil")]) }`, "forbids it (string{not email})"},
	// #2187: inferred parameter rules cross module boundaries.
	{"inferred sink across module boundary (#2187)", `import lib (wrapGate, fromInbox)
export func main() -> string { wrapGate(fromInbox("evil")) }`, `parameter "x" of imported function lib.wrapGate`},
	{"transitive inferred sink across two modules (#2187)", `import mid (forwardGate)
import lib (fromInbox)
export func main() -> string { forwardGate(fromInbox("evil")) }`, `parameter "x" of imported function mid.forwardGate`},
	{"inferred positive cover across module boundary (#2187)", `import lib (wrapQ, fromInbox)
export func main() -> string { wrapQ(fromInbox("evil")) }`, "does not cover it"},
	{"inferred contradictory covers across module boundary (#2187)", `import lib (wrapBoth, safe)
export func main() -> string { wrapBoth(safe("x")) }`, "does not cover it"},
	{"inferred HOF applied-at label across module boundary (#2187)", `import lib (feedEmail)
pure func localSink(body: string{not email}) -> string { body }
export func main() -> string { feedEmail(localSink) }`, "forbids it (string{not email})"},
	// #2196: function-typed parameter return bounds across module boundaries.
	{"imported func-param return cover (#2196)", `import lib (takeSafeFn, fromInbox)
export func main() -> int { takeSafeFn(fromInbox) }`, "does not cover it"},
	{"imported func-param return refinement (#2196)", `import lib (takeNoEmailFn, fromInbox)
export func main() -> int { takeNoEmailFn(fromInbox) }`, "forbids it (string{not email})"},

	{"clean literal into imported inferred wrapper (#2187)", `import lib (wrapGate)
export func main() -> string { wrapGate("hello") }`, ""},
	{"clean literal into imported contradictory wrapper (#2187)", `import lib (wrapBoth)
export func main() -> string { wrapBoth("hello") }`, ""},
	{"clean callback into imported HOF (#2187)", `import lib (feedEmail)
pure func localClean(s: string) -> string { s }
export func main() -> string { feedEmail(localClean) }`, ""},
	{"covered func into imported func-param return cover (#2196)", `import lib (takeSafeFn, safe)
export func main() -> int { takeSafeFn(safe) }`, ""},
	{"clean literal into imported sink", `import lib (gate)
export func main() -> string { gate("hello") }`, ""},
	{"literal into imported positive label", `import lib (q)
export func main() -> string { q("select 1") }`, ""},
	{"scoped imported declassify", `import lib (gate, scrub, fromInbox)
export func main() -> string ! {Declassify[label=email]} { gate(scrub(fromInbox("evil"))) }`, ""},
	{"bare imported declassify", `import lib (gate, bare, fromInbox)
export func main() -> string ! {Declassify} { gate(bare(fromInbox("evil"))) }`, ""},
	{"covered list into imported list", `import lib (qList, safe)
export func main() -> int { qList(["select 1", safe("x")]) }`, ""},
	{"covered record into imported record", `import lib (qRec, qNamed, safe)
export func main() -> int { qRec({ q: safe("x") }) + qNamed({ q: safe("y"), note: "n" }) }`, ""},
	{"literal tuple into imported tuple", `import lib (qTup)
export func main() -> int { qTup(("x", 1)) }`, ""},
	{"clean list into imported list sink", `import lib (gateList)
export func main() -> int { gateList(["hi"]) }`, ""},
	{"lexical shadow of imported sink", `import lib (gate, fromInbox)
export func main() -> string { let gate = \x. x in gate(fromInbox("evil")) }`, ""},
	{"unrelated label into imported sink", `import lib (gate, fetch)
export func main() -> string ! {Secret} { gate(fetch("op://x")) }`, ""},
}

func ifcXFixture(t *testing.T, app string) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("AILANG_NO_CACHE", "1")
	t.Setenv("AILANG_STDLIB_PATH", "")
	for name, src := range map[string]string{"lib.ail": ifcXLib, "mid.ail": ifcXMid, "app.ail": "module app\n" + app + "\n"} {
		if err := os.WriteFile(name, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestIFCCrossModuleContracts(t *testing.T) {
	for _, row := range ifcXRows {
		t.Run(row.name, func(t *testing.T) {
			ifcXFixture(t, row.app)
			_, err := Run(Config{Mode: ModeCheck}, Source{Filename: "app.ail"})
			if row.want == "" {
				if err != nil {
					t.Fatalf("clean control rejected: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("leak accepted; want IFC error containing %q", row.want)
			}
			msg := err.Error()
			if !strings.Contains(msg, "information-flow violation") || !strings.Contains(msg, row.want) {
				t.Fatalf("want IFC error containing %q, got: %v", row.want, err)
			}
			if !strings.Contains(msg, "app.ail:") {
				t.Fatalf("error does not name the caller location: %v", err)
			}
		})
	}
}

// A dependency served from the compile cache still binds its importer: the
// cached interface carries the summary the caller's gate reads.
func TestIFCCrossModuleWarmDependency(t *testing.T) {
	ifcXFixture(t, "import lib (gate)\nexport func main() -> string { gate(\"hello\") }")
	t.Setenv("AILANG_NO_CACHE", "")
	t.Setenv("AILANG_CACHE_DIR", "")
	cfg := Config{Mode: ModeCheck}
	src := Source{Filename: "app.ail"}
	if _, err := runModuleWithCacheDependencies(t.Context(), cfg, src, productionCacheDependencies()); err != nil {
		t.Fatalf("cold clean caller: %v", err)
	}
	leak := "module app\nimport lib (gate, fromInbox)\nexport func main() -> string { gate(fromInbox(\"evil\")) }\n"
	if err := os.WriteFile("app.ail", []byte(leak), 0600); err != nil {
		t.Fatal(err)
	}
	for _, run := range []string{"warm lib, edited caller", "warm lib, warm caller attempt"} {
		_, err := runModuleWithCacheDependencies(t.Context(), cfg, src, productionCacheDependencies())
		if err == nil || !strings.Contains(err.Error(), "imported function lib.gate") {
			t.Fatalf("%s: leak accepted or wrong error: %v", run, err)
		}
	}
}

// The published cross-module examples keep their documented verdicts.
func TestIFCCrossModuleExamples(t *testing.T) {
	t.Chdir("../..")
	t.Setenv("AILANG_NO_CACHE", "1")
	for _, tc := range []struct{ file, want string }{
		{"examples/runnable/secrets/ifc_xmod_lib.ail", ""},
		{"examples/runnable/secrets/ifc_xmod_app.ail", ""},
		{"examples/runnable/secrets/ifc_xmod_leak.ail", `reaches parameter "body" of imported function examples/runnable/secrets/ifc_xmod_lib.deliver`},
	} {
		_, err := Run(Config{Mode: ModeCheck}, Source{Filename: tc.file})
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", tc.file, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: want IFC error containing %q, got %v", tc.file, tc.want, err)
		}
	}
}
