package vm

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
)

// Traces on the VM (M-VM-SINGLE-ENGINE, phase 3b).
//
// The effect built-ins record their own events. What is left for the VM is what
// belongs to a call: the function events of a deep trace, and the label scope
// that a labelled call holds open on the collector until it has returned. Both
// follow eval.applyFunctionValue, event for event:
//
//   - A function starts with its arguments and returns its result. A tail call
//     starts the next function first; when the last one returns, all of them do,
//     the last one first. After an error they return nothing.
//   - A label scope covers the whole call, these events included. One that a tail
//     call opens stays until the frame returns, and is opened once.
//   - Built-ins, constructors, callbacks from Go and calls with more arguments than
//     the function has are not shown, but the calls inside them are.
//
// Only a traced run comes here: Run then uses an image in which those calls are
// TRACED_CALL instructions (bytecode/trace_sites.go). What a frame has to finish
// is on vm.trace.held. Such a frame has modes, traceOnly if nothing else, which is
// how RETURN and an error find it without a check of their own.

// traceState is the part of a VM that records traces.
type traceState struct {
	calls bool // the trace has function events
	// muted counts the top-level values being computed when they are first read.
	// The evaluator loaded that program, and recorded their calls then.
	muted int
	held  []heldTrace // innermost last
	// source is an image and image its traced form, for level. Between runs
	// vm.Image is the source, and closures belong to the other one.
	source, image *bytecode.BytecodeImage
	level         traceLevel
	closures      []bytecode.Value
	// valuesLevel is the level at which topValues were computed. Functions in
	// them bring their code along.
	valuesLevel traceLevel
	// session is set if the program is a session's. forms then finds the traced
	// form of a function that was made before the trace began.
	session *sessionCode
	forms   map[*bytecode.FuncPrototype]*bytecode.FuncPrototype
	// result is what the entry function returned, if a tail call ended it.
	result bytecode.Value
}

// traceLevel says what code does for a trace. Each level does more.
type traceLevel int

const (
	untraced    traceLevel = iota
	hidesLabels            // it holds a label scope open during each labelled call
	showsCalls             // and has every call recorded
)

// heldTrace is what the trace waits for until frame returns.
type heldTrace struct {
	frame      *Frame
	names      []string // functions that have started, in order
	call, tail func()   // close the scope of the call, and of a tail call after it
}

// traceOnly is the modes of a frame that is held only for the trace.
var traceOnly = &bytecode.FrameMode{}

// startTrace prepares a run of proto. With a trace collector the VM changes to
// the traced image until endTrace, and startTrace returns the prototype that
// proto is there. Every closure is then made from that image, so that none leads
// back to code that hides nothing.
func (vm *VM) startTrace(proto *bytecode.FuncPrototype) (*bytecode.FuncPrototype, error) {
	t := &vm.trace
	t.calls = false
	if vm.Effects == nil || !vm.Effects.HasTraceCollector() {
		return proto, nil
	}
	level := hidesLabels
	if t.calls = vm.Effects.RecordsFunctionCalls(); t.calls {
		level = showsCalls
		vm.compileNothing() // machine code records no calls
	}
	if t.session != nil {
		return vm.traceSession(proto), nil
	}
	// A loader changes the image while functions are not defined yet.
	if t.source != vm.Image || t.level != level || vm.load.isWaiting() {
		t.source, t.level, t.closures = vm.Image, level, nil
		t.image = vm.Image.Traced(t.calls)
	}
	if t.image == vm.Image {
		return proto, nil
	}
	if t.valuesLevel < level {
		if slices.ContainsFunc(vm.topValues, func(v topValue) bool { return v.ready }) {
			if vm.load != nil {
				return nil, errors.New("internal error: the program was loaded for a run without this trace, and a function in a top-level value could show a labelled value; load it again")
			}
			vm.topValues = nil
		}
		t.valuesLevel = level
	}
	i := vm.Image.ProtoIndex(proto)
	vm.swapImages()
	if i >= 0 {
		return vm.Image.Prototypes[i], nil
	}
	return proto, nil
}

