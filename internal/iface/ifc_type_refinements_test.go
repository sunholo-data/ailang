package iface

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/types"
)

// #2628: {not ℓ} refinements on fields of a type declaration change both
// IFCTypesDigest and the module interface digest; removing them restores it.
func TestIFCTypeRefinementsDigest(t *testing.T) {
	b := NewBuilder("test/refs", nil)

	mkRec := func(refs map[string][]string) *Iface {
		ifc := NewIface("test/refs")
		ifc.AddExport("id", &types.Scheme{Type: types.TInt}, true)
		ifc.IFCTypes = map[string]*IFCTypeDecl{
			"Req": {
				Body: &types.TRecord{Fields: map[string]types.Type{
					"body":  types.TString,
					"title": types.TString,
				}},
				Refinements: refs,
			},
		}
		return ifc
	}

	plain := mkRec(nil)
	secretBody := mkRec(map[string][]string{"/f:body": {"Secret"}})
	piiBody := mkRec(map[string][]string{"/f:body": {"PII"}})
	secretTitle := mkRec(map[string][]string{"/f:title": {"Secret"}})
	restored := mkRec(map[string][]string{})
	multiA := mkRec(map[string][]string{"/f:body": {"Secret", "PII"}})
	multiB := mkRec(map[string][]string{"/f:body": {"PII", "Secret"}})

	tdPlain := IFCTypesDigest(plain)
	tdSecretBody := IFCTypesDigest(secretBody)
	tdPIIBody := IFCTypesDigest(piiBody)
	tdSecretTitle := IFCTypesDigest(secretTitle)
	tdRestored := IFCTypesDigest(restored)

	if tdSecretBody == tdPlain {
		t.Fatal("adding {not Secret} to record field did not change IFCTypesDigest")
	}
	if tdPIIBody == tdSecretBody {
		t.Fatal("modifying {not Secret} to {not PII} did not change IFCTypesDigest")
	}
	if tdSecretTitle == tdSecretBody {
		t.Fatal("moving {not Secret} from body to title did not change IFCTypesDigest")
	}
	if tdRestored != tdPlain {
		t.Fatal("removing refinement did not restore IFCTypesDigest")
	}
	if IFCTypesDigest(multiA) != IFCTypesDigest(multiB) {
		t.Fatal("IFCTypesDigest was not order-independent for refinement labels")
	}

	dPlain, err := b.computeDigest(plain)
	if err != nil {
		t.Fatal(err)
	}
	dSecretBody, err := b.computeDigest(secretBody)
	if err != nil {
		t.Fatal(err)
	}
	dPIIBody, err := b.computeDigest(piiBody)
	if err != nil {
		t.Fatal(err)
	}
	dRestored, err := b.computeDigest(restored)
	if err != nil {
		t.Fatal(err)
	}
	if dSecretBody == dPlain {
		t.Fatal("adding {not Secret} to record field did not change interface digest")
	}
	if dPIIBody == dSecretBody {
		t.Fatal("modifying {not Secret} to {not PII} did not change interface digest")
	}
	if dRestored != dPlain {
		t.Fatal("removing refinement did not restore interface digest")
	}

	// ADT constructor field refinements also change both digests.
	mkADT := func(refs map[string][]string) *Iface {
		ifc := NewIface("test/refs")
		ifc.AddExport("id", &types.Scheme{Type: types.TInt}, true)
		ifc.IFCTypes = map[string]*IFCTypeDecl{
			"Wrap": {
				Ctors: []IFCTypeCtor{
					{Name: "Safe", Fields: []types.Type{types.TString}, Refinements: refs},
				},
			},
		}
		return ifc
	}
	adtPlain := mkADT(nil)
	adtSecret := mkADT(map[string][]string{"i:0": {"Secret"}})
	adtPII := mkADT(map[string][]string{"i:0": {"PII"}})
	if IFCTypesDigest(adtSecret) == IFCTypesDigest(adtPlain) {
		t.Fatal("adding {not Secret} to ADT ctor field did not change IFCTypesDigest")
	}
	if IFCTypesDigest(adtPII) == IFCTypesDigest(adtSecret) {
		t.Fatal("modifying {not Secret} to {not PII} on ADT ctor field did not change IFCTypesDigest")
	}
	dADTPlain, err := b.computeDigest(adtPlain)
	if err != nil {
		t.Fatal(err)
	}
	dADTSecret, err := b.computeDigest(adtSecret)
	if err != nil {
		t.Fatal(err)
	}
	if dADTSecret == dADTPlain {
		t.Fatal("adding {not Secret} to ADT ctor field did not change interface digest")
	}
}

