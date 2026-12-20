package pipeline

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/types"
)

// Regression tests for #2361: deep ++ chains and nested record literals must
// type-check cleanly and quickly without O(N^3) substitution/env-scan blowups.
func TestDeepNestingCheckPerformance2361(t *testing.T) {
	prev := types.SetEnvVarCrossCheck(false)
	defer types.SetEnvVarCrossCheck(prev)

	cases := []struct {
		name   string
		source string
		budget time.Duration
	}{
		{
			name:   "concat_1000",
			source: buildConcatChain2361("concat1000", 1000),
			budget: 2 * time.Second,
		},
		{
			name:   "nested_record_200",
			source: buildNestedRecord2361("nestedrec200", 200),
			budget: 2 * time.Second,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			modName := tc.name
			if tc.name == "concat_1000" {
				modName = "concat1000"
			} else if tc.name == "nested_record_200" {
				modName = "nestedrec200"
			}
			path := filepath.Join(dir, modName+".ail")
			if err := os.WriteFile(path, []byte(tc.source), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)

			start := time.Now()
			res, err := Run(Config{Mode: ModeCheck, NoCache: true}, Source{Filename: path})
			elapsed := time.Since(start)
			if err != nil {
				t.Fatalf("%s failed after %v: %v", tc.name, elapsed, err)
			}
			if len(res.Errors) > 0 {
				t.Fatalf("%s returned %d errors after %v: %v", tc.name, len(res.Errors), elapsed, res.Errors[0])
			}
			t.Logf("%s checked in %v", tc.name, elapsed)
			if elapsed > tc.budget {
				t.Fatalf("%s took %v, exceeds budget %v", tc.name, elapsed, tc.budget)
			}
		})
	}
}

func buildConcatChain2361(mod string, n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "module %s\nexport pure func f() -> [int] = [0]", mod)
	for i := 1; i < n; i++ {
		fmt.Fprintf(&b, " ++ [%d]", i)
	}
	b.WriteByte('\n')
	return b.String()
}

func buildNestedRecord2361(mod string, d int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "module %s\nexport pure func f() = ", mod)
	for i := 0; i < d; i++ {
		b.WriteString("{n: ")
	}
	b.WriteByte('1')
	for i := 0; i < d; i++ {
		b.WriteByte('}')
	}
	b.WriteByte('\n')
	return b.String()
}
