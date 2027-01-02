package vm

import (
	"fmt"
	"math"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// DefaultMaxStack is the default live-frame limit, matching the evaluator's
// default recursion ceiling. The backends count depth differently.
const DefaultMaxStack = 10000

// NewVM constructs a VM bound to an image. The image is not validated here;
// the caller should call img.Validate() upfront for hand-assembled images.
func NewVM(img *bytecode.BytecodeImage) *VM {
	return &VM{
		Image:         img,
		MaxStack:      DefaultMaxStack,
		compiledState: compiledState{compileAt: never, sampleAt: never},
	}
}

// Run executes proto with the given args and returns the result. Used as the
// VM's primary entry point. The entry frame's ReturnReg is unused.
func (vm *VM) Run(proto *bytecode.FuncPrototype, args []bytecode.Value) (bytecode.Value, error) {
	if proto == nil {
		return bytecode.Value{}, &VMError{Msg: "nil entry prototype", Func: "<entry>"}
	}
	if vm.stopped() {
		return bytecode.Value{}, eval.ErrStopped
	}
	if n := proto.Arity(); len(args) != n {
		return bytecode.Value{}, &VMError{
			Msg:  fmt.Sprintf("entry expected %d args, got %d", n, len(args)),
			Func: proto.Name,
		}
	}
	if proto.WideParams > 0 {
		args = []bytecode.Value{bytecode.NewTuple(args)}
	}
	proto, err := vm.startTrace(proto)
	if err != nil {
		return bytecode.Value{}, err
	}
	frame := vm.acquireFrame(proto, 0, nil)
	copy(frame.Regs, args)
	base := len(vm.Stack)
	vm.running.Store(true)
	vm.ended.Store(false)
	vm.Stack = append(vm.Stack, frame)
	defer vm.end()
	var result bytecode.Value
	if err = vm.enterFrameModes(frame); err != nil {
		err = vm.errWrap(frame, "", err, 0)
	} else {
		result, err = vm.run(frame)
	}
	if err != nil {
		vm.unwindFrameModes(base, err)
	}
	return result, err
}

// end leaves the VM as it was before a run.
func (vm *VM) end() {
	vm.endTrace()
	clear(vm.Stack)
	clear(vm.contractArgs)
	vm.contractArgs = vm.contractArgs[:0]
	vm.Stack, vm.callbacks = vm.Stack[:0], 0
	vm.ended.Store(true)
	vm.running.Store(false)
}

// setInt, setBool and setFloat store a scalar result in a register without writing its
// pointer word when that is already nil, which most scalar registers' is. The
// stored value is identical to NewInt, NewBool or NewFloat: every other field is zeroed.
func setInt(dst *bytecode.Value, n int64) {
	dst.Tag, dst.Bool, dst.Int = bytecode.TagInt, false, n
	if dst.Obj != nil {
		dst.Obj = nil
	}
}

func setBool(dst *bytecode.Value, b bool) {
	dst.Tag, dst.Bool, dst.Int = bytecode.TagBool, b, 0
	if dst.Obj != nil {
		dst.Obj = nil
	}
}

func setFloat(dst *bytecode.Value, x float64) {
	dst.Tag, dst.Bool, dst.Int = bytecode.TagFloat, false, int64(math.Float64bits(x))
	if dst.Obj != nil {
		dst.Obj = nil
	}
}