// sessionCode is the code of a session, and its traced form once there is a trace.
// The host of a session may start one at any time, and the session keeps the values
// that it has. So the functions in them have the code of an untraced run, and are
// looked up when they are called.
type sessionCode struct {
	source *bytecode.BytecodeImage
	once   sync.Once
	traced *bytecode.BytecodeImage
	forms  map[*bytecode.FuncPrototype]*bytecode.FuncPrototype
}

// traceSession is startTrace for a session. Every call in the traced form is a
// TRACED_CALL, so that none misses a function made earlier.
func (vm *VM) traceSession(proto *bytecode.FuncPrototype) *bytecode.FuncPrototype {
	t, code := &vm.trace, vm.trace.session
	if code.source != vm.Image { // see Loader.Define
		code = &sessionCode{source: vm.Image}
	}
	code.once.Do(func() {
		code.traced = code.source.Traced(true)
		code.forms = make(map[*bytecode.FuncPrototype]*bytecode.FuncPrototype)
		for i, p := range code.source.Prototypes {
			if q := code.traced.Prototypes[i]; p != q {
				code.forms[p] = q
			}
		}
	})
	if t.source != code.source || t.image != code.traced {
		t.source, t.image, t.closures = code.source, code.traced, nil
	}
	t.forms = code.forms
	vm.compileAt = never // machine code records no calls
	vm.swapImages()
	return t.form(proto)
}

// form returns the traced form of a function, or p if it has none.
func (t *traceState) form(p *bytecode.FuncPrototype) *bytecode.FuncPrototype {
	if q := t.forms[p]; q != nil {
		return q
	}
	return p
}

func (vm *VM) swapImages() {
	vm.trace.image, vm.Image = vm.Image, vm.trace.image
	vm.trace.closures, vm.zeroCapClosures = vm.zeroCapClosures, vm.trace.closures
}

// endTrace closes what a panic, such as exit(), left open, and puts the image back.
func (vm *VM) endTrace() {
	for i := len(vm.trace.held) - 1; i >= 0; i-- {
		vm.trace.held[i].closeScopes()
	}
	vm.trace.held, vm.trace.muted, vm.trace.forms = nil, 0, nil
	if vm.trace.source != nil && vm.Image != vm.trace.source {
		vm.swapImages()
	}
}

func (h *heldTrace) closeScopes() {
	for _, closeScope := range []func(){h.tail, h.call} {
		if closeScope != nil {
			closeScope()
		}
	}
}

// hold returns what the trace waits for until f, the running frame, returns.
func (vm *VM) hold(f *Frame) *heldTrace {
	if h := vm.heldBy(f); h != nil {
		return h
	}
	if f.modes == nil {
		f.modes = traceOnly
	}
	vm.trace.held = append(vm.trace.held, heldTrace{frame: f})
	return &vm.trace.held[len(vm.trace.held)-1]
}

func (vm *VM) heldBy(f *Frame) *heldTrace {
	if n := len(vm.trace.held); n > 0 && vm.trace.held[n-1].frame == f {
		return &vm.trace.held[n-1]
	}
	return nil
}

// recordExits records that the functions of f return. A nil result is none.
func (vm *VM) recordExits(f *Frame, result *bytecode.Value) {
	h := vm.heldBy(f)
	if h == nil || len(h.names) == 0 {
		return
	}
	shown := ""
	if result != nil {
		shown = vm.renderTraced(*result)
	}
	for i := len(h.names) - 1; i >= 0; i-- {
		vm.Effects.RecordFunctionExit(h.names[i], shown)
	}
}

// release closes the scopes of f, which leaves.
func (vm *VM) release(f *Frame) {
	if h := vm.heldBy(f); h != nil {
		h.closeScopes()
		vm.trace.held = vm.trace.held[:len(vm.trace.held)-1]
	}
}

