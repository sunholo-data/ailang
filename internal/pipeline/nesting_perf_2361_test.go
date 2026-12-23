package pipeline

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/types"
)

// Deep ++ chains and nested record literals must type-check without the
// O(N^3) substitution and env-scan blowups of #2361. The limits are on bytes
// allocated, which repeat to within 1% on a loaded machine; elapsed time does
// not. Measured on 2026-12-23, fixed and with the fix reverted.
func TestDeepNestingCheckPerformance2361(t *testing.T) {
	for _, tc := range []struct {
		name     string
		source   string
		budgetMB uint64
	}{
		{"concat_1000", buildConcatChain2361("nesting", 1000), 400},       // 161 MB; 3,984 before
		{"nested_record_200", buildNestedRecord2361("nesting", 200), 135}, // 104 MB; 166 before
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkAllocMB(t, tc.source, "nesting.ail")
			t.Logf("allocated %d MB (budget %d)", got, tc.budgetMB)
			if got > tc.budgetMB {
				t.Errorf("check allocated %d MB, budget %d MB", got, tc.budgetMB)
			}
		})
	}
}

// checkAllocMB type-checks src and returns how many MB the check allocated.
func checkAllocMB(t *testing.T, src, filename string) uint64 {
	t.Helper()
	defer types.SetEnvVarCrossCheck(types.SetEnvVarCrossCheck(false))
	t.Setenv("AILANG_NO_CACHE", "1")
	t.Chdir(t.TempDir())
	if err := os.WriteFile(filename, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	res, err := Run(Config{Mode: ModeCheck, NoCache: true, DryLink: true}, Source{Code: src, Filename: filename})
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if len(res.Errors) > 0 {
		t.Fatalf("check reported %d errors, first: %v", len(res.Errors), res.Errors[0])
	}
	return (after.TotalAlloc - before.TotalAlloc) / 1e6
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
