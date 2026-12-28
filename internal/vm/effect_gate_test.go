package vm

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	ailtrace "github.com/sunholo-data/ailang/internal/trace"
	"github.com/sunholo-data/ailang/internal/types"
)

// EvaluatorBuiltin is runtime.BuiltinRegistry.Get (evaluator_builtins_test.go).
var EvaluatorBuiltin func(e *eval.CoreEvaluator, name string) (eval.Value, bool)

// These tests take their cases from bytecode.EffectBuiltinNames, so a new entry
// is covered without a new test. They compare the VM's dispatch with the
// evaluator's (runtime.BuiltinRegistry) for the capability check, the budget
// charge and the trace.

// zeroArg builds the smallest value of a parameter type: empty strings, zero
// numbers, empty lists. Host operations refuse or ignore these, so the real
// implementations can run without the network, a subprocess or a file.
func zeroArg(t *testing.T, typ types.Type) bytecode.Value {
	t.Helper()
	switch typ := typ.(type) {
	case *types.TCon:
		switch typ.Name {
		case "int":
			return bytecode.NewInt(0)
		case "float":
			return bytecode.NewFloat(0)
		case "bool":
			return bytecode.NewBool(false)
		case "string":
			return bytecode.NewString("")
		case "bytes":
			return bytecode.NewBytes(&bytecode.BytesObj{})
		case "()":
			return bytecode.Unit()
		case "DOMPatch":
			return bytecode.NewADT(stdADTType("std/dom", typ.Name), 0, bytecode.NewString(""), bytecode.NewString(""))
		}
		for _, adt := range stdADTTypes() {
			if adt.Name == typ.Name && adt.Handle {
				return bytecode.NewADT(adt, 0, bytecode.NewInt(0))
			}
		}
	case *types.TVar2:
		return bytecode.Unit()
	case *types.TFunc2:
		return bytecode.NewClosure(&bytecode.FuncPrototype{Name: "callback", NumParams: 1, NumRegs: 1}, nil)
	case *types.TRecord:
		var fields []bytecode.RecordField
		for name, f := range typ.Fields {
			fields = append(fields, bytecode.RecordField{Name: name, Value: zeroArg(t, f)})
		}
		return bytecode.NewRecord(fields)
	case *types.TRecord2:
		var fields []bytecode.RecordField
		for name, f := range typ.Row.Labels {
			fields = append(fields, bytecode.RecordField{Name: name, Value: zeroArg(t, f)})
		}
		return bytecode.NewRecord(fields)
	case *types.TList:
		return bytecode.NewList(nil)
	case *types.TApp:
		if con, ok := typ.Constructor.(*types.TCon); ok && strings.EqualFold(con.Name, "list") {
			return bytecode.NewList(nil)
		} else if ok && con.Name == "Option" {
			return bytecode.NewADT(bytecode.OptionType, 1) // None
		}
	}
	t.Fatalf("no zero value for %T %s: add one", typ, typ)
	return bytecode.Value{}
}

// firstArg replaces the first zero argument where a real call needs more. The
// empty URL still stops these two before the network.
var firstArg = map[string]bytecode.Value{
	"_net_httpRequest":      bytecode.NewString("GET"),
	"_net_httpRequestBytes": bytecode.NewString("GET"),
	"_fs_createTemp":        bytecode.NewString("/nonexistent-ailang-gate-dir"),
}

type effectCase struct {
	index int
	spec  *builtins.BuiltinSpec
	caps  []string // every effect the type declares, the main one first
	args  []bytecode.Value
}

func effectCases(t *testing.T) []effectCase {
	t.Helper()
	var out []effectCase
	for i, ir := range bytecode.EffectBuiltinNames {
		spec, ok := builtins.GetSpec(strings.TrimPrefix(ir, "_"))
		if !ok {
			t.Fatalf("%s is not registered", ir)
		}
		fn := spec.Type().(*types.TFunc2)
		c := effectCase{index: i, spec: spec, caps: []string{spec.Effect}}
		for label := range fn.EffectRow.Labels { // read from the type, not from the code under test
			if label != spec.Effect {
				c.caps = append(c.caps, label)
			}
		}
		slices.Sort(c.caps[1:])
		for _, p := range fn.Params {
			c.args = append(c.args, zeroArg(t, p))
		}
		if first, ok := firstArg[spec.Name]; ok {
			c.args[0] = first
		}
		out = append(out, c)
	}
	return out
}

