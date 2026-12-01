package stateaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/internal/types/exhaust"
)

// TST-STATEM-05
// step(s, e) ending in `(st, _) => st`: the hidden pairs are what
// exhaust.Check reports for the match without that arm — every pair, not
// just the first witness — and agree with TC_MATCH_002 on the same match.
func TestHiddenPairsEqualExhaustCheck(t *testing.T) {
	in := loadFixture(t, "step_catchall")
	r := Audit(in)
	var step, nested *Finding
	for _, f := range pick(r, KindHiddenPairs, "", "") {
		f := f
		switch f.Function {
		case "step":
			step = &f
		case "stepNested":
			nested = &f
		}
	}
	if step == nil || nested == nil {
		t.Fatalf("want hidden pairs for step and stepNested, got %+v", r.Findings)
	}

	// The expected list, computed with the engine directly.
	key := func(n string) string { return types.NominalKey(in.Module, n) }
	ctor := func(ty, n string) exhaust.Pattern { return exhaust.Ctor{TypeName: key(ty), Name: n} }
	arms := []exhaust.Arm{
		{Pattern: exhaust.Tuple{Elems: []exhaust.Pattern{ctor("State", "Idle"), ctor("Event", "Start")}}},
		{Pattern: exhaust.Tuple{Elems: []exhaust.Pattern{ctor("State", "Running"), ctor("Event", "Stop")}}},
	}
	first, err := exhaust.Check(arms, exhaust.StaticUniverse(in.Universe), exhaust.Options{MaxWitnesses: maxHidden})
	if err != nil {
		t.Fatal(err)
	}
	all, _, err := HiddenPatterns(arms, exhaust.StaticUniverse(in.Universe), maxHidden)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, p := range all {
		want = append(want, exhaust.Render(p))
	}
	if !sameStrings(step.Hidden, want) {
		t.Errorf("step hidden = %v, want %v", step.Hidden, want)
	}
	for _, p := range first.Missing {
		if !contains(step.Hidden, exhaust.Render(p)) {
			t.Errorf("exhaust.Check witness %s missing from %v", exhaust.Render(p), step.Hidden)
		}
	}
	explicit := []string{"(Done, _)", "(Idle, Stop)", "(Idle, Reset)", "(Running, Start)", "(Running, Reset)"}
	if !sameStrings(step.Hidden, explicit) {
		t.Errorf("step hidden = %v, want %v", step.Hidden, explicit)
	}
	if !sameStrings(nested.Hidden, []string{"Done", "Running"}) || !sameStrings(nested.Context, []string{"Start"}) {
		t.Errorf("stepNested: hidden %v under %v, want [Done Running] under [Start]", nested.Hidden, nested.Context)
	}

	// Without the catch-all, TC_MATCH_002 names the first witness.
	code, err := os.ReadFile(filepath.Join("testdata", "step_catchall.ail"))
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(string(code), "(st, _) => st", "", 1)
	if src == string(code) {
		t.Fatal("fixture no longer has the (st, _) => st arm")
	}
	path := filepath.Join(t.TempDir(), "step_catchall.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = Load(pipeline.Config{DryLink: true, RelaxModules: true, NoCache: true}, pipeline.Source{Code: src, Filename: path})
	if err == nil || !strings.Contains(err.Error(), "TC_MATCH_002") || !strings.Contains(err.Error(), exhaust.Render(first.Missing[0])) {
		t.Errorf("TC_MATCH_002 disagrees: %v (first witness %s)", err, exhaust.Render(first.Missing[0]))
	}
}

// TST-STATEM-12
// Without a universe, coverage is unknown — never "all explicit".
func TestMissingUniverseUnknown(t *testing.T) {
	in := loadFixture(t, "step_catchall")
	in.Universe = nil
	fs := pick(Audit(in), KindHiddenPairs, "", "")
	if len(fs) != 2 {
		t.Fatalf("want both catch-all matches reported, got %+v", fs)
	}
	for _, f := range fs {
		if f.Coverage != CoverageUnknown || len(f.Hidden) != 0 {
			t.Errorf("%s: coverage %q hidden %v, want unknown and none", f.Function, f.Coverage, f.Hidden)
		}
	}
}

// A function that is not a transition over sum types is not checked, and
// a complete match ending in a redundant `_` hides nothing.
func TestCoverageScope(t *testing.T) {
	r := Audit(loadFixture(t, "rtf_state"))
	if got := pick(r, KindHiddenPairs, "", ""); len(got) != 0 {
		t.Errorf("rtf_state has no transition over sum types: %+v", got)
	}
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
