package repl

import (
	"strings"
	"testing"
)

func TestModuleRegistry_IMP010TypedSuggestions(t *testing.T) {
	reg := NewModuleRegistry()
	if _, err := reg.LoadModule("mylib", `module mylib
export type Box = Wrap(int) | Empty
export pure func widget(x: int) -> int = x + 1
export pure func wobble(x: int) -> int = x + 2
`); err != nil {
		t.Fatalf("load mylib: %v", err)
	}

	_, err := reg.LoadModule("app/use", `module app/use
import mylib (widg)
export pure func f(x: int) -> int = x
`)
	if err == nil {
		t.Fatal("expected IMP010 for mylib (widg)")
	}
	if !strings.Contains(err.Error(), "IMP010") || !strings.Contains(err.Error(), "did you mean 'widget'?") || !strings.Contains(err.Error(), "widget: int -> int") {
		t.Errorf("import path: expected typed widget suggestion, got: %v", err)
	}

	_, err = reg.LoadModule("app/facade", `module app/facade
export import mylib (widg)
`)
	if err == nil {
		t.Fatal("expected IMP010 for re-exported mylib (widg)")
	}
	if !strings.Contains(err.Error(), "IMP010") || !strings.Contains(err.Error(), "did you mean 'widget'?") || !strings.Contains(err.Error(), "widget: int -> int") {
		t.Errorf("reexport path: expected typed widget suggestion, got: %v", err)
	}
}
