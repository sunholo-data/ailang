package pipeline

import (
	"strings"
	"testing"
)

// TestTypeErrorNamesDeclAndOneBasedParam covers Issue #2618: type errors in
// module declarations should name the enclosing declaration (e.g. "main")
// instead of internal "(decl 1)" and use 1-based parameter numbers.
func TestTypeErrorNamesDeclAndOneBasedParam(t *testing.T) {
	src := `module bad2
func add(a: int, b: int) -> int = a + b
export func main() -> () ! {IO} {
  println(show(add(1, "two")))
}
`
	err := checkModuleSource(t, "bad2", src)
	if err == nil {
		t.Fatal("expected type error for add(1, \"two\")")
	}
	msg := err.Error()
	for _, want := range []string{
		"type error in ",
		"bad2 (main)",
		"type unification failed",
		"failed to unify parameter 2",
		"cannot unify type constructors",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("diagnostic missing %q:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, "(decl 1)") {
		t.Errorf("diagnostic still exposes internal decl index:\n%s", msg)
	}
	if strings.Contains(msg, "failed to unify parameter 1") {
		t.Errorf("diagnostic still uses zero-based parameter index:\n%s", msg)
	}
}