// gateContext grants caps and nothing else, not even the Debug capability that
// every context starts with.
func gateContext(caps ...string) *effects.EffContext {
	ctx := effects.NewEffContext(nil)
	delete(ctx.Caps, "Debug")
	for _, c := range caps {
		ctx.Grant(effects.NewCapability(c))
	}
	ctx.Budget = effects.NewBudgetContext(nil)
	ctx.Trace = ailtrace.NewCollector()
	ctx.IOWriter, ctx.IOReader = io.Discard, strings.NewReader("")
	ctx.Stream = effects.NewStreamContext()
	return ctx
}

type gateRun struct {
	err    error
	exit   bool // the builtin ended the program
	events []string
	ctx    *effects.EffContext
}

func (c effectCase) onVM(ctx *effects.EffContext) (gateRun, uint64) {
	m := NewVM(bytecode.NewImage())
	m.Effects = ctx
	r := gateCall(ctx, func() error {
		_, err := m.callEffectBuiltin(c.index, c.args)
		return err
	})
	return r, m.EffectCalls
}

func (c effectCase) onEvaluator(t *testing.T, ctx *effects.EffContext) gateRun {
	t.Helper()
	ev := eval.NewCoreEvaluator()
	ev.SetEffContext(ctx)
	fn, ok := EvaluatorBuiltin(ev, c.spec.Name)
	if !ok {
		t.Fatalf("%s is not in the evaluator's registry", c.spec.Name)
	}
	args := make([]eval.Value, len(c.args))
	for i, a := range c.args {
		if a.Tag == bytecode.TagClosure {
			args[i] = &eval.BuiltinFunction{Name: "callback"}
			continue
		}
		var err error
		if args[i], err = BytecodeToEval(a); err != nil {
			t.Fatal(err)
		}
	}
	return gateCall(ctx, func() error {
		_, err := fn.(*eval.BuiltinFunction).Fn(args)
		return err
	})
}

func gateCall(ctx *effects.EffContext, call func() error) (r gateRun) {
	defer func() {
		if p := recover(); p != nil {
			if _, r.exit = p.(*eval.EvalExitCode); !r.exit {
				panic(p)
			}
		}
		r.ctx = ctx
		for _, e := range ctx.Trace.Events() {
			r.events = append(r.events, traceLine(e))
		}
	}()
	r.err = call()
	return r
}

var traceNoise = regexp.MustCompile(`"(timestamp_ns|duration_ns|trace_id|span_id|parent_span_id)":("[^"]*"|\d+),?`)

// sourceHandle numbers go on within the process.
var sourceHandle = regexp.MustCompile(`StreamSource\(\d+\)`)

// createTempName masks the random 16-hex suffix generated by fsCreateTemp.
var createTempName = regexp.MustCompile(`/nonexistent-ailang-gate-dir/[0-9a-f]{16}`)