func (vm *VM) recordEnter(name string, args []bytecode.Value) {
	shown := make([]string, len(args))
	for i, a := range args {
		shown[i] = vm.renderTraced(a)
	}
	vm.Effects.RecordFunctionEnter(name, shown)
}

func (vm *VM) renderTraced(v bytecode.Value) string {
	return vm.Effects.RenderTraceValue(tracedValue(v))
}

// openScope opens the label scope of a call. It returns nil if there is none.
func (vm *VM) openScope(site *bytecode.CallSite) func() {
	if site.Redact == "" {
		return nil
	}
	return vm.Effects.PushTraceLabelScope(site.Redact)
}

// inScope runs f inside the label scope of a call.
func (vm *VM) inScope(site *bytecode.CallSite, f func() error) error {
	if closeScope := vm.openScope(site); closeScope != nil {
		defer closeScope()
	}
	return f()
}

// tracedCall is a call on its way through runTraced.
type tracedCall struct {
	site    *bytecode.CallSite
	inst    bytecode.Instruction
	wide    bool
	callee  bytecode.Value
	closure *bytecode.ClosureObj
	proto   *bytecode.FuncPrototype // nil for a function of the evaluator
	args    []bytecode.Value        // may be registers of the calling frame
	next    int                     // the instruction after the call
	// function says that the program calls one of its functions, with exactly
	// the arguments it takes. A trace shows no other call.
	function bool
	// native says that the VM can run it in a frame of its own.
	native bool
}

// runTraced runs a TRACED_CALL and returns the frame to go on with. It does what
// the dispatch loop does for the instruction that TRACED_CALL stands for, with
// the trace around it.
func (vm *VM) runTraced(frame *Frame, inst bytecode.Instruction) (*Frame, error) {
	site := frame.Proto.TracedSite(inst)
	inst = site.Inst
	if op := inst.Op(); op == bytecode.OpEffectCall || op == bytecode.OpBuiltinCallHOF {
		return vm.tracedBuiltin(frame, site)
	}
	c, err := vm.traceCallee(frame, site)
	if err != nil {
		return nil, err
	}
	record := c.function && site.Name != "" && vm.trace.calls && vm.trace.muted == 0
	if inst.Op() == bytecode.OpTailCall || inst.Op() == bytecode.OpTailCallDirect ||
		c.wide && bytecode.WideKind(inst.B()) == bytecode.WideTailCall {
		return vm.tracedTailCall(frame, c, record)
	}

	if !c.native || vm.goesToCompiled(c) {
		var result bytecode.Value
		done := true
		err := vm.inScope(site, func() (err error) {
			if c.native {
				result, done, err = vm.callElsewhere(frame, c.proto, inst, false)
				return err
			}
			result, err = vm.tracedElsewhere(frame, c, record)
			return err
		})
		if err != nil {
			return nil, err
		}
		if done {
			frame.Regs[inst.A()] = result
			frame.IP = c.next
			return frame, nil
		}
	}
	if vm.stackFull() && !isWrapper(c.proto) {
		return nil, vm.recursionLimit(c.proto)
	}
	callee := vm.acquireFrame(c.proto, inst.A(), frame)
	callee.start(c)
	if closeScope := vm.openScope(site); closeScope != nil {
		vm.hold(callee).call = closeScope
	}
	if record {
		vm.recordEnter(site.Name, c.args)
		h := vm.hold(callee)
		h.names = append(h.names, site.Name)
	}
	vm.Stack = append(vm.Stack, callee)
	if err := vm.enterFrameModes(callee); err != nil {
		return nil, vm.errWrap(callee, "", err, inst)
	}
	frame.IP = c.next
	return callee, nil
}

