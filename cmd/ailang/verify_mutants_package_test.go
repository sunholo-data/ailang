package main

import (
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/testutil/prefixpkg"
)

// #2876: the scratch source needs the original package's manifest and lock.
// A relative path dependency also catches copying the lock to a new directory.
func TestVerifyMutantsPackageImports(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 not available")
	}
	root := prefixpkg.Tree(t, map[string]string{
		"dep/ailang.toml": prefixpkg.Manifest("me/dep", "", []string{"me/dep/a"}, nil, nil),
		"dep/a.ail":       "module me/dep/a\nexport pure func one() -> int = 1\n",
		"app/ailang.toml": prefixpkg.Manifest("me/app", "", []string{"me/app/sub/days"}, map[string]string{"me/dep": "../dep"}, nil),
		"app/sub/days.ail": `module me/app/sub/days
import pkg/me/dep/a (one)

export pure func offset() -> int = one()

export pure func days(m: int) -> int
  ensures { result >= 28 }
  tests [(2, 28)]
{
  if m == 2 then 28 else 30
}
`,
	})
	app := filepath.Join(root, "app")
	prefixpkg.Lock(t, app, prefixpkg.Dep{Name: "me/dep", Dir: "../dep"})
	writeTempMutantFixture(t, app, "days_test.ail", `module days_test
import me/app/sub/days (days, offset)

test "other days" {
  assert days(1) == 29 + offset()
}
`)
	mp := writeTempManifest(t, app, "days.json", MutantManifest{
		Source: "sub/days.ail",
		Tests:  []string{"days_test.ail"},
		Mutants: []MutantEntry{
			{ID: "proof", Function: "days", Find: "then 28", Replace: "then 27"},
			{ID: "test", Function: "days", Find: "then 28", Replace: "then 29"},
			{ID: "external", Function: "days", Find: "else 30", Replace: "else 31"},
			{ID: "control", Function: "days", Find: "else 30", Replace: "else 30 + 0", Equivalent: true, Reason: "adding zero preserves the result"},
		},
	})
	report := runOneMutantManifest(mp, defaultMutantTestOpts())
	if !report.Passed || report.Summary.KilledByProof != 1 || report.Summary.KilledByTest != 2 || report.Summary.EquivalentSurvived != 1 {
		t.Fatalf("unexpected mutant results: %+v", report)
	}
}
