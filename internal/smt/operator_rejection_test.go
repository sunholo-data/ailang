package smt

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/verification"
)

func TestUnsupportedOperatorVerification(t *testing.T) {
	for _, tc := range []struct {
		name   string
		expr   core.CoreExpr
		detail string
	}{
		{"unary", &core.UnOp{Op: "~", Operand: intLit(1)}, "unary op: ~"},
		{"method", &core.DictApp{
			Dict: &core.DictRef{TypeName: "Int"}, Method: "show", Args: []core.CoreExpr{intLit(1)},
		}, `method "show"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := EncodeExpr(tc.expr)
			if err == nil {
				t.Fatal("expected an unsupported operator")
			}
			got := encodeErrorResult("example", err)
			if got.Status != "skipped" || got.ReasonCode != verification.UnsupportedEncoding || !strings.Contains(got.Reason, tc.detail) {
				t.Fatalf("want skip naming %s, got %+v", tc.detail, got)
			}
			if len(got.Rejections) != 1 || got.Rejections[0].Code != RejectUnencodable || got.Rejections[0].Hint == "" {
				t.Fatalf("want one unencodable rejection with a hint, got %+v", got.Rejections)
			}
		})
	}
}

func TestMalformedOperatorRemainsEncodingError(t *testing.T) {
	_, err := EncodeExpr(&core.DictApp{
		Dict: &core.DictRef{TypeName: "Int"}, Method: "lt", Args: []core.CoreExpr{intLit(1)},
	})
	if err == nil || !strings.Contains(err.Error(), "unexpected arity") {
		t.Fatalf("want an arity error, got %v", err)
	}
	if got := encodeErrorResult("example", err); got.Status != "error" {
		t.Fatalf("malformed call should fail verification, got %+v", got)
	}
}
