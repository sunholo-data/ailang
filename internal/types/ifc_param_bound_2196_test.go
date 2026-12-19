package types_test

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/types"
)

// #2196: function-typed parameters' return labels are covariant bounds
// enforced on both lambdas and named function references, while parameter
// positions remain contravariant.
func TestIFCFunctionParamReturnLabels(t *testing.T) {
	decls := `module app
pure func fromInbox(raw: string) -> string<email> { raw }
pure func trusted(raw: string) -> string<sqlsafe> { raw }
pure func src(raw: string) -> string<arg> { raw }
pure func ident(raw: string) -> string { raw }
pure func gate(body: string{not email}) -> string { body }
pure func takeSafeFn(f: (string) -> string<sqlsafe>) -> int { 0 }
pure func takeNoEmailFn(f: (string) -> string{not email}) -> int { 0 }
pure func takeCurriedSafe(f: () -> ((string) -> string<sqlsafe>)) -> int { 0 }
pure func takeCb(k: (string<sqlsafe>) -> string) -> int { 0 }
pure func takeRecFn(r: { cb: (string) -> string<sqlsafe>, other: string<email> }) -> int { 0 }
pure func mkFromInbox() -> ((string) -> string) { fromInbox }
`
	for _, tc := range []struct {
		name, body string
		want       types.TypeErrorKind
	}{
		{"named func violates return cover", `takeSafeFn(fromInbox)`, types.ParamLabelCoverError},
		{"lambda violates return cover", `takeSafeFn(\x. fromInbox(x))`, types.ParamLabelCoverError},
		{"named func satisfies return cover", `takeSafeFn(trusted)`, ""},
		{"unlabelled func satisfies return cover", `takeSafeFn(ident)`, ""},
		{"lambda satisfies return cover", `takeSafeFn(\x. trusted(x))`, ""},
		{"named func violates return refinement", `takeNoEmailFn(fromInbox)`, types.SinkRefinementError},
		{"lambda violates return refinement", `takeNoEmailFn(\x. fromInbox(x))`, types.SinkRefinementError},
		{"unrelated label satisfies return refinement", `takeNoEmailFn(src)`, ""},
		{"curried lambda violates inner return cover", `takeCurriedSafe(\u. fromInbox)`, types.ParamLabelCoverError},
		{"curried func satisfies inner return cover", `takeCurriedSafe(\u. trusted)`, ""},
		{"contravariant param label does not bound named func", `takeCb(fromInbox)`, ""},
		{"contravariant param label does not bound lambda", `takeCb(\x. fromInbox(x))`, ""},
		{"named func alias carries return label to sink", `{ let f = fromInbox; let _ = gate(f("x")); 0 }`, types.SinkRefinementError},
		{"record with swapped func return and sibling field", `takeRecFn({ cb: fromInbox, other: trusted("x") })`, types.ParamLabelCoverError},
		{"record with matching func return and sibling field", `takeRecFn({ cb: trusted, other: fromInbox("x") })`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errs := types.CheckModuleIFC(parseIFC(t, decls+"export func main() -> int { "+tc.body+" }\n"))
			if tc.want == "" {
				if len(errs) != 0 {
					t.Fatalf("clean control rejected: %v", errs)
				}
				return
			}
			if len(errs) == 0 || errs[0].Kind != tc.want {
				t.Fatalf("want %s, got %v", tc.want, errs)
			}
		})
	}
}