// traceCallee works out what a call calls, and with what.
func (vm *VM) traceCallee(frame *Frame, site *bytecode.CallSite) (*tracedCall, error) {
	inst := site.Inst
	c := &tracedCall{site: site, inst: inst, next: frame.IP + 1, callee: frame.Regs[inst.A()]}
	switch inst.Op() {
	case bytecode.OpWide:
		code := frame.Proto.Instructions
		from, count := bytecode.WideOperand(code, frame.IP, 0), bytecode.WideOperand(code, frame.IP, 1)
		c.wide = true
		c.args = append([]bytecode.Value(nil), slotsOf(frame)[from:from+count]...)
		c.next = frame.IP + 1 + 2*2 // two operands
	default:
		first := int(inst.A()) + 1
		c.args = frame.Regs[first : first+int(inst.B())]
	}
	if op := inst.Op(); op == bytecode.OpCallDirect || op == bytecode.OpTailCallDirect {
		proto, err := vm.directCallee(frame, inst)
		if err != nil {
			return nil, err
		}
		c.callee = vm.zeroCapClosure(frame.Proto.NestedProtos[inst.C()], proto)
	}
	if c.callee.Tag != bytecode.TagClosure {
		return nil, vm.errAt(frame, fmt.Sprintf("%s on non-closure (%s)", inst.Op(), c.callee.Tag), inst)
	}
	c.closure = c.callee.AsClosure()
	switch p := c.closure.Proto.(type) {
	case *bytecode.FuncPrototype:
		p = vm.trace.form(p)
		if p.Arity() > len(c.args) {
			return nil, vm.errAt(frame, fmt.Sprintf("%s: %s expects %d args, got %d", inst.Op(), core.DisplayFuncName(p.Name), p.Arity(), len(c.args)), inst)
		}
		if p.EvalOnly && vm.load.isWaiting() { // a stub, see Loader.Define
			return nil, vm.errWrap(frame, "", errUndefined(false), inst)
		}
		exact := p.Arity() == len(c.args)
		c.proto = p
		c.native = exact && !p.EvalOnly
		c.function = exact && !p.Ctor && !isWrapper(p)
	case *hostFunc:
		f, ok := p.fn.(*eval.FunctionValue)
		c.function = ok && len(unitArgs(c.args, len(f.Params))) == len(f.Params)
	}
	return c, nil
}

// start gives f, a frame of c's function, its arguments and captures.
func (f *Frame) start(c *tracedCall) {
	if c.proto.WideParams > 0 {
		copy(f.Regs, bindWide(c.closure, c.args))
		return
	}
	copy(f.Regs, c.args)
	copy(f.Regs[c.proto.NumParams:], c.closure.Captures)
}

// goesToCompiled reports whether machine code may run the call.
func (vm *VM) goesToCompiled(c *tracedCall) bool {
	op := c.inst.Op()
	return vm.calls > vm.compileAt && (op == bytecode.OpCallDirect || op == bytecode.OpTailCallDirect)
}

// tracedElsewhere makes a call that gets no frame here: one with more arguments
// than the function takes, or one of a function of the evaluator.
func (vm *VM) tracedElsewhere(frame *Frame, c *tracedCall, record bool) (bytecode.Value, error) {
	if record {
		if vm.depth() > vm.MaxStack {
			limitErr := vm.recursionLimit(c.proto)
			if c.proto == nil {
				if hf, ok := c.closure.Proto.(*hostFunc); ok {
					limitErr = vm.recursionLimitEval(hf.fn)
				}
			}
			return bytecode.Value{}, vm.errWrap(frame, "", limitErr, c.inst)
		}
		vm.recordEnter(c.site.Name, c.args)
	}
	vm.callbacks-- // a call of the program itself, as in overApplyCall
	result, err := vm.CallClosure(c.callee, append([]bytecode.Value(nil), c.args...))
	vm.callbacks++
	if err != nil {
		if record {
			vm.Effects.RecordFunctionExit(c.site.Name, "")
		}
		return bytecode.Value{}, vm.errWrap(frame, "", err, c.inst)
	}
	if record {
		vm.Effects.RecordFunctionExit(c.site.Name, vm.renderTraced(result))
	}
	return result, nil
}

