package types_test

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/types"
)

// #2628: {not ℓ} refinements carried on imported declared types must bind
// importer parameters and exported summaries identically to local declarations.
func TestIFCImportedTypeRefinements(t *testing.T) {
	scope := types.NewTypeScope("app")
	scope.BindExplicit("Req", types.TypeRef{Module: "lib", Name: "Req"})
	scope.BindExplicit("LowerReq", types.TypeRef{Module: "lib", Name: "LowerReq"})
	scope.BindExplicit("Wrap", types.TypeRef{Module: "lib", Name: "Wrap"})
	scope.BindExplicit("Safe", types.TypeRef{Module: "lib", Name: "Safe"})
	env := types.NewIFCTypeEnv(scope)
	env.AddAliasWithRefinements("lib", "Req", nil, &types.TRecord{
		Fields: map[string]types.Type{
			"body":  types.TString,
			"title": types.TString,
		},
	}, map[string][]string{"/f:body": {"Secret"}})
	env.AddAliasWithRefinements("lib", "LowerReq", nil, &types.TRecord{
		Fields: map[string]types.Type{
			"body": types.TString,
		},
	}, map[string][]string{"/f:body": {"secret"}})
	env.AddConstructorWithRefinements("lib", "Wrap", nil, "Safe", []types.Type{types.TString}, map[string][]string{"i:0": {"Secret"}})
	env.AddConstructorWithRefinements("lib", "Wrap", nil, "Raw", []types.Type{types.TString}, nil)
	env.BindConstructor("Safe", "lib", "Wrap")
	env.BindConstructor("Raw", "lib", "Wrap")
	env.AddAliasWithRefinements("lib", "Safe", nil, types.TString, map[string][]string{"": {"Secret"}})

	// Exported summary for a function taking an imported refined record must
	// carry Forbidden: ["Secret"].
	appSummaryFile := parseIFC(t, `module app
export pure func takeReq(r: Req) -> string { r.body }
export pure func takeWrap(w: Wrap) -> int { 0 }
export pure func takeSafe(s: Safe) -> string { s }
`)
	sums, err := types.AnalyzeModuleIFCWithImports(appSummaryFile, types.IFCImports{Types: env})
	if err != nil {
		t.Fatalf("AnalyzeModuleIFCWithImports: %v", err)
	}
	for _, fn := range []string{"takeReq", "takeWrap", "takeSafe"} {
		forb := sums[fn].Params[0].Forbidden
		if len(forb) != 1 || forb[0] != "Secret" {
			t.Fatalf("%s exported Forbidden = %v, want [Secret]", fn, forb)
		}
	}

	// CheckModuleIFCWithImports enforces {not Secret} on imported types and
	// accepts non-Secret values.
	for _, tc := range []struct {
		name, src string
		want      types.TypeErrorKind
	}{
		{
			name: "record field rejects Secret",
			src: `module app
pure func mkSecret() -> string<Secret> { "s" }
pure func take(r: Req) -> string { r.body }
export pure func main() -> string { take({ body: mkSecret(), title: "t" }) }`,
			want: types.SinkRefinementError,
		},
		{
			name: "record field accepts Public",
			src: `module app
pure func mkPublic() -> string<Public> { "p" }
pure func take(r: Req) -> string { r.body }
export pure func main() -> string { take({ body: mkPublic(), title: "t" }) }`,
		},
		{
			name: "record unrefined sibling accepts Secret",
			src: `module app
pure func mkSecret() -> string<Secret> { "s" }
pure func take(r: Req) -> string { r.title }
export pure func main() -> string { take({ body: "ok", title: mkSecret() }) }`,
		},
		{
			name: "ADT refined ctor rejects Secret",
			src: `module app
pure func mkSecret() -> string<Secret> { "s" }
pure func take(w: Wrap) -> int { 0 }
export pure func main() -> int { take(Safe(mkSecret())) }`,
			want: types.SinkRefinementError,
		},
		{
			name: "ADT refined ctor accepts Public",
			src: `module app
pure func mkPublic() -> string<Public> { "p" }
pure func take(w: Wrap) -> int { 0 }
export pure func main() -> int { take(Safe(mkPublic())) }`,
		},
		{
			name: "ADT unrefined ctor accepts Secret",
			src: `module app
pure func mkSecret() -> string<Secret> { "s" }
pure func take(w: Wrap) -> int { 0 }
export pure func main() -> int { take(Raw(mkSecret())) }`,
		},
		{
			name: "unannotated wrapper enforces imported refinement with no local LabelledType",
			src: `module app
pure func take(r: LowerReq) -> string { r.body }
pure func wrap(x) -> string { take(x) }
export pure func main() -> string { wrap(secret("s")) }`,
			want: types.SinkRefinementError,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errs := types.CheckModuleIFCWithImports(parseIFC(t, tc.src), types.IFCImports{Types: env})
			if tc.want == "" {
				if len(errs) != 0 {
					t.Fatalf("clean call rejected: %v", errs)
				}
				return
			}
			if len(errs) != 1 || errs[0].Kind != tc.want || !strings.Contains(strings.ToLower(errs[0].Message), "secret") {
				t.Fatalf("want one %s mentioning secret, got %v", tc.want, errs)
			}
		})
	}
}

func TestIFCTypesCarryLabelsRefinementOnly(t *testing.T) {
	refined := parseIFC(t, `module lib
export type Req = { body: string{not Secret}, title: string }
`)
	if !types.IFCTypesCarryLabels(refined, nil) {
		t.Fatal("IFCTypesCarryLabels returned false for a type declaring only {not Secret}")
	}
	plain := parseIFC(t, `module lib
export type Req = { body: string, title: string }
`)
	if types.IFCTypesCarryLabels(plain, nil) {
		t.Fatal("IFCTypesCarryLabels returned true for an unlabelled, unrefined type")
	}
}
