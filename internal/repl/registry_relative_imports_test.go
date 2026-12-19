package repl

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

// Regression tests for #2597: ModuleRegistry must resolve relative imports
// (./foo, ../sibling/baz, with or without pkg/ prefix) relative to the
// importing module's canonical path.
func TestModuleRegistry_RelativeSiblingImport(t *testing.T) {
	reg := NewModuleRegistry()

	fooSrc := `module demo/foo
export pure func f(x: int) -> int = x + 1
`
	barSrc := `module demo/bar
import ./foo (f)
export pure func g(x: int) -> int = f(x)
`
	if _, err := reg.LoadModule("demo/foo", fooSrc); err != nil {
		t.Fatalf("LoadModule demo/foo: %v", err)
	}
	if _, err := reg.LoadModule("demo/bar", barSrc); err != nil {
		t.Fatalf("LoadModule demo/bar: %v", err)
	}

	got, err := reg.InvokeExport("demo/bar", "g", []eval.Value{&eval.IntValue{Value: 41}})
	if err != nil {
		t.Fatalf("InvokeExport demo/bar.g: %v", err)
	}
	iv, ok := got.(*eval.IntValue)
	if !ok || iv.Value != 42 {
		t.Fatalf("demo/bar.g(41) = %v, want 42", got)
	}
}

func TestModuleRegistry_RelativeParentImport(t *testing.T) {
	reg := NewModuleRegistry()

	bazSrc := `module app/sibling/baz
export pure func double(x: int) -> int = x * 2
`
	consumerSrc := `module app/feature/consumer
import ../sibling/baz (double)
export pure func quadruple(x: int) -> int = double(double(x))
`
	if _, err := reg.LoadModule("app/sibling/baz", bazSrc); err != nil {
		t.Fatalf("LoadModule app/sibling/baz: %v", err)
	}
	if _, err := reg.LoadModule("app/feature/consumer", consumerSrc); err != nil {
		t.Fatalf("LoadModule app/feature/consumer: %v", err)
	}

	got, err := reg.InvokeExport("app/feature/consumer", "quadruple", []eval.Value{&eval.IntValue{Value: 7}})
	if err != nil {
		t.Fatalf("InvokeExport quadruple: %v", err)
	}
	iv, ok := got.(*eval.IntValue)
	if !ok || iv.Value != 28 {
		t.Fatalf("quadruple(7) = %v, want 28", got)
	}
}

func TestModuleRegistry_RelativeImportWithPkgPrefix(t *testing.T) {
	reg := NewModuleRegistry()

	fooSrc := `module demo/foo
export pure func f(x: int) -> int = x + 10
`
	barSrc := `module demo/bar
import ./foo (f)
export pure func g(x: int) -> int = f(x)
`
	if _, err := reg.LoadModule("pkg/demo/foo", fooSrc); err != nil {
		t.Fatalf("LoadModule pkg/demo/foo: %v", err)
	}
	if _, err := reg.LoadModule("pkg/demo/bar", barSrc); err != nil {
		t.Fatalf("LoadModule pkg/demo/bar: %v", err)
	}

	got, err := reg.InvokeExport("pkg/demo/bar", "g", []eval.Value{&eval.IntValue{Value: 5}})
	if err != nil {
		t.Fatalf("InvokeExport pkg/demo/bar.g: %v", err)
	}
	iv, ok := got.(*eval.IntValue)
	if !ok || iv.Value != 15 {
		t.Fatalf("pkg/demo/bar.g(5) = %v, want 15", got)
	}
}
