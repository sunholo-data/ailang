package stdlibhistory

import (
	"strings"
	"testing"
)

func TestKnownAnswerFloorChecks(t *testing.T) {
	t.Run("observe shape: nthOr with floor >=0.54.18 fails naming v0.60.3", func(t *testing.T) {
		viols, err := Check(">=0.54.18", []ImportRef{
			{Module: "std/list", Name: "nthOr", File: "src/core.ail", Line: 14},
		})
		if err != nil {
			t.Fatalf("Check error: %v", err)
		}
		if len(viols) != 1 {
			t.Fatalf("expected 1 violation, got %d: %+v", len(viols), viols)
		}
		v := viols[0]
		if v.Kind != ViolationBeforeFloor {
			t.Errorf("kind = %q, want %q", v.Kind, ViolationBeforeFloor)
		}
		if v.Introduced != "v0.60.3" {
			t.Errorf("introduced = %q, want v0.60.3", v.Introduced)
		}
		if v.SuggestedFloor != ">=0.60.3" {
			t.Errorf("suggested_floor = %q, want >=0.60.3", v.SuggestedFloor)
		}
		msg := FormatViolation(v)
		if !strings.Contains(msg, "v0.60.3") || !strings.Contains(msg, ">=0.60.3") || !strings.Contains(msg, "src/core.ail:14") {
			t.Errorf("FormatViolation missing expected details: %s", msg)
		}
	})

	t.Run("relativity shape: nth_or with floor >=0.45.0 fails naming v0.64.0 and nthOr", func(t *testing.T) {
		viols, err := Check(">=0.45.0", []ImportRef{
			{Module: "std/list", Name: "nth_or", File: "physics/relativity.ail", Line: 8},
		})
		if err != nil {
			t.Fatalf("Check error: %v", err)
		}
		if len(viols) != 1 {
			t.Fatalf("expected 1 violation, got %d: %+v", len(viols), viols)
		}
		v := viols[0]
		if v.Kind != ViolationRemovedInRange {
			t.Errorf("kind = %q, want %q", v.Kind, ViolationRemovedInRange)
		}
		if v.Removed != "v0.64.0" {
			t.Errorf("removed = %q, want v0.64.0", v.Removed)
		}
		if v.Replacement != "nthOr" {
			t.Errorf("replacement = %q, want nthOr", v.Replacement)
		}
		if v.SuggestedFloor != ">=0.60.3" {
			t.Errorf("suggested_floor = %q, want >=0.60.3", v.SuggestedFloor)
		}
		msg := FormatViolation(v)
		if !strings.Contains(msg, "v0.64.0") || !strings.Contains(msg, "nthOr") {
			t.Errorf("FormatViolation missing removal/replacement: %s", msg)
		}
	})

	t.Run("headOr at floor >=0.60.3 is clean", func(t *testing.T) {
		viols, err := Check(">=0.60.3", []ImportRef{
			{Module: "std/list", Name: "headOr", File: "main.ail", Line: 3},
			{Module: "std/list", Name: "nthOr", File: "main.ail", Line: 3},
			{Module: "std/option", Name: "Some", File: "main.ail", Line: 4},
			{Module: "std/option", Name: "None", File: "main.ail", Line: 4},
		})
		if err != nil {
			t.Fatalf("Check error: %v", err)
		}
		if len(viols) != 0 {
			t.Fatalf("expected 0 violations, got %+v", viols)
		}
	})

	t.Run("empty, dev, and unknown floors bypass", func(t *testing.T) {
		refs := []ImportRef{{Module: "std/list", Name: "nthOr", File: "main.ail", Line: 1}}
		for _, floor := range []string{"", "dev", "unknown"} {
			viols, err := Check(floor, refs)
			if err != nil {
				t.Errorf("floor %q returned error: %v", floor, err)
			}
			if len(viols) != 0 {
				t.Errorf("floor %q returned violations: %+v", floor, viols)
			}
		}
	})

	t.Run("unknown stdlib symbol is reported loudly, not silently skipped", func(t *testing.T) {
		viols, err := Check(">=1.0.0", []ImportRef{
			{Module: "std/list", Name: "definitelyDoesNotExist", File: "main.ail", Line: 2},
		})
		if err != nil {
			t.Fatalf("Check error: %v", err)
		}
		if len(viols) != 1 || viols[0].Kind != ViolationUnknownSymbol {
			t.Fatalf("expected ViolationUnknownSymbol, got %+v", viols)
		}
	})

	t.Run("invalid floor constraint returns error", func(t *testing.T) {
		_, err := Check(">=0.50.0, <1.0.0", []ImportRef{{Module: "std/list", Name: "map"}})
		if err == nil {
			t.Fatal("expected error for range constraint")
		}
	})
}

func TestMaxSuggestedFloor(t *testing.T) {
	viols := []Violation{
		{SuggestedFloor: ">=0.55.0"},
		{SuggestedFloor: ">=0.60.3"},
		{SuggestedFloor: ">=0.58.1"},
	}
	if got := MaxSuggestedFloor(viols); got != ">=0.60.3" {
		t.Errorf("MaxSuggestedFloor = %q, want >=0.60.3", got)
	}
}

// A fix never lowers the floor: a floor that already excludes releases without the
// replacement gets no suggestion, one that admits them is raised.
func TestRemovedSymbolNeverSuggestsALowerFloor(t *testing.T) {
	for _, floor := range []string{">=0.60.3", ">=1.7.0"} {
		viols, err := Check(floor, []ImportRef{{Module: "std/list", Name: "nth_or"}})
		if err != nil || len(viols) != 1 {
			t.Fatalf("%s: got %+v, %v", floor, viols, err)
		}
		if got := MaxSuggestedFloor(viols); got != "" {
			t.Errorf("%s: suggested %q, want no floor change", floor, got)
		}
		if msg := FormatViolation(viols[0]); strings.Contains(msg, "raise") || !strings.Contains(msg, "migrate to nthOr") {
			t.Errorf("%s: message = %s", floor, msg)
		}
	}
}