func traceLine(e ailtrace.TraceEvent) string {
	line, err := json.Marshal(e)
	if err != nil {
		return err.Error()
	}
	s := traceNoise.ReplaceAllString(string(line), "")
	s = sourceHandle.ReplaceAllString(s, "StreamSource(N)")
	return createTempName.ReplaceAllString(s, "/nonexistent-ailang-gate-dir/<rand>")
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestEffectBuiltinsNeedEveryCapability(t *testing.T) {
	two := 0
	for _, c := range effectCases(t) {
		t.Run(c.spec.Name, func(t *testing.T) {
			reached := false
			impl := c.spec.Impl
			c.spec.Impl = func(*effects.EffContext, []eval.Value) (eval.Value, error) {
				reached = true
				return &eval.UnitValue{}, nil
			}
			defer func() { c.spec.Impl = impl }()
			for _, missing := range c.caps {
				granted := slices.DeleteFunc(slices.Clone(c.caps), func(s string) bool { return s == missing })
				got, calls := c.onVM(gateContext(granted...))
				want := c.onEvaluator(t, gateContext(granted...))
				var capErr *effects.CapabilityError
				if !errors.As(got.err, &capErr) || errText(got.err) != errText(want.err) || !strings.Contains(errText(got.err), "'"+missing+"'") {
					t.Errorf("without %s: VM error %q, evaluator error %q", missing, errText(got.err), errText(want.err))
				}
				if reached {
					t.Fatalf("without %s: the implementation ran", missing)
				}
				if !slices.Equal(got.events, want.events) {
					t.Errorf("without %s: VM trace %q, evaluator trace %q", missing, got.events, want.events)
				}
				for _, eff := range granted {
					if n := got.ctx.Budget.PhysicalUsed(eff); n != 0 {
						t.Errorf("without %s: %s was charged %d times", missing, eff, n)
					}
				}
				if calls != 1 {
					t.Errorf("a refused call must count as an attempt: EffectCalls=%d", calls)
				}
			}
		})
		if len(c.caps) > 1 {
			two++
		}
	}
	if two == 0 {
		t.Error("no builtin with two capabilities was tested")
	}
}

// The real implementations run here, so one that charges by itself shows.
func TestEffectBuiltinsChargeEachBudgetOnce(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("OLLAMA_HOST", "http://127.0.0.1:1") // a closed port, never the machine's own server
	for _, c := range effectCases(t) {
		t.Run(c.spec.Name, func(t *testing.T) {
			limits := map[string]int{}
			for _, eff := range c.caps {
				limits[eff] = 1
			}
			runs := map[string]gateRun{}
			for _, engine := range []string{"vm", "evaluator"} {
				ctx := gateContext(c.caps...)
				ctx.PushBudgetFrame("f", limits, nil)
				ctx.SetOperatorBudget(effects.NewOperatorBudget(map[string]int{c.spec.Effect: 9}))
				builtins.SetRandSeed(1)
				call := func() gateRun {
					if engine == "vm" {
						r, _ := c.onVM(ctx)
						return r
					}
					return c.onEvaluator(t, ctx)
				}
				first := call()
				var spent *effects.BudgetExhaustedError
				if errors.As(first.err, &spent) {
					t.Fatalf("%s: the first call is over @limit=1: %v", engine, first.err)
				}
				if c.spec.SkipBudget {
					for _, eff := range c.caps {
						if n := ctx.Budget.PhysicalUsed(eff); n != 0 {
							t.Errorf("%s: SkipBudget builtin charged %s %d times, want 0", engine, eff, n)
						}
					}
					if n := ctx.OperatorBudgetUsage()[c.spec.Effect]; n != 0 {
						t.Errorf("%s: SkipBudget builtin used %d of the operator budget, want 0", engine, n)
					}
					if second := call(); errors.As(second.err, &spent) {
						t.Errorf("%s: SkipBudget builtin hit @limit=1 on second call: %v", engine, second.err)
					}
				} else {
					for _, eff := range c.caps {
						if n := ctx.Budget.PhysicalUsed(eff); n != 1 {
							t.Errorf("%s: one call charged %s %d times", engine, eff, n)
						}
					}
					if n := ctx.OperatorBudgetUsage()[c.spec.Effect]; n != 1 {
						t.Errorf("%s: one call used %d of the operator budget", engine, n)
					}
					if second := call(); !errors.As(second.err, &spent) {
						t.Errorf("%s: the second call passed @limit=1 (error %q)", engine, errText(second.err))
					}
				}
				runs[engine] = first
			}
			vm, ev := runs["vm"], runs["evaluator"]
			if errText(vm.err) != errText(ev.err) || vm.exit != ev.exit {
				t.Errorf("VM error %q exit %v, evaluator error %q exit %v", errText(vm.err), vm.exit, errText(ev.err), ev.exit)
			}
			if !slices.Equal(vm.events, ev.events) {
				t.Errorf("trace differs\nVM:        %q\nevaluator: %q", vm.events, ev.events)
			}
		})
	}
}

// The callback of _terminal_withTerminal runs inside the charge scope of the
// call that started it, but its own effects are charged.
func TestTerminalCallbackIsChargedInsideTheScope(t *testing.T) {
	old := effects.Registry["IO"]["withTerminal"]
	defer func() { effects.Registry["IO"]["withTerminal"] = old }()
	session := &eval.TaggedValue{ModulePath: "std/terminal", TypeName: "TerminalSession", CtorName: "TerminalSession", Fields: []eval.Value{&eval.IntValue{Value: 7}}}
	effects.RegisterOp("IO", "withTerminal", func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return ctx.FnCaller(args[1], session)
	})
	printIndex := slices.Index(bytecode.EffectBuiltinNames, "__io_println")
	body := &bytecode.FuncPrototype{Name: "body", NumRegs: 3, NumParams: 1}
	img := bytecode.NewImage()
	addConstants(img, body, bytecode.NewString("x"))
	body.Instructions = []bytecode.Instruction{
		bytecode.EncodeABx(bytecode.OpLoadConst, 2, 0),
		bytecode.EncodeABC(bytecode.OpEffectCall, 1, uint8(printIndex), 1),
		bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0),
	}
	img.AddPrototype(body)
	index := slices.Index(bytecode.EffectBuiltinNames, "__terminal_withTerminal")
	args := []bytecode.Value{zeroArg(t, builtinParam(t, "_terminal_withTerminal", 0)), bytecode.NewClosure(body, nil)}
	for _, tc := range []struct {
		limit int
		fails bool
	}{{1, true}, {2, false}} {
		ctx := gateContext("IO")
		ctx.PushBudgetFrame("f", map[string]int{"IO": tc.limit}, nil)
		m := NewVM(img)
		m.Effects = ctx
		_, err := m.callEffectBuiltin(index, args)
		var spent *effects.BudgetExhaustedError
		if errors.As(err, &spent) != tc.fails || !tc.fails && err != nil {
			t.Errorf("IO @limit=%d for a terminal call and a println in it: %v", tc.limit, err)
		}
	}
}

