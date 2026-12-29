package vm

import (
	"slices"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// #1864: getEnv returns Err(NotFound(name)) from the evaluator. EnvError was
// not in a hand-kept table, so getEnvOr failed on the VM instead of falling
// back. Any std ADT now converts at its declaration-order ordinal.
func TestEvalToBytecodeConvertsUnlistedStdADT(t *testing.T) {
	for ctor, want := range map[string]int{"NotFound": 0, "NotAllowed": 1} {
		v := &eval.TaggedValue{ModulePath: "std/env", TypeName: "EnvError", CtorName: ctor,
			Fields: []eval.Value{&eval.StringValue{Value: "X"}}}
		bv, err := EvalToBytecode(v)
		if err != nil {
			t.Fatalf("%s: %v", ctor, err)
		}
		if bv.Tag != bytecode.TagADT || bv.Obj.(*bytecode.ADTObj).Tag != want {
			t.Errorf("%s: got %v, want ADT tag %d", ctor, bv, want)
		}
	}
	if _, err := EvalToBytecode(&eval.TaggedValue{ModulePath: "user/mod", TypeName: "EnvError", CtorName: "NotFound"}); err == nil {
		t.Error("a user ADT must not borrow a std type's ordinals")
	}
}

// Go code builds values of these types on the VM. Their constructors must be in
// the order of the declarations in std/, which the compiler numbers tags by.
func TestStdADTTypesMatchStdlibDeclarations(t *testing.T) {
	declared := stdADTTypes()
	if len(declared) < 20 {
		t.Fatalf("parsed only %d std ADTs from the embedded stdlib", len(declared))
	}
	for _, typ := range bytecode.StdADTTypes {
		if want := declared[typ.Module+"."+typ.Name]; want == nil || !slices.Equal(want.Ctors, typ.Ctors) {
			t.Errorf("%s.%s has constructors %v, the declaration says %+v", typ.Module, typ.Name, typ.Ctors, want)
		}
	}
}

// Constructor identity is module, type and name together.
func TestStdConstructorPositions(t *testing.T) {
	for _, c := range []struct {
		module, typ, ctor string
		tag               int
		handle            bool
	}{
		{"std/terminal", "TerminalSession", "TerminalSession", 0, true},
		{"std/process", "ProcessHandle", "ProcessHandle", 0, true},
		{"std/stream", "StreamSource", "StreamSource", 0, true},
		{"std/stream", "StreamConn", "StreamConn", 0, true},
		{"std/terminal", "TerminalKey", "Delete", 13, false},
		{"std/terminal", "TerminalEvent", "Reply", 2, false},
		{"std/terminal", "TerminalEvent", "Idle", 5, false},
		{"std/terminal", "TerminalError", "CleanupFailure", 7, false},
		{"std/process", "WorkerCancelError", "WorkerCancelFailed", 3, false},
	} {
		typ := stdADTType(c.module, c.typ)
		if typ == nil {
			t.Errorf("%s.%s not found", c.module, c.typ)
			continue
		}
		if tag, ok := typ.Ordinal(c.ctor); !ok || tag != c.tag || typ.Handle != c.handle {
			t.Errorf("%s.%s.%s: tag %d (%v), handle %v", c.module, c.typ, c.ctor, tag, ok, typ.Handle)
		}
	}
	if stdADTType("app", "TerminalEvent") != nil || stdADTType("std/terminal", "Unknown") != nil {
		t.Error("a type std does not declare was found")
	}
	if _, ok := stdADTType("std/terminal", "TerminalSession").Ordinal("Text"); ok {
		t.Error("a constructor of another type was found")
	}
}
