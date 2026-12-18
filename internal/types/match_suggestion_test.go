package types

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/types/exhaust"
)

// M-EXPLICIT-STATE D5: with two or more missing patterns, TC_MATCH_002's
// suggestion lists the explicit arms first, then `unreachable(…)` for a case
// that cannot happen, and the catch-all `_` last. The message — which
// internal/quickfix parses (`no arm matches: …`) — is unchanged.
func TestNonExhaustiveSuggestionOrder(t *testing.T) {
	missing := []exhaust.Pattern{
		exhaust.Ctor{TypeName: "m::Light", Name: "Amber"},
		exhaust.Ctor{TypeName: "m::Light", Name: "Green"},
	}
	e := newNonExhaustiveError(ast.Pos{Line: 3}, "Light", missing, false)
	if e.Message != "non-exhaustive match on Light — no arm matches: Amber, Green" {
		t.Errorf("message changed: %q", e.Message)
	}
	s := e.Suggestion
	arms := strings.Index(s, "Amber => ..., Green => ...")
	unreach := strings.Index(s, `unreachable("`)
	wild := strings.Index(s, "_ => ...")
	if arms < 0 || unreach < 0 || wild < 0 || !(arms < unreach && unreach < wild) {
		t.Errorf("suggestion must list the arms, then unreachable, then _ last: %q", s)
	}

	one := newNonExhaustiveError(ast.Pos{Line: 3}, "Light", missing[:1], false)
	if one.Suggestion != "add the missing arm: Amber => ..." {
		t.Errorf("single missing arm suggestion changed: %q", one.Suggestion)
	}
}
