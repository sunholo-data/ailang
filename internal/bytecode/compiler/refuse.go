package compiler

import (
	"fmt"
	"slices"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// refuseLiteral is empty except in tests. See RefuseFunctionsHolding. The binary
// that the tests of cmd/ailang build gets it from the linker (-X).
var refuseLiteral string

// RefuseFunctionsHolding makes every function whose body holds the string
// literal s evaluator-only, for the tests of the evaluator bridge and of the
// BC001 reports. No program can cause that any more by its size or shape. It
// goes when the bridge goes (M-VM-SINGLE-ENGINE). Call it before compiling
// anything, from a test's init.
func RefuseFunctionsHolding(s string) { refuseLiteral = s }

// refusedForTest reports the refusal that a test asked for in proto or in the
// functions inside it.
func refusedForTest(img *bytecode.BytecodeImage, proto *bytecode.FuncPrototype, inside []*bytecode.FuncPrototype) error {
	if refuseLiteral == "" {
		return nil
	}
	mark := img.AddConstant(bytecode.NewString(refuseLiteral))
	holds := func(p *bytecode.FuncPrototype) bool { return slices.Contains(p.Constants, mark) }
	if holds(proto) || slices.ContainsFunc(inside, holds) {
		return fmt.Errorf("compiler: %s is evaluator-only for a test", proto.Name)
	}
	return nil
}
