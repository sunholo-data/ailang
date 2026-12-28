package testing

import (
	"strings"
	"testing"
)

// A module that does not compile is one failure, whatever kind of test it has.
func TestModuleError_ReportedOnce(t *testing.T) {
	for name, tc := range map[string]struct{ src, want string }{
		"only contracts": {`module once
export func a(n: int) -> int ! {} ensures { result > 0, result > 1 } { "x" }
export func b(n: int) -> int ! {} ensures { result > 0 } { n }
`, "type"},
		"missing import": {`module once
import once_missing (x)
test "a" { x() == 1 }
test "b" { x() == 2 }
`, "module not found: once_missing"},
	} {
		for _, on := range bothEngines {
			res := runEngine(t, writeEngineSource(t, "once.ail", tc.src), on, 0)
			if len(res.Tests) != 1 || len(res.Properties) != 0 || res.Tests[0].Name != "module once does not compile" ||
				!strings.HasPrefix(res.Tests[0].Error, "no test ran: ") || !strings.Contains(res.Tests[0].Error, tc.want) {
				t.Errorf("%s, %s: %+v %+v", name, on, res.Tests, res.Properties)
			}
		}
	}
	// A contract that `ailang test` cannot run does not need the module to compile.
	res := runEngine(t, writeEngineSource(t, "once.ail", `module once
import std/io (println)
export func a(n: int) -> int ! {IO} ensures { result > 0 } { "x" }
`), onVM, 0)
	if len(res.Tests) != 0 || len(res.Properties) != 1 || res.Properties[0].Status != StatusSkip {
		t.Errorf("effectful contract: %+v %+v", res.Tests, res.Properties)
	}
}
