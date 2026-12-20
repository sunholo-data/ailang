package testing

import (
	"strings"
	"testing"
)

// Regression tests for #1955: bounded forall in ensures must evaluate at
// runtime instead of failing with "core evaluation not implemented for *core.Forall".
func TestRunEnsuresProperty_ForallPasses(t *testing.T) {
	src := `module forallrt
import std/list (length)

export pure func two(n: int) -> [int]
  ensures { forall i: 0..length(result) => _list_nth(result, i) >= 0 }
{ [1, 2] }

export func main() -> int ! {} { 0 }
`
	result := runEnsuresFromSource(t, src)
	if len(result.Properties) == 0 {
		t.Fatalf("expected at least one property result, got 0")
	}
	pr := result.Properties[0]
	if pr.Status != StatusPass {
		t.Fatalf("expected StatusPass, got %v (error: %s)", pr.Status, pr.Error)
	}
}

func TestRunEnsuresProperty_ForallFails(t *testing.T) {
	src := `module forallrt
import std/list (length)

export pure func hasNeg(n: int) -> [int]
  ensures { forall i: 0..length(result) => _list_nth(result, i) >= 0 }
{ [1, -1] }

export func main() -> int ! {} { 0 }
`
	result := runEnsuresFromSource(t, src)
	if len(result.Properties) == 0 {
		t.Fatalf("expected at least one property result, got 0")
	}
	pr := result.Properties[0]
	if pr.Status != StatusFail {
		t.Fatalf("expected StatusFail, got %v (error: %s)", pr.Status, pr.Error)
	}
	if !strings.Contains(pr.Error, "ensures violated") {
		t.Fatalf("expected error to contain 'ensures violated', got: %s", pr.Error)
	}
}

func TestRunEnsuresProperty_ForallVacuousEmptyListPasses(t *testing.T) {
	src := `module forallrt
import std/list (length)

export pure func empty(n: int) -> [int]
  ensures { forall i: 0..length(result) => _list_nth(result, i) >= 0 }
{ [] }

export func main() -> int ! {} { 0 }
`
	result := runEnsuresFromSource(t, src)
	if len(result.Properties) == 0 {
		t.Fatalf("expected at least one property result, got 0")
	}
	pr := result.Properties[0]
	if pr.Status != StatusPass {
		t.Fatalf("expected StatusPass for vacuous 0..0 range, got %v (error: %s)", pr.Status, pr.Error)
	}
}
