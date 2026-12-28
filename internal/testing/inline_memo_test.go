package testing

import "testing"

// The rows and the contracts of a file share one compile with its other tests (#1328 had made it
// two for all rows, from two per row). A module-less file does too, and so does a
// numeric variant: a row of floats calls inc$numF (#2392).
func TestInlineRows_CompileOncePerFile(t *testing.T) {
	for name, src := range map[string]string{
		"module": `module rows

export pure func gcd(a: int, b: int) -> int
  tests [ ((12, 8), 4), ((54, 24), 6), ((7, 0), 7) ]
{ if b == 0 then a else gcd(b, a % b) }

export pure func lcm(a: int, b: int) -> int
  tests [ ((4, 6), 12), ((3, 5), 99) ]
{ (a * b) / gcd(a, b) }

test "named" { lcm(2, 3) == 6 }

export pure func half(n: int) -> int requires { n >= 0 } ensures { result <= n } { n / 2 }
`,
		"module-less": `pure func inc(x: int) -> int
  tests [ (1, 2), (2, 3), (3, 9) ]
{ x + 1 }

pure func dec(x: int) -> int
  tests [ (2, 1), (3, 2) ]
{ x - 1 }

test "named" { inc(dec(4)) == 4 }

pure func half(n: int) -> int requires { n >= 0 } ensures { result <= n } { n / 2 }
`,
		"variant": `module rows
pure func inc(x) tests [(1, 2), (2.5, 3.5), (2, 3), (0.5, 0.5), (1.5, 2.5)] { x + 1 }
test "named" { inc(1) == 2 }
`,
	} {
		for _, on := range bothEngines {
			suite, exec := runWithExecutor(t, writeEngineSource(t, "rows.ail", src), on)
			if runs := exec.pipelineRuns; runs != 1 {
				t.Errorf("%s, %s: %d compiles, want 1", name, on, runs)
			}
			// One row of each file is wrong on purpose.
			if suite.PassedTests != 5+len(suite.Properties) || suite.FailedTests != 1 {
				t.Errorf("%s, %s: passed=%d failed=%d, want 5 tests and every property, and 1: %+v %+v",
					name, on, suite.PassedTests, suite.FailedTests, suite.Tests, suite.Properties)
			}
		}
	}
}