// tracedTailCall makes a call in tail position. If it calls a function, frame
// stays and holds the scope and the events until that function returns.
func (vm *VM) tracedTailCall(frame *Frame, c *tracedCall, record bool) (*Frame, error) {
	if frame.modes != nil && frame.modes != traceOnly {
		return nil, vm.errAt(frame, "TAIL_CALL from a frame holding a pushed "+frame.modes.String()+" frame (compiler bug)", c.inst)
	}
	if !c.function && (c.site.Redact != "" || !c.native) {
		// Not a function of the program: its scope ends with the call.
		var result bytecode.Value
		if err := vm.inScope(c.site, func() (err error) {
			if c.native && c.proto.WideParams == 0 {
				if result, err = vm.callAgain(c.proto, c.args, true); err != nil {
					return vm.errWrap(frame, "", err, c.inst)
				}
				return nil
			}
			result, err = vm.tracedElsewhere(frame, c, false)
			return err
		}); err != nil {
			return nil, err
		}
		return vm.returnTraced(frame, result)
	}
	if c.site.Redact != "" {
		if h := vm.hold(frame); h.tail == nil {
			h.tail = vm.openScope(c.site)
		}
	}
	if record {
		vm.recordEnter(c.site.Name, c.args)
		h := vm.hold(frame)
		h.names = append(h.names, c.site.Name)
	}
	switch {
	case !c.native && c.wide:
		result, err := vm.tracedElsewhere(frame, c, false)
		if err != nil {
			return nil, err
		}
		return vm.returnTraced(frame, result)
	case !c.native:
		result, err := vm.callForeign(frame, c.closure, c.inst)
		if err != nil {
			return nil, err
		}
		return vm.finishTraced(frame, result, c.inst)
	case vm.goesToCompiled(c):
		result, done, err := vm.callElsewhere(frame, c.proto, c.inst, true)
		if err != nil {
			return nil, err
		}
		if done {
			return vm.finishTraced(frame, result, c.inst)
		}
	}
	if c.proto.WideParams > 0 {
		frame.resetWith(c.proto, nil, bindWide(c.closure, c.args))
	} else {
		frame.resetWith(c.proto, c.args, c.closure.Captures)
	}
	if err := vm.enterFrameModes(frame); err != nil {
		return nil, vm.errWrap(frame, "", err, c.inst)
	}
	return frame, nil
}

// returnTraced and finishTraced are returnValue and finishTail. When frame was the
// entry frame they leave the result where the dispatch loop looks for it.
func (vm *VM) returnTraced(frame *Frame, v bytecode.Value) (*Frame, error) {
	vm.trace.result = v
	return vm.returnValue(frame, v), nil
}

func (vm *VM) finishTraced(frame *Frame, v bytecode.Value, inst bytecode.Instruction) (*Frame, error) {
	next, v, err := vm.finishTail(frame, v, inst)
	vm.trace.result = v
	return next, err
}

// tracedBuiltin runs a labelled built-in call.
func (vm *VM) tracedBuiltin(frame *Frame, site *bytecode.CallSite) (*Frame, error) {
	inst := site.Inst
	first := int(inst.A()) + 1
	args := frame.Regs[first : first+int(inst.C())]
	var result bytecode.Value
	if err := vm.inScope(site, func() (err error) {
		if inst.Op() == bytecode.OpEffectCall {
			result, err = vm.callEffectBuiltin(int(inst.B()), args)
		} else {
			result, err = HOFBuiltinTable[inst.B()](vm, args)
		}
		return err
	}); err != nil {
		return nil, vm.errWrap(frame, "", err, inst)
	}
	frame.Regs[inst.A()] = result
	frame.IP++
	return frame, nil
}
