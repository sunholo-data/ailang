package types_test

import (
	"strings"
	"testing"
)

// TestTupleFunctionTypeArityPipeline2891 tests the full lexer -> parser ->
// elaborator -> typechecker pipeline on the exact AILANG source reported in
// issue #2891 (and its double-parenthesized fix).
func TestTupleFunctionTypeArityPipeline2891(t *testing.T) {
	t.Run("issue_2891_repro_suggests_double_parens", func(t *testing.T) {
		src := `module m/main
export func goIdx(f: int -> (string, string) -> string, xs: [(string, string)], i: int) -> [string] =
  match xs { [] => [], [x, ...rest] => [f(i)(x)] ++ goIdx(f, rest, i + 1) }
`
		err := checkModules(t, map[string]string{"m/main.ail": src})
		if err == nil {
			t.Fatal("expected TC_ARITY_001 on (string, string) -> string applied to 1 tuple")
		}
		msg := err.Error()
		for _, want := range []string{
			"TC_ARITY_001",
			"expects 2 argument(s), but 1 provided",
			"Suggestion:",
			"`(string, string) -> string`",
			"`((string, string)) -> string`",
		} {
			if !strings.Contains(msg, want) {
				t.Errorf("pipeline diagnostic missing %q\ngot:\n%s", want, msg)
			}
		}
		if strings.Contains(msg, "partial application") {
			t.Errorf("pipeline diagnostic must not mention partial application\ngot:\n%s", msg)
		}
	})

	t.Run("issue_2891_double_parens_checks_cleanly", func(t *testing.T) {
		src := `module m/main
export func goIdx(f: int -> ((string, string)) -> string, xs: [(string, string)], i: int) -> [string] =
  match xs { [] => [], [x, ...rest] => [f(i)(x)] ++ goIdx(f, rest, i + 1) }
`
		if err := checkModules(t, map[string]string{"m/main.ail": src}); err != nil {
			t.Fatalf("double-parenthesized tuple-parameter function type must check cleanly, got: %v", err)
		}
	})

	t.Run("separate_args_to_single_tuple_param_function", func(t *testing.T) {
		src := `module m/main
func sumPair(p: (int, int)) -> int =
  match p { (a, b) => a + b }

export func run() -> int = sumPair(1, 2)
`
		err := checkModules(t, map[string]string{"m/main.ail": src})
		if err == nil {
			t.Fatal("expected TC_ARITY_001 when calling single-tuple function with 2 separate arguments")
		}
		msg := err.Error()
		for _, want := range []string{
			"TC_ARITY_001",
			"expects 1 argument(s), but 2 provided",
			"`((int, int)) -> int`",
			"`(int, int) -> int`",
			"`f((a, b))`",
		} {
			if !strings.Contains(msg, want) {
				t.Errorf("pipeline diagnostic missing %q\ngot:\n%s", want, msg)
			}
		}
		if strings.Contains(msg, "Remove the extra") {
			t.Errorf("pipeline diagnostic must not suggest removing an argument\ngot:\n%s", msg)
		}
	})
}