// #2196: position-precise structural bounds distinguish sibling record fields,
// tuple elements, ADT constructor fields, and list-of-composite elements.
func TestIFCPositionPreciseStructuralBounds(t *testing.T) {
	decls := `module app
type Q = { q: string<sqlsafe>, note: string }
type Pair = MkPair(string<sqlsafe>, string<email>)
pure func trusted(raw: string) -> string<sqlsafe> { raw }
pure func email(raw: string) -> string<email> { raw }
pure func takeTwo(r: { a: string<sqlsafe>, b: string<email> }) -> int { 0 }
pure func takeTwoList(xs: [{ a: string<sqlsafe>, b: string<email> }]) -> int { 0 }
pure func takePair(p: (string<sqlsafe>, string<email>)) -> int { 0 }
pure func takeADT(p: Pair) -> int { 0 }
pure func takeQ(r: Q) -> int { 0 }
pure func takeRefRec(r: { a: string{not email}, b: string }) -> int { 0 }
pure func wrapXY(x: string, y: string) -> int { takeTwo({ a: x, b: y }) }
pure func wrapRec(r: { a: string, b: string }) -> int { takeTwo(r) }
`
	for _, tc := range []struct {
		name, body string
		want       types.TypeErrorKind
	}{
		{"swapped record fields", `takeTwo({ a: email("y"), b: trusted("x") })`, types.ParamLabelCoverError},
		{"swapped record fields via let", `{ let r = { a: email("y"), b: trusted("x") }; takeTwo(r) }`, types.ParamLabelCoverError},
		{"swapped record fields via update", `{ let r = { a: trusted("x"), b: email("y") }; takeTwo({ r | a: email("z") }) }`, types.ParamLabelCoverError},
		{"matching record fields", `takeTwo({ a: trusted("x"), b: email("y") })`, ""},
		{"swapped tuple elements", `takePair((email("y"), trusted("x")))`, types.ParamLabelCoverError},
		{"swapped tuple elements via let", `{ let p = (email("y"), trusted("x")); takePair(p) }`, types.ParamLabelCoverError},
		{"matching tuple elements", `takePair((trusted("x"), email("y")))`, ""},
		{"swapped ADT constructor fields", `takeADT(MkPair(email("y"), trusted("x")))`, types.ParamLabelCoverError},
		{"matching ADT constructor fields", `takeADT(MkPair(trusted("x"), email("y")))`, ""},
		{"list of swapped records", `takeTwoList([{ a: email("y"), b: trusted("x") }])`, types.ParamLabelCoverError},
		{"list of matching records", `takeTwoList([{ a: trusted("x"), b: email("y") }])`, ""},
		{"wrapper constructing record with swapped args", `wrapXY(email("y"), trusted("x"))`, types.ParamLabelCoverError},
		{"wrapper constructing record with matching args", `wrapXY(trusted("x"), email("y"))`, ""},
		{"wrapper forwarding swapped record", `wrapRec({ a: email("y"), b: trusted("x") })`, types.ParamLabelCoverError},
		{"wrapper forwarding matching record", `wrapRec({ a: trusted("x"), b: email("y") })`, ""},
		{"unlabelled sibling field beside labelled field", `takeQ({ q: trusted("x"), note: email("y") })`, ""},
		{"refinement on field a only: clean a, email b", `takeRefRec({ a: "ok", b: email("y") })`, ""},
		{"refinement on field a only: email a", `takeRefRec({ a: email("y"), b: "ok" })`, types.SinkRefinementError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errs := types.CheckModuleIFC(parseIFC(t, decls+"export func main() -> int { "+tc.body+" }\n"))
			if tc.want == "" {
				if len(errs) != 0 {
					t.Fatalf("clean control rejected: %v", errs)
				}
				return
			}
			if len(errs) == 0 || errs[0].Kind != tc.want {
				t.Fatalf("want %s, got %v", tc.want, errs)
			}
			for _, e := range errs {
				if strings.Contains(e.Message, "ρ") {
					t.Errorf("label variable leaked into diagnostic: %s", e.Message)
				}
			}
		})
	}
}

// #2187: AnalyzeModuleIFC exports inferred parameter demands (Forbidden, Label,
// StrictBottom) and HOF Applied labels so they cross module boundaries.
func TestIFCExportInferredParamRules(t *testing.T) {
	src := `module lib
pure func gate(body: string{not email}) -> string { body }
pure func qSql(s: string<sqlsafe>) -> string { s }
pure func qClean(s: string<clean>) -> string { s }
pure func fromInbox(raw: string) -> string<email> { raw }
pure func takeTwo(r: { a: string<sqlsafe>, b: string<email> }) -> int { 0 }

export pure func wrapGate(x: string) -> string { gate(x) }
export pure func wrapGate2(y: string) -> string { wrapGate(y) }
export pure func wrapSql(x: string) -> string { qSql(x) }
export pure func wrapBoth(x: string) -> string { let _ = qSql(x); qClean(x) }
export pure func feedEmail(f: (string) -> string) -> string { f(fromInbox("e")) }
export pure func wrapXY(x: string, y: string) -> int { takeTwo({ a: x, b: y }) }
`
	out, err := types.AnalyzeModuleIFC(parseIFC(t, src), nil)
	if err != nil {
		t.Fatal(err)
	}
	if fs := out["wrapGate"].Params[0].Forbidden; len(fs) != 1 || fs[0] != "email" {
		t.Errorf("wrapGate forbidden = %v, want [email]", fs)
	}
	if fs := out["wrapGate2"].Params[0].Forbidden; len(fs) != 1 || fs[0] != "email" {
		t.Errorf("wrapGate2 forbidden = %v, want [email]", fs)
	}
	if l := out["wrapSql"].Params[0].Label.Decode(); !types.LabelEqual(l, types.LabelConst("sqlsafe")) {
		t.Errorf("wrapSql label = %v, want <sqlsafe>", l)
	}
	if p := out["wrapBoth"].Params[0]; !p.StrictBottom || !types.LabelEqual(p.Label.Decode(), types.LabelBottom()) {
		t.Errorf("wrapBoth param = %+v, want StrictBottom=true with bottom label", p)
	}
	if l := out["feedEmail"].Params[0].Applied.Decode(); !types.LabelEqual(l, types.LabelConst("email")) {
		t.Errorf("feedEmail applied = %v, want <email>", l)
	}
	if l := out["wrapXY"].Params[0].Label.Decode(); !types.LabelEqual(l, types.LabelConst("sqlsafe")) {
		t.Errorf("wrapXY x label = %v, want <sqlsafe>", l)
	}
	if l := out["wrapXY"].Params[1].Label.Decode(); !types.LabelEqual(l, types.LabelConst("email")) {
		t.Errorf("wrapXY y label = %v, want <email>", l)
	}
}