func builtinParam(t *testing.T, name string, i int) types.Type {
	t.Helper()
	spec, ok := builtins.GetSpec(name)
	if !ok {
		t.Fatalf("%s is not registered", name)
	}
	return spec.Type().(*types.TFunc2).Params[i]
}

// The other dispatch paths run a builtin with no effect context, and so with no
// capability check. Only pure builtins may be reachable there.
func TestUncheckedDispatchIsPureOnly(t *testing.T) {
	pure := func(where, name string) {
		spec, ok := builtins.GetSpec(name)
		if !ok {
			return // a VM-only helper
		}
		if !spec.IsPure || len(builtins.EnforcedEffects(spec)) > 0 {
			t.Errorf("%s in %s has effects %v and would run without a capability check", name, where, builtins.EnforcedEffects(spec))
		}
	}
	for _, ir := range bytecode.AdaptedBuiltinNames {
		pure("AdaptedBuiltinNames", bytecode.AdaptedRegistryName(ir))
	}
	for _, ir := range slices.Concat(bytecode.BuiltinNames, bytecode.HOFBuiltinNames) {
		pure("the native tables", strings.TrimPrefix(ir, "_"))
	}
	if len(bytecode.AdaptedBuiltinNames) == 0 {
		t.Error("AdaptedBuiltinNames is empty")
	}

	// callEvalBuiltin (builtins_xml.go) takes a name: read them from the source.
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	call := regexp.MustCompile(`callEvalBuiltin\(([^,)]*)`)
	found := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range call.FindAllStringSubmatch(string(src), -1) {
			if strings.HasPrefix(m[1], "name string") {
				continue // the definition
			}
			name, ok := strings.CutPrefix(m[1], `"`)
			if !ok {
				t.Errorf("%s: callEvalBuiltin(%s): the name must be a literal so that this test can check it", file, m[1])
				continue
			}
			pure(file, strings.TrimSuffix(name, `"`))
			found++
		}
	}
	if found == 0 {
		t.Error("found no callEvalBuiltin call: the pattern is out of date")
	}
}
