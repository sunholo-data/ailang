package smt

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
)

func TestBV64ContractRetryRouting(t *testing.T) {
	app := &core.App{Func: &core.VarGlobal{Ref: core.GlobalRef{Module: "$builtin", Name: "bitwiseAnd_Int"}}}
	bitwise := unsupportedBuiltinApplication{"bitwiseAnd_Int", app}
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{bitwise, false},
		{contractClauseError{"requires", bitwise}, true},
		{contractClauseError{"ensures", fmt.Errorf("inner let: %w", bitwise)}, true},
		{contractClauseError{"ensures", unsupportedBuiltinApplication{"str_split", app}}, false},
		{contractClauseError{"ensures", fmt.Errorf("%w: bitwiseAnd_Int in message only", ErrUnsupportedConstruct)}, false},
	} {
		if got := retryBV64Contract(tc.err); got != tc.want {
			t.Errorf("retryBV64Contract(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

func TestBV64OverflowPredicateEquivalence(t *testing.T) {
	if !Z3Available() {
		t.Skip("Z3 unavailable")
	}
	cfg := SolverConfig{Timeout: 15 * time.Second}
	probe, err := Solve("(set-logic QF_BV)\n(assert (bvsaddo #x7fffffffffffffff #x0000000000000001))\n(check-sat)\n", cfg)
	if err != nil {
		t.Fatal(err)
	}
	if probe.Status == StatusError && strings.Contains(probe.Error, "unknown constant bvsaddo") {
		t.Skip("Z3 does not support standardized bitvector overflow operators")
	}
	if probe.Status != StatusCounterexample {
		t.Fatalf("overflow operator probe: %+v", probe)
	}

	for _, tc := range []struct {
		arithmetic string
		overflow   string
		operands   []string
	}{
		{"+", "bvsaddo", []string{"a", "b"}},
		{"-", "bvssubo", []string{"a", "b"}},
		{"-", "bvnego", []string{"a"}},
		// A constant multiplicand keeps the 128-bit equivalence query
		// tractable on solvers that skip arithmetic sharing here.
		{"*", "bvsmulo", []string{"a", bv64Literal(2)}},
	} {
		t.Run(tc.overflow, func(t *testing.T) {
			obligations := []string{}
			previousFacts, previousOn := activeCallFacts, obligationsOn
			activeCallFacts, obligationsOn = &obligations, true
			defer func() { activeCallFacts, obligationsOn = previousFacts, previousOn }()
			bv64Arith(tc.arithmetic, tc.operands)
			if len(obligations) != 1 {
				t.Fatalf("want one overflow obligation, got %v", obligations)
			}
			parsed, err := ParseSExprs(obligations[0])
			if err != nil || len(parsed) != 1 || len(parsed[0].List) < 3 {
				t.Fatalf("invalid obligation %q: %v", obligations[0], err)
			}
			noOverflow := parsed[0].List[2]
			script := fmt.Sprintf("(set-logic ALL)\n(declare-const a %s)\n(declare-const b %s)\n(assert (= %s (%s %s)))\n(check-sat)\n",
				bv64Sort, bv64Sort, noOverflow, tc.overflow, strings.Join(tc.operands, " "))
			result, err := Solve(script, cfg)
			if err != nil || result.Status != StatusVerified {
				t.Fatalf("%s predicate disagrees or was undecided: %+v (%v)", tc.overflow, result, err)
			}
		})
	}
}

func TestBV64SignedWitness(t *testing.T) {
	for _, text := range []string{"#x8000000000000000", "#b1" + strings.Repeat("0", 63), "(_ bv9223372036854775808 64)"} {
		term, err := ParseSExprs(text)
		if err != nil || len(term) != 1 {
			t.Fatalf("parse %q: %v", text, err)
		}
		model := []ModelBinding{{Name: ParamRenamePrefix + "x", Sort: bv64Sort, Value: text, Term: term[0]}}
		args, err := witnessArgs([]FunctionParam{{Name: "x"}}, model, "")
		if err != nil {
			t.Fatal(err)
		}
		const minInt64 int64 = -1 << 63
		literal, ok := args[0].Literal.(*ast.Literal)
		if !ok || literal.Kind != ast.IntLit || literal.Value != minInt64 {
			t.Errorf("witness %q did not decode as the minimum signed int: %+v", text, args[0])
		}
	}
}

func TestModelBV64_TwosComplementEdges(t *testing.T) {
	cases := map[string]int64{
		"#x0000000000000000": 0,
		"#x7fffffffffffffff": 9223372036854775807,
		"#x8000000000000000": -9223372036854775808,
		"#xffffffffffffffff": -1,
		"#b1111111111111111111111111111111111111111111111111111111111111110": -2,
		"(_ bv5 64)":                    5,
		"(_ bv18446744073709551615 64)": -1,
	}
	for src, want := range cases {
		terms, err := ParseSExprs(src)
		if err != nil || len(terms) != 1 {
			t.Fatalf("parse %s: %v", src, err)
		}
		got, err := modelBV64(terms[0])
		if err != nil || got != want {
			t.Errorf("modelBV64(%s) = %d, %v; want %d", src, got, err, want)
		}
	}
}
