package kernel

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// On ARM, wazero clears and reads the floating-point status register around
// every trapping float-to-integer conversion. That made sin, cos, tan, exp and
// pow 25 to 45% slower inside the module than as host calls, and no result test
// can see it. So the package must not name the trapping opcodes at all.
func TestNoTrappingFloatToInt(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no source files: %v", err)
	}
	trapping := regexp.MustCompile(`(?i)\b0x(a8|a9|aa|ab|ae|af|b0|b1)\b`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			code, _, _ := strings.Cut(line, "//")
			if m := trapping.FindString(code); m != "" {
				t.Errorf("%s:%d: %s traps; use opSatPrefix with satI64F64S or satI64F64U after a range check", f, i+1, m)
			}
		}
	}
}
