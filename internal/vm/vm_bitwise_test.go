package vm_test

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runner"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/vm"
)

const bitwiseSource = `module bitops
import std/math (bitwiseOr, shiftRightLogical)

export func combined(a: int, b: int) -> int ! {} = (a & b) ^ (a << 3)
export func xorBuiltin(a: int, b: int) -> int ! {} = bitwiseXor_Int(a, b)
export func andBits(a: int, b: int) -> int ! {} = a & b
export func xorBits(a: int, b: int) -> int ! {} = a ^ b
export func orBits(a: int, b: int) -> int ! {} = bitwiseOr(a, b)
export func notBits(a: int) -> int ! {} = ~a
export func left(a: int, n: int) -> int ! {} = a << n
export func right(a: int, n: int) -> int ! {} = a >> n
export func logical(a: int, n: int) -> int ! {} = shiftRightLogical(a, n)
export func remainder(a: int, b: int) -> int ! {} = a % b
func genericMod[a](x: a, y: a) -> a = x % y
export func floatRemainder(_unused: int) -> float ! {} = genericMod(7.5, 3.0)
export func floatRemainderZero(_unused: int) -> float ! {} = genericMod(7.5, 0.0)
`

func compileBitwiseModule(t *testing.T) (pipeline.Result, *bytecode.BytecodeImage) {
	t.Helper()
	t.Chdir(filepath.Join("..", ".."))
	filename := filepath.Join(t.TempDir(), "bitops.ail")
	if err := os.WriteFile(filename, []byte(bitwiseSource), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, TransientRoot: true}, pipeline.Source{Filename: filename, Code: bitwiseSource})
	if err != nil || len(res.Errors) != 0 {
		t.Fatalf("check bitwise module: %v %v", err, res.Errors)
	}
	img, err := runner.CompileBytecodeFromResult(res, "bitops")
	if err != nil {
		t.Fatal(err)
	}
	return res, img
}

func bitwisePrototype(t *testing.T, img *bytecode.BytecodeImage, name string) *bytecode.FuncPrototype {
	t.Helper()
	for _, proto := range img.Prototypes {
		if proto.Name == name || strings.HasSuffix(proto.Name, "."+name) {
			if proto.EvalOnly {
				t.Fatalf("%s is eval-only: %s", proto.Name, proto.EvalReason)
			}
			return proto
		}
	}
	t.Fatalf("missing prototype %s", name)
	return nil
}

func checkBitwiseOpcodes(t *testing.T, proto *bytecode.FuncPrototype, want []string) {
	t.Helper()
	var found []string
	for _, inst := range proto.Instructions {
		op := inst.Op()
		if op != bytecode.OpLoadConst && op != bytecode.OpReturn {
			found = append(found, op.String())
		}
	}
	if !slices.Equal(found, want) {
		t.Errorf("%s opcodes = %v, want %v", proto.Name, found, want)
	}
}

// TST-BITOP-01
func TestCompileBitwiseOperatorOpcodes(t *testing.T) {
	_, img := compileBitwiseModule(t)
	checkBitwiseOpcodes(t, bitwisePrototype(t, img, "combined"), []string{"BAND", "SHL_I", "BXOR"})
}

// TST-BITOP-03
func TestCompileExplicitBitwiseBuiltinOpcode(t *testing.T) {
	_, img := compileBitwiseModule(t)
	checkBitwiseOpcodes(t, bitwisePrototype(t, img, "xorBuiltin"), []string{"BXOR"})
}

// TST-BITOP-04
func TestCompileStdMathBitwiseOrOpcode(t *testing.T) {
	_, img := compileBitwiseModule(t)
	checkBitwiseOpcodes(t, bitwisePrototype(t, img, "std/math.bitwiseOr"), []string{"BOR"})
}

type bitwiseEngines struct {
	rt   *runtime.ModuleRuntime
	inst *runtime.ModuleInstance
	img  *bytecode.BytecodeImage
}

func newBitwiseEngines(t *testing.T) bitwiseEngines {
	t.Helper()
	res, img := compileBitwiseModule(t)
	rt := runtime.NewModuleRuntime(".")
	if res.DictReg != nil {
		rt.GetEvaluator().SetDictionaryRegistry(res.DictReg)
	}
	for path, mod := range res.Modules {
		rt.PreloadModule(path, mod)
	}
	inst, err := rt.LoadAndEvaluate(res.Interface.Module)
	if err != nil {
		t.Fatal(err)
	}
	return bitwiseEngines{rt, inst, img}
}

