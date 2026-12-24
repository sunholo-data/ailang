package vm

import (
	"runtime"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

func TestProcessExecAndExecWithNative(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix env/echo test")
	}

	for _, name := range []string{"__process_exec", "__process_exec_with"} {
		img, err := compiler.Compile(&stmt.Program{FuncDecls: []stmt.FuncDecl{{
			Name:   "run_" + name,
			Return: stmt.BuiltinCall{Name: name, Args: []stmt.Expr{stmt.LitUnit{}}},
		}}})
		if err != nil {
			t.Fatalf("compile %s: %v", name, err)
		}
		if img.Prototypes[0].EvalOnly {
			t.Fatalf("%s requires evaluator fallback", name)
		}
	}

	m := NewVM(bytecode.NewImage())
	m.Effects = effects.NewEffContext(nil)
	m.Effects.Grant(effects.NewCapability("Process"))
	m.Effects.Process = effects.NewProcessContext()

	// Call __process_exec_with directly through the VM effect bridge
	idx := terminalEffectIndex(t, "__process_exec_with")
	opts := bytecode.NewRecord([]bytecode.RecordField{
		{Name: "args", Value: bytecode.NewList(nil)},
		{Name: "clearEnv", Value: bytecode.NewBool(true)},
		{Name: "cmd", Value: bytecode.NewString("env")},
		{Name: "cwd", Value: bytecode.NewString("")},
		{Name: "env", Value: bytecode.NewList([]bytecode.Value{
			bytecode.NewRecord([]bytecode.RecordField{
				{Name: "key", Value: bytecode.NewString("VM_KEY")},
				{Name: "value", Value: bytecode.NewString("vm_val")},
			}),
		})},
		{Name: "timeoutMs", Value: bytecode.NewInt(5000)},
	})

	res, err := m.callEffectBuiltin(idx, []bytecode.Value{opts})
	if err != nil {
		t.Fatalf("callEffectBuiltin(__process_exec_with): %v", err)
	}
	if res.AsADT().Ctor() != "Ok" {
		t.Fatalf("expected Ok, got %v", res)
	}
	outRec := res.AsADT().Fields[0].AsRecord()
	var stdout string
	for _, f := range outRec {
		if f.Name == "stdout" {
			stdout = string(f.Value.AsBytes().B)
		}
	}
	if !strings.Contains(stdout, "VM_KEY=vm_val\n") {
		t.Fatalf("expected VM_KEY=vm_val in stdout, got %q", stdout)
	}

	// Confined mode must fail-closed with Err(NotAllowed(...))
	m.Effects.Process.Confined = true
	resConfined, err := m.callEffectBuiltin(idx, []bytecode.Value{opts})
	if err != nil {
		t.Fatalf("confined callEffectBuiltin: %v", err)
	}
	if resConfined.AsADT().Ctor() != "Err" || resConfined.AsADT().Fields[0].AsADT().Ctor() != "NotAllowed" {
		t.Fatalf("expected Err(NotAllowed), got %v", resConfined)
	}
}
