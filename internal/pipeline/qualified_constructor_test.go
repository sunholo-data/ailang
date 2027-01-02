package pipeline

import (
	"strings"
	"testing"
)

func TestQualifiedConstructor(t *testing.T) {
	for _, tc := range []struct{ expr, want string }{
		{"A.get(A.Red) + B.get(B.Red) + A.get(A.Shade(3)) + B.get(B.Shade(\"x\"))", ""},
		{"A.get(B.Red)", "TC_NOMINAL_001"},
		{"A.get(A.Secret)", "IMP010"},
		{"A.get(A.Unknown)", "IMP010"},
		{"A.get(Red)", "undefined variable: Red"},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			err := checkModules(t, map[string]string{
				"a.ail": `module a
type Hidden = Secret | Other
export type Color = Red | Shade(int)
export pure func get(c: Color) -> int = match c { Red => 1, Shade(n) => n }
`,
				"b.ail": `module b
export type Color = Red | Shade(string)
export pure func get(c: Color) -> int = match c { Red => 2, Shade(s) => 4 }
`,
				"main.ail": "module main\nimport a as A\nimport b as B\nexport pure func main() -> int = " + tc.expr + "\n",
			})
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}
