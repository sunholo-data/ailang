package vm

import (
	"encoding/base64"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

func zipEffectIndex(t *testing.T, irName string) int {
	t.Helper()
	for i, n := range bytecode.EffectBuiltinNames {
		if n == irName {
			return i
		}
	}
	t.Fatalf("%s missing from bytecode.EffectBuiltinNames", irName)
	return -1
}

func assertMatchesEvalImpl(t *testing.T, ctx *effects.EffContext, irName string, vmArgs []bytecode.Value) bytecode.Value {
	t.Helper()
	idx := zipEffectIndex(t, irName)
	img, proto := compileNativeEffectProg(t, irName, dummyLitArgs(len(vmArgs)))
	_ = proto
	m := NewVM(img)
	m.Effects = ctx
	vmGot, vmErr := m.callEffectBuiltin(idx, vmArgs)
	if vmErr != nil {
		t.Fatalf("vm %s: %v", irName, vmErr)
	}
	if m.EffectCalls != 1 {
		t.Fatalf("vm %s EffectCalls=%d, want 1", irName, m.EffectCalls)
	}

	spec, ok := builtins.GetSpec(strings.TrimPrefix(irName, "_"))
	if !ok {
		t.Fatalf("missing builtin spec for %s", irName)
	}
	evalArgs := make([]eval.Value, len(vmArgs))
	for i, a := range vmArgs {
		ev, err := BytecodeToEval(a)
		if err != nil {
			t.Fatalf("convert arg %d for %s: %v", i, irName, err)
		}
		evalArgs[i] = ev
	}
	evalGot, evalErr := spec.Impl(ctx, evalArgs)
	if evalErr != nil {
		t.Fatalf("eval %s: %v", irName, evalErr)
	}
	evalAsBC, err := EvalToBytecode(evalGot)
	if err != nil {
		t.Fatalf("EvalToBytecode %s: %v", irName, err)
	}
	if Show(vmGot) != Show(evalAsBC) {
		t.Fatalf("%s parity mismatch:\n  vm:   %s\n  eval: %s", irName, Show(vmGot), Show(evalAsBC))
	}
	return vmGot
}

func dummyLitArgs(n int) []stmt.Expr {
	args := make([]stmt.Expr, n)
	for i := range args {
		args[i] = stmt.LitString{Value: ""}
	}
	return args
}

func TestZipBuiltinsNativeVM(t *testing.T) {
	dir := t.TempDir()
	textZip := filepath.Join(dir, "text.zip")
	binZip := filepath.Join(dir, "bin.zip")
	missingZip := filepath.Join(dir, "does-not-exist.zip")

	ctx := effects.NewEffContext(nil)
	ctx.Grant(effects.Capability{Name: "FS"})

	// Verify all 5 effectful std/zip builtins compile natively (no EvalOnly).
	for _, tc := range []struct {
		name string
		n    int
	}{
		{"__zip_listEntries", 1},
		{"__zip_readEntry", 2},
		{"__zip_readEntryBytes", 2},
		{"__zip_createArchive", 2},
		{"__zip_createArchiveWithBytes", 2},
	} {
		compileNativeEffectProg(t, tc.name, dummyLitArgs(tc.n))
	}

	// createArchive (also run through compiled bytecode OpEffectCall).
	textEntries := []bytecode.Value{
		bytecode.NewRecord([]bytecode.RecordField{
			{Name: "name", Value: bytecode.NewString("hello.txt")},
			{Name: "content", Value: bytecode.NewString("hello zip")},
		}),
		bytecode.NewRecord([]bytecode.RecordField{
			{Name: "name", Value: bytecode.NewString("sub/note.txt")},
			{Name: "content", Value: bytecode.NewString("nested")},
		}),
	}
	created := assertMatchesEvalImpl(t, ctx, "__zip_createArchive", []bytecode.Value{
		bytecode.NewString(textZip),
		bytecode.NewList(textEntries),
	})
	if created.Tag != bytecode.TagADT || created.AsADT().Ctor() != "Ok" || created.AsADT().Fields[0].Tag != bytecode.TagUnit {
		t.Fatalf("createArchive: got %v, want Ok(())", created)
	}

	// listEntries via compiled bytecode Run.
	img, proto := compileNativeEffectProg(t, "__zip_listEntries", []stmt.Expr{stmt.LitString{Value: textZip}})
	m := NewVM(img)
	m.Effects = ctx
	listedRun, err := m.Run(proto, nil)
	if err != nil {
		t.Fatalf("Run __zip_listEntries: %v", err)
	}
	if m.EffectCalls != 1 {
		t.Fatalf("Run __zip_listEntries EffectCalls=%d, want 1", m.EffectCalls)
	}
	listed := assertMatchesEvalImpl(t, ctx, "__zip_listEntries", []bytecode.Value{bytecode.NewString(textZip)})
	if Show(listedRun) != Show(listed) {
		t.Fatalf("Run vs callEffectBuiltin listEntries: %s != %s", Show(listedRun), Show(listed))
	}
	if listed.Tag != bytecode.TagADT || listed.AsADT().Ctor() != "Ok" {
		t.Fatalf("listEntries: got %v, want Ok([string])", listed)
	}
	elems := listed.AsADT().Fields[0].AsList()
	if len(elems) != 2 || elems[0].AsString() != "hello.txt" || elems[1].AsString() != "sub/note.txt" {
		t.Fatalf("listEntries entries = %v, want [hello.txt sub/note.txt]", elems)
	}

	// readEntry via compiled bytecode Run and parity check.
	img, proto = compileNativeEffectProg(t, "__zip_readEntry", []stmt.Expr{
		stmt.LitString{Value: textZip},
		stmt.LitString{Value: "hello.txt"},
	})
	m = NewVM(img)
	m.Effects = ctx
	readRun, err := m.Run(proto, nil)
	if err != nil {
		t.Fatalf("Run __zip_readEntry: %v", err)
	}
	read := assertMatchesEvalImpl(t, ctx, "__zip_readEntry", []bytecode.Value{
		bytecode.NewString(textZip),
		bytecode.NewString("hello.txt"),
	})
	if Show(readRun) != Show(read) || read.AsADT().Ctor() != "Ok" || read.AsADT().Fields[0].AsString() != "hello zip" {
		t.Fatalf("readEntry: run=%s got=%s", Show(readRun), Show(read))
	}

	// createArchiveWithBytes + readEntryBytes parity check.
	payload := []byte{0x00, 0x01, 0xfe, 0xff, 'Z', 'I', 'P'}
	encoded := base64.StdEncoding.EncodeToString(payload)
	binEntries := []bytecode.Value{
		bytecode.NewRecord([]bytecode.RecordField{
			{Name: "name", Value: bytecode.NewString("data.bin")},
			{Name: "data", Value: bytecode.NewString(encoded)},
		}),
	}
	createdBin := assertMatchesEvalImpl(t, ctx, "__zip_createArchiveWithBytes", []bytecode.Value{
		bytecode.NewString(binZip),
		bytecode.NewList(binEntries),
	})
	if createdBin.Tag != bytecode.TagADT || createdBin.AsADT().Ctor() != "Ok" {
		t.Fatalf("createArchiveWithBytes: got %v, want Ok(())", createdBin)
	}
	img, proto = compileNativeEffectProg(t, "__zip_readEntryBytes", []stmt.Expr{
		stmt.LitString{Value: binZip},
		stmt.LitString{Value: "data.bin"},
	})
	m = NewVM(img)
	m.Effects = ctx
	readBytesRun, err := m.Run(proto, nil)
	if err != nil {
		t.Fatalf("Run __zip_readEntryBytes: %v", err)
	}
	readBytes := assertMatchesEvalImpl(t, ctx, "__zip_readEntryBytes", []bytecode.Value{
		bytecode.NewString(binZip),
		bytecode.NewString("data.bin"),
	})
	if Show(readBytesRun) != Show(readBytes) || readBytes.AsADT().Ctor() != "Ok" || readBytes.AsADT().Fields[0].AsString() != encoded {
		t.Fatalf("readEntryBytes: run=%s got=%s want=%q", Show(readBytesRun), Show(readBytes), encoded)
	}

	// Error parity: missing archive, missing entry, path traversal.
	if got := assertMatchesEvalImpl(t, ctx, "__zip_listEntries", []bytecode.Value{bytecode.NewString(missingZip)}); got.AsADT().Ctor() != "Err" {
		t.Fatalf("missing zip listEntries: got %v, want Err", got)
	}
	if got := assertMatchesEvalImpl(t, ctx, "__zip_readEntry", []bytecode.Value{bytecode.NewString(textZip), bytecode.NewString("nope.txt")}); got.AsADT().Ctor() != "Err" {
		t.Fatalf("missing entry readEntry: got %v, want Err", got)
	}
	if got := assertMatchesEvalImpl(t, ctx, "__zip_readEntry", []bytecode.Value{bytecode.NewString(textZip), bytecode.NewString("../etc/passwd")}); got.AsADT().Ctor() != "Err" {
		t.Fatalf("path traversal readEntry: got %v, want Err", got)
	}
	if got := assertMatchesEvalImpl(t, ctx, "__zip_readEntryBytes", []bytecode.Value{bytecode.NewString(binZip), bytecode.NewString("../secret")}); got.AsADT().Ctor() != "Err" {
		t.Fatalf("path traversal readEntryBytes: got %v, want Err", got)
	}

	// Missing effect context must fail loudly rather than bypassing host dispatch.
	img, proto = compileNativeEffectProg(t, "__zip_listEntries", []stmt.Expr{stmt.LitString{Value: textZip}})
	m = NewVM(img)
	if _, err := m.Run(proto, nil); err == nil || !strings.Contains(err.Error(), "effect context") {
		t.Fatalf("expected missing effect context error, got %v", err)
	}
}