func (e bitwiseEngines) run(t *testing.T, name string, args ...int64) (eval.Value, bytecode.Value, error, error) {
	t.Helper()
	evArgs := make([]eval.Value, len(args))
	vmArgs := make([]bytecode.Value, len(args))
	for i, arg := range args {
		evArgs[i] = &eval.IntValue{Value: int(arg)}
		vmArgs[i] = bytecode.NewInt(arg)
	}
	evValue, evErr := runtime.CallEntrypoint(e.rt, e.inst, name, evArgs)
	vmValue, vmErr := vm.NewVM(e.img).Run(bitwisePrototype(t, e.img, name), vmArgs)
	return evValue, vmValue, evErr, vmErr
}

func (e bitwiseEngines) requireIntParity(t *testing.T, name string, args ...int64) {
	t.Helper()
	evValue, vmValue, evErr, vmErr := e.run(t, name, args...)
	want, ok := evValue.(*eval.IntValue)
	if evErr != nil || vmErr != nil || !ok || vmValue.Tag != bytecode.TagInt || int64(want.Value) != vmValue.Int {
		t.Errorf("%s%v: evaluator=%v (%v), VM=%v (%v)", name, args, evValue, evErr, vmValue, vmErr)
	}
}

// TST-BITOP-02
func TestBitwiseStrictEngineParity(t *testing.T) {
	engines := newBitwiseEngines(t)
	operands := []int64{math.MinInt64, math.MaxInt64, -1, 0, 1}
	for _, a := range operands {
		engines.requireIntParity(t, "notBits", a)
		for _, b := range operands {
			for _, name := range []string{"andBits", "xorBits", "orBits"} {
				engines.requireIntParity(t, name, a, b)
			}
		}
		for _, n := range []int64{0, 1, 63, 64, 65, math.MaxInt64} {
			for _, name := range []string{"left", "right", "logical"} {
				engines.requireIntParity(t, name, a, n)
			}
		}
		for _, n := range []int64{-1, math.MinInt64} {
			for _, name := range []string{"left", "right", "logical"} {
				_, _, evErr, vmErr := engines.run(t, name, a, n)
				for _, err := range []error{evErr, vmErr} {
					var shift *ailerrors.NegativeShiftError
					if !errors.As(err, &shift) || shift.Code() != "RT_SHIFT" ||
						shift.Error() != "[RT_SHIFT] negative shift amount" || shift.Amount != n {
						t.Errorf("%s(%d, %d): got %v, want RT_SHIFT with matching amount", name, a, n, err)
					}
				}
			}
		}
	}
}

func TestModuloOpcodeParity(t *testing.T) {
	engines := newBitwiseEngines(t)
	checkBitwiseOpcodes(t, bitwisePrototype(t, engines.img, "remainder"), []string{"MOD"})
	for _, args := range [][2]int64{{7, 3}, {-7, 3}, {7, -3}, {math.MinInt64, -1}} {
		engines.requireIntParity(t, "remainder", args[:]...)
	}
	_, _, evErr, vmErr := engines.run(t, "remainder", 7, 0)
	for _, err := range []error{evErr, vmErr} {
		var div *ailerrors.DivByZeroError
		if !errors.As(err, &div) || div.Code() != "RT001" || div.Op != ailerrors.OpModulo {
			t.Errorf("remainder(7, 0): got %v, want RT001 modulo", err)
		}
	}
}

func TestModuloOpcodePreservesGenericFloatArguments(t *testing.T) {
	engines := newBitwiseEngines(t)
	checkBitwiseOpcodes(t, bitwisePrototype(t, engines.img, "genericMod"), []string{"MOD"})
	for _, name := range []string{"floatRemainder", "floatRemainderZero"} {
		evValue, vmValue, evErr, vmErr := engines.run(t, name, 0)
		want, ok := evValue.(*eval.FloatValue)
		if evErr != nil || vmErr != nil || !ok || vmValue.Tag != bytecode.TagFloat {
			t.Fatalf("%s: evaluator=%v (%v), VM=%v (%v)", name, evValue, evErr, vmValue, vmErr)
		}
		if want.Value != vmValue.Float() && !(math.IsNaN(want.Value) && math.IsNaN(vmValue.Float())) {
			t.Errorf("%s: evaluator=%v, VM=%v", name, want.Value, vmValue.Float())
		}
	}
}