func TestIFCTypeRefinementsMarshalRoundTrip(t *testing.T) {
	in := map[string]*IFCTypeDecl{
		"Plain": {
			Body: &types.TRecord{Fields: map[string]types.Type{"x": types.TString}},
		},
		"Req": {
			Body: &types.TRecord{Fields: map[string]types.Type{
				"body":  types.TString,
				"items": &types.TList{Element: types.TString},
			}},
			Refinements: map[string][]string{
				"/f:body":     {"Secret", "PII"},
				"/f:items/[]": {"Token"},
			},
		},
		"Wrap": {
			Ctors: []IFCTypeCtor{
				{Name: "Raw", Fields: []types.Type{types.TString}},
				{
					Name:        "Safe",
					Fields:      []types.Type{types.TString},
					Refinements: map[string][]string{"i:0": {"Secret"}},
				},
			},
		},
	}

	raw, err := MarshalIFCTypes(in)
	if err != nil {
		t.Fatalf("MarshalIFCTypes: %v", err)
	}
	// Verify empty refinements are omitted from JSON.
	var decodedMap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &decodedMap); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(decodedMap["Plain"], []byte("refinements")) {
		t.Fatalf("plain type should omit refinements key, got %s", decodedMap["Plain"])
	}

	out, err := UnmarshalIFCTypes(raw)
	if err != nil {
		t.Fatalf("UnmarshalIFCTypes: %v", err)
	}
	if got := IFCTypesDigest(&Iface{IFCTypes: out}); got != IFCTypesDigest(&Iface{IFCTypes: in}) {
		t.Fatalf("digest mismatch after round-trip: got %s, want %s", got, IFCTypesDigest(&Iface{IFCTypes: in}))
	}
	if got := out["Req"].Refinements["/f:body"]; len(got) != 2 || got[0] != "PII" || got[1] != "Secret" {
		t.Fatalf("Req /f:body refinements = %v, want [PII Secret]", got)
	}
	if got := out["Wrap"].Ctors[1].Refinements["i:0"]; len(got) != 1 || got[0] != "Secret" {
		t.Fatalf("Wrap.Safe i:0 refinements = %v, want [Secret]", got)
	}
}

func TestPublishedIFCTypesWithRefinementOnly(t *testing.T) {
	file := &ast.File{
		Decls: []ast.Node{
			&ast.TypeDecl{
				Name:     "Req",
				Exported: true,
				Definition: &ast.RecordType{
					Fields: []*ast.RecordField{
						{
							Name: "body",
							Type: &ast.LabelledType{
								Base:       &ast.SimpleType{Name: "string"},
								Refinement: &ast.RefinementExpr{NotLabel: "Secret"},
							},
						},
						{Name: "title", Type: &ast.SimpleType{Name: "string"}},
					},
				},
			},
		},
	}

	published := PublishedIFCTypes(types.NewTypeScope("lib"), file, nil)
	if published == nil || published["Req"] == nil {
		t.Fatalf("refinement-only type was not published: %+v", published)
	}
	got := published["Req"].Refinements["/f:body"]
	if len(got) != 1 || got[0] != "Secret" {
		t.Fatalf("published /f:body refinements = %v, want [Secret]", got)
	}
	// Type conversion itself must stay label-free for sink-only refinements.
	rec, ok := published["Req"].Body.(*types.TRecord)
	if !ok {
		t.Fatalf("expected *types.TRecord body, got %T", published["Req"].Body)
	}
	if _, isLabelled := rec.Fields["body"].(*types.TLabelled); isLabelled {
		t.Fatal("sink-only refinement leaked into TLabelled")
	}
}
