package eval

import (
	"math"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

func blit(b bool) core.CoreExpr {
	return &core.Lit{Kind: core.BoolLit, Value: b}
}

func TestEvalCoreForall_TrueAndHalfOpen(t *testing.T) {
	ev := newTestEvaluator()

	// forall i: 0..3 => i >= 0  (true)
	expr := &core.Forall{Var: "i", Lo: ilit(0), Hi: ilit(3), Body: bin(">=", v("i"), ilit(0))}
	got, err := ev.evalCore(expr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b, ok := got.(*BoolValue); !ok || !b.Value {
		t.Fatalf("got %#v, want BoolValue{true}", got)
	}

	// Half-open [0, 3): i < 3 is true
	expr = &core.Forall{Var: "i", Lo: ilit(0), Hi: ilit(3), Body: bin("<", v("i"), ilit(3))}
	got, err = ev.evalCore(expr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b, ok := got.(*BoolValue); !ok || !b.Value {
		t.Fatalf("got %#v, want BoolValue{true}", got)
	}

	// Half-open [0, 3): i < 2 is false (fails at i = 2)
	expr = &core.Forall{Var: "i", Lo: ilit(0), Hi: ilit(3), Body: bin("<", v("i"), ilit(2))}
	got, err = ev.evalCore(expr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b, ok := got.(*BoolValue); !ok || b.Value {
		t.Fatalf("got %#v, want BoolValue{false}", got)
	}
}

func TestEvalCoreForall_VacuousRanges(t *testing.T) {
	ev := newTestEvaluator()

	for _, tc := range []struct {
		name   string
		lo, hi int
	}{
		{"empty_0_0", 0, 0},
		{"inverted_5_2", 5, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expr := &core.Forall{Var: "i", Lo: ilit(tc.lo), Hi: ilit(tc.hi), Body: blit(false)}
			got, err := ev.evalCore(expr)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if b, ok := got.(*BoolValue); !ok || !b.Value {
				t.Fatalf("got %#v, want BoolValue{true}", got)
			}
		})
	}
}

func TestEvalCoreForall_ShortCircuitsAndRestoresEnv(t *testing.T) {
	ev := newTestEvaluator()
	ev.env.Set("i", &IntValue{Value: 99})

	// Fails at i == 1; i == 2 would trigger undefined-variable error if evaluated.
	body := &core.If{
		Cond: bin("==", v("i"), ilit(2)),
		Then: v("should_not_eval"),
		Else: bin("!=", v("i"), ilit(1)),
	}
	expr := &core.Forall{Var: "i", Lo: ilit(0), Hi: bin("-", v("i"), ilit(96)), Body: body}
	got, err := ev.evalCore(expr)
	if err != nil {
		t.Fatalf("unexpected error (short-circuit or outer-bound env failed): %v", err)
	}
	if b, ok := got.(*BoolValue); !ok || b.Value {
		t.Fatalf("got %#v, want BoolValue{false}", got)
	}

	outer, ok := ev.env.Get("i")
	if !ok {
		t.Fatalf("outer binding i was lost")
	}
	if iv, ok := outer.(*IntValue); !ok || iv.Value != 99 {
		t.Fatalf("outer i = %#v, want 99", outer)
	}
}

func TestEvalCoreForall_Errors(t *testing.T) {
	ev := newTestEvaluator()

	tests := []struct {
		name    string
		expr    *core.Forall
		wantSub string
	}{
		{
			name:    "non_int_lo",
			expr:    &core.Forall{Var: "i", Lo: blit(true), Hi: ilit(3), Body: blit(true)},
			wantSub: "lower bound must be int",
		},
		{
			name:    "non_int_hi",
			expr:    &core.Forall{Var: "i", Lo: ilit(0), Hi: blit(false), Body: blit(true)},
			wantSub: "upper bound must be int",
		},
		{
			name:    "non_bool_body",
			expr:    &core.Forall{Var: "i", Lo: ilit(0), Hi: ilit(1), Body: ilit(42)},
			wantSub: "body must evaluate to bool",
		},
		{
			name:    "range_exceeds_limit",
			expr:    &core.Forall{Var: "i", Lo: ilit(0), Hi: ilit(maxForallIterations + 1), Body: blit(true)},
			wantSub: "exceeds runtime limit",
		},
		{
			name: "huge_signed_span_no_overflow",
			expr: &core.Forall{
				Var:  "i",
				Lo:   &core.Lit{Kind: core.IntLit, Value: int64(math.MinInt)},
				Hi:   &core.Lit{Kind: core.IntLit, Value: int64(math.MaxInt)},
				Body: blit(true),
			},
			wantSub: "exceeds runtime limit",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ev.evalCore(tc.expr)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantSub)
			}
		})
	}
}
