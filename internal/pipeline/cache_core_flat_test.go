package pipeline

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

func TestCoreFlatRoundTripMatchesGob(t *testing.T) {
	tailPat := core.CorePattern(&core.VarPattern{Name: "rest"})
	orig := &core.Program{
		Flags:             core.ProgramFlags{Lowered: true, Linked: true, LocalsUnique: true},
		NumVariantMissing: map[string]string{"foo": "unsupported"},
		InlineRowVariants: map[string]string{"inc_test_2": "inc$numF"},
		Decls: []core.CoreExpr{
			&core.Let{
				CoreNode: core.CoreNode{NodeID: 1, CoreSpan: ast.Pos{File: "a.ail", Line: 1, Column: 1}},
				Name:     "x",
				Value:    &core.Lit{CoreNode: core.CoreNode{NodeID: 2}, Kind: core.IntLit, Value: int64(42)},
				Body: &core.Let{
					CoreNode: core.CoreNode{NodeID: 3},
					Name:     "r",
					Value:    &core.Record{CoreNode: core.CoreNode{NodeID: 4}, Fields: map[string]core.CoreExpr{}},
					Body: &core.Match{
						CoreNode:   core.CoreNode{NodeID: 5},
						Scrutinee:  &core.Var{CoreNode: core.CoreNode{NodeID: 6}, Name: "x"},
						Exhaustive: true,
						Arms: []core.MatchArm{
							{
								Pattern: &core.ListPattern{
									Elements: []core.CorePattern{&core.LitPattern{Value: int64(1)}},
									Tail:     &tailPat,
								},
								Guard: &core.BinOp{
									CoreNode: core.CoreNode{NodeID: 7},
									Op:       ">",
									Left:     &core.Var{CoreNode: core.CoreNode{NodeID: 8}, Name: "x"},
									Right:    &core.Lit{CoreNode: core.CoreNode{NodeID: 9}, Kind: core.IntLit, Value: int64(0)},
								},
								Body: &core.App{
									CoreNode:    core.CoreNode{NodeID: 10},
									Func:        &core.VarGlobal{CoreNode: core.CoreNode{NodeID: 11}, Ref: core.GlobalRef{Module: "m", Name: "f"}},
									Args:        []core.CoreExpr{&core.Tuple{CoreNode: core.CoreNode{NodeID: 12}, Elements: []core.CoreExpr{&core.Lit{CoreNode: core.CoreNode{NodeID: 13}, Kind: core.StringLit, Value: "hi"}}}},
									TraceRedact: "secret",
								},
							},
							{
								Pattern: &core.RecordPattern{Fields: map[string]core.CorePattern{"a": &core.WildcardPattern{}}, Rest: true},
								Body: &core.RecordUpdate{
									CoreNode: core.CoreNode{NodeID: 14},
									Base:     &core.Var{CoreNode: core.CoreNode{NodeID: 15}, Name: "r"},
									Updates:  map[string]core.CoreExpr{"a": &core.Intrinsic{CoreNode: core.CoreNode{NodeID: 16}, Op: core.OpAdd, Args: []core.CoreExpr{&core.Lit{CoreNode: core.CoreNode{NodeID: 17}, Kind: core.IntLit, Value: int64(1)}, &core.Lit{CoreNode: core.CoreNode{NodeID: 18}, Kind: core.IntLit, Value: int64(2)}}}},
								},
							},
						},
					},
				},
			},
		},
		Meta: map[string]*core.DeclMeta{
			"f": {
				Name:     "f",
				IsExport: true,
				IsPure:   true,
				SID:      "s1",
				Contracts: []*core.Contract{
					{
						Kind:     core.RequiresKind,
						Expr:     &core.Forall{CoreNode: core.CoreNode{NodeID: 19}, Var: "i", Lo: &core.Lit{CoreNode: core.CoreNode{NodeID: 20}, Kind: core.IntLit, Value: int64(0)}, Hi: &core.Lit{CoreNode: core.CoreNode{NodeID: 21}, Kind: core.IntLit, Value: int64(10)}, Body: &core.Lit{CoreNode: core.CoreNode{NodeID: 22}, Kind: core.BoolLit, Value: true}},
						Message:  "ok",
						Location: "a.ail:1",
					},
				},
				ShowResidue: []core.ShowResidueNote{{ArgType: "float"}},
			},
		},
	}

	var plainBuf bytes.Buffer
	if err := gob.NewEncoder(&plainBuf).Encode(orig); err != nil {
		t.Fatalf("plain gob encode: %v", err)
	}
	var want core.Program
	if err := gob.NewDecoder(bytes.NewReader(plainBuf.Bytes())).Decode(&want); err != nil {
		t.Fatalf("plain gob decode: %v", err)
	}

	flatData, err := encodeCoreFlat(orig)
	if err != nil {
		t.Fatalf("encodeCoreFlat: %v", err)
	}
	got, err := decodeCoreFlat(flatData)
	if err != nil {
		t.Fatalf("decodeCoreFlat: %v", err)
	}
	if !reflect.DeepEqual(got, &want) {
		t.Fatalf("round-trip mismatch:\ngot:  %#v\nwant: %#v", got, &want)
	}
}

func TestConstantTable64RowsCheckFast(t *testing.T) {
	prev := types.SetEnvVarCrossCheck(false)
	defer types.SetEnvVarCrossCheck(prev)

	var b strings.Builder
	b.WriteString("module bench_tbl_64\n")
	b.WriteString("export type Field = { kind: string, label: string, required: bool, default_val: string, help: string, placeholder: string, pattern: string, section: string }\n")
	b.WriteString("export type Row = { f01: (string, Field), f02: (string, Field), f03: (string, Field), f04: (string, Field), f05: (string, Field), f06: (string, Field), f07: (string, Field), f08: (string, Field), f09: (string, Field), f10: (string, Field), f11: (string, Field), f12: (string, Field) }\n")
	b.WriteString("export pure func rows() -> [Row] = [\n")
	for i := 0; i < 64; i++ {
		fields := make([]string, 12)
		for j := 1; j <= 12; j++ {
			fields[j-1] = fmt.Sprintf(`f%02d: ("k%d_%d", { kind: "text", label: "L%d_%d", required: true, default_val: "", help: "h", placeholder: "p", pattern: "", section: "s" })`, j, i, j, i, j)
		}
		comma := ","
		if i == 63 {
			comma = ""
		}
		fmt.Fprintf(&b, "  { %s }%s\n", strings.Join(fields, ", "), comma)
	}
	b.WriteString("]\n")

	path := filepath.Join(t.TempDir(), "bench_tbl_64.ail")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err := Run(Config{DryLink: true, RelaxModules: true}, Source{Filename: path, Code: b.String()})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("pipeline.Run failed: %v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("64-row nested-record table took %v (want < 2s)", elapsed)
	}
}
