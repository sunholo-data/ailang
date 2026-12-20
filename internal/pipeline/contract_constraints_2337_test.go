package pipeline

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/types"
)

// #2337: class constraints (Eq, Ord, Num) required only by a function's
// requires/ensures clauses must be propagated onto its scheme so invalid call
// sites are rejected at `ailang check` instead of crashing under
// `--verify-contracts`.
func TestContracts_PropagateClassConstraints(t *testing.T) {
	t.Run("k4_eq_in_ensures_rejects_func", func(t *testing.T) {
		src := `module k4
export pure func idc[a](x: a) -> a
  ensures { result == x }
{ x }
pure func inc(n: int) -> int = n + 1
export func main() -> () ! {IO} = println(show(idc(inc)(1)))
`
		_, err := writeAndCheck(t, map[string]string{"k4.ail": src}, "k4.ail")
		if err == nil || !strings.Contains(err.Error(), "No instance for Eq[int -> int]") {
			t.Fatalf("want No instance for Eq[int -> int], got %v", err)
		}
	})

	t.Run("k4_eq_in_ensures_accepts_int", func(t *testing.T) {
		src := `module k4_ok
export pure func idc[a](x: a) -> a
  ensures { result == x }
{ x }
export func main() -> () ! {IO} = println(show(idc(42)))
`
		if _, err := writeAndCheck(t, map[string]string{"k4_ok.ail": src}, "k4_ok.ail"); err != nil {
			t.Fatalf("idc(42) must check: %v", err)
		}
	})

	t.Run("k5_ord_in_requires_rejects_adt", func(t *testing.T) {
		src := `module k5
export type Color = Red | Green
export pure func pick[a](x: a, y: a) -> a
  requires { x <= y }
{ x }
export func main() -> () ! {IO} = {
  let _ = pick(Red, Green);
  println("ok")
}
`
		_, err := writeAndCheck(t, map[string]string{"k5.ail": src}, "k5.ail")
		if err == nil || !strings.Contains(err.Error(), "No instance for Ord[Color]") {
			t.Fatalf("want No instance for Ord[Color], got %v", err)
		}
	})

	t.Run("k5_ord_in_requires_accepts_int", func(t *testing.T) {
		src := `module k5_ok
export type Color = Red | Green
export pure func pick[a](x: a, y: a) -> a
  requires { x <= y }
{ x }
export func main() -> () ! {IO} = println(show(pick(1, 2)))
`
		if _, err := writeAndCheck(t, map[string]string{"k5_ok.ail": src}, "k5_ok.ail"); err != nil {
			t.Fatalf("pick(1, 2) must check: %v", err)
		}
	})

	t.Run("num_in_requires_rejects_string_and_accepts_int", func(t *testing.T) {
		neg := `module k6
export pure func pickn[a](x: a, y: a) -> a
  requires { x + y == x }
{ x }
export func main() -> () ! {IO} = {
  let _ = pickn("a", "b");
  println("ok")
}
`
		_, err := writeAndCheck(t, map[string]string{"k6.ail": neg}, "k6.ail")
		if err == nil || !strings.Contains(err.Error(), "No instance for Num[string]") {
			t.Fatalf("want No instance for Num[string], got %v", err)
		}

		pos := `module k6_ok
export pure func pickn[a](x: a, y: a) -> a
  requires { x + y == x }
{ x }
export func main() -> () ! {IO} = println(show(pickn(0, 0)))
`
		if _, err := writeAndCheck(t, map[string]string{"k6_ok.ail": pos}, "k6_ok.ail"); err != nil {
			t.Fatalf("pickn(0, 0) must check: %v", err)
		}
	})

	t.Run("cross_module_eq_in_ensures_rejects_func", func(t *testing.T) {
		_, err := writeAndCheck(t, map[string]string{
			"lib/k4.ail": `module lib/k4
export pure func idc[a](x: a) -> a
  ensures { result == x }
{ x }
`,
			"caller.ail": `module caller
import lib/k4 (idc)
pure func inc(n: int) -> int = n + 1
export func main() -> () ! {IO} = println(show(idc(inc)(1)))
`,
		}, "caller.ail")
		wantCode(t, err, types.TC_CONSTRAINT_001, "No instance for Eq[int -> int]")
		if !strings.Contains(err.Error(), "`idc` from lib/k4 requires Eq") {
			t.Errorf("expected cross-module origin `idc` from lib/k4, got: %v", err)
		}
	})

	t.Run("container_eq_in_ensures_propagates_element_constraint", func(t *testing.T) {
		src := `module k4_list
export pure func idxs[a](xs: [a]) -> [a]
  ensures { result == xs }
{ xs }
pure func inc(n: int) -> int = n + 1
export func main() -> () ! {IO} = {
  let _ = idxs([inc]);
  println("ok")
}
`
		_, err := writeAndCheck(t, map[string]string{"k4_list.ail": src}, "k4_list.ail")
		if err == nil || !strings.Contains(err.Error(), "No instance for Eq[int -> int]") {
			t.Fatalf("want No instance for Eq[int -> int], got %v", err)
		}
	})

	t.Run("local_clause_var_does_not_constrain_param", func(t *testing.T) {
		src := `module k4_local
export pure func idl[a](x: a) -> a
  ensures { [] == [] }
{ x }
pure func inc(n: int) -> int = n + 1
export func main() -> () ! {IO} = println(show(idl(inc)(1)))
`
		if _, err := writeAndCheck(t, map[string]string{"k4_local.ail": src}, "k4_local.ail"); err != nil {
			t.Fatalf("local [] == [] in ensures must not constrain idl's a: %v", err)
		}
	})
}
