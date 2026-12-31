package vm

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

func compileNativeEffectProg(t *testing.T, name string, args []stmt.Expr) (*bytecode.BytecodeImage, *bytecode.FuncPrototype) {
	t.Helper()
	img, err := compiler.Compile(&stmt.Program{
		FuncDecls: []stmt.FuncDecl{{
			Name:     "run",
			Exported: true,
			Return:   stmt.BuiltinCall{Name: name, Args: args},
		}},
	})
	if err != nil {
		t.Fatalf("compile %s: %v", name, err)
	}
	for _, p := range img.Prototypes {
		if p.Name == "run" {
			if p.EvalOnly {
				t.Fatalf("%s compiled as EvalOnly: %s", name, p.EvalReason)
			}
			return img, p
		}
	}
	t.Fatalf("%s: prototype 'run' missing", name)
	return nil, nil
}

func TestFSBuiltinsNativeVM(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hello.txt")
	rawPath := filepath.Join(dir, "raw.bin")
	movedPath := filepath.Join(dir, "moved.txt")
	subDir := filepath.Join(dir, "sub")

	ctx := effects.NewEffContext(nil)
	ctx.Grant(effects.Capability{Name: "FS"})

	// writeFile
	img, proto := compileNativeEffectProg(t, "__fs_writeFile", []stmt.Expr{
		stmt.LitString{Value: path},
		stmt.LitString{Value: "hello"},
	})
	m := NewVM(img)
	m.Effects = ctx
	if got, err := m.Run(proto, nil); err != nil || got.Tag != bytecode.TagUnit {
		t.Fatalf("writeFile: got=%v err=%v", got, err)
	}
	if m.EffectCalls != 1 {
		t.Fatalf("writeFile EffectCalls=%d, want 1", m.EffectCalls)
	}

	// readFile
	img, proto = compileNativeEffectProg(t, "__fs_readFile", []stmt.Expr{stmt.LitString{Value: path}})
	m = NewVM(img)
	m.Effects = ctx
	if got, err := m.Run(proto, nil); err != nil || got.Tag != bytecode.TagString || got.AsString() != "hello" {
		t.Fatalf("readFile: got=%v err=%v", got, err)
	}

	// appendFile + readFileResult
	img, proto = compileNativeEffectProg(t, "__fs_appendFile", []stmt.Expr{stmt.LitString{Value: path}, stmt.LitString{Value: "!"}})
	m = NewVM(img)
	m.Effects = ctx
	if _, err := m.Run(proto, nil); err != nil {
		t.Fatalf("appendFile: %v", err)
	}
	img, proto = compileNativeEffectProg(t, "__fs_readFileResult", []stmt.Expr{stmt.LitString{Value: path}})
	m = NewVM(img)
	m.Effects = ctx
	got, err := m.Run(proto, nil)
	if err != nil || got.Tag != bytecode.TagADT || got.AsADT().Ctor() != "Ok" || got.AsADT().Fields[0].AsString() != "hello!" {
		t.Fatalf("readFileResult: got=%v err=%v", got, err)
	}

	// writeFileBytesResult (via effect builtin index) + readFileRaw
	rawBytes := []byte{0x01, 0xff, 0x42}
	wbIdx := -1
	for i, n := range bytecode.EffectBuiltinNames {
		if n == "__fs_writeFileBytesResult" {
			wbIdx = i
			break
		}
	}
	if wbIdx < 0 {
		t.Fatal("__fs_writeFileBytesResult missing from EffectBuiltinNames")
	}
	m = NewVM(img)
	m.Effects = ctx
	got, err = m.callEffectBuiltin(wbIdx, []bytecode.Value{
		bytecode.NewString(rawPath),
		bytecode.NewBytes(&bytecode.BytesObj{B: rawBytes}),
	})
	if err != nil || got.Tag != bytecode.TagADT || got.AsADT().Ctor() != "Ok" {
		t.Fatalf("writeFileBytesResult: got=%v err=%v", got, err)
	}
	img, proto = compileNativeEffectProg(t, "__fs_readFileRaw", []stmt.Expr{stmt.LitString{Value: rawPath}})
	m = NewVM(img)
	m.Effects = ctx
	got, err = m.Run(proto, nil)
	if err != nil || got.Tag != bytecode.TagADT || got.AsADT().Ctor() != "Ok" || string(got.AsADT().Fields[0].AsBytes().B) != string(rawBytes) {
		t.Fatalf("readFileRaw: got=%v err=%v", got, err)
	}

	// exists / isFile / isDir / mkdir / listDir / rename / removeFile
	img, proto = compileNativeEffectProg(t, "__fs_mkdir", []stmt.Expr{stmt.LitString{Value: subDir}})
	m = NewVM(img)
	m.Effects = ctx
	if _, err := m.Run(proto, nil); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	img, proto = compileNativeEffectProg(t, "__fs_isDir", []stmt.Expr{stmt.LitString{Value: subDir}})
	m = NewVM(img)
	m.Effects = ctx
	if got, err := m.Run(proto, nil); err != nil || got.Tag != bytecode.TagBool || !got.Bool {
		t.Fatalf("isDir: got=%v err=%v", got, err)
	}
	img, proto = compileNativeEffectProg(t, "__fs_isFile", []stmt.Expr{stmt.LitString{Value: path}})
	m = NewVM(img)
	m.Effects = ctx
	if got, err := m.Run(proto, nil); err != nil || got.Tag != bytecode.TagBool || !got.Bool {
		t.Fatalf("isFile: got=%v err=%v", got, err)
	}
	img, proto = compileNativeEffectProg(t, "__fs_listDir", []stmt.Expr{stmt.LitString{Value: dir}})
	m = NewVM(img)
	m.Effects = ctx
	if got, err := m.Run(proto, nil); err != nil || got.Tag != bytecode.TagList || len(got.AsList()) != 3 {
		t.Fatalf("listDir: got=%v err=%v", got, err)
	}
	img, proto = compileNativeEffectProg(t, "__fs_rename", []stmt.Expr{stmt.LitString{Value: path}, stmt.LitString{Value: movedPath}})
	m = NewVM(img)
	m.Effects = ctx
	if _, err := m.Run(proto, nil); err != nil {
		t.Fatalf("rename: %v", err)
	}
	img, proto = compileNativeEffectProg(t, "__fs_exists", []stmt.Expr{stmt.LitString{Value: path}})
	m = NewVM(img)
	m.Effects = ctx
	if got, err := m.Run(proto, nil); err != nil || got.Tag != bytecode.TagBool || got.Bool {
		t.Fatalf("exists(old): got=%v err=%v", got, err)
	}
	img, proto = compileNativeEffectProg(t, "__fs_removeFile", []stmt.Expr{stmt.LitString{Value: movedPath}})
	m = NewVM(img)
	m.Effects = ctx
	if _, err := m.Run(proto, nil); err != nil {
		t.Fatalf("removeFile: %v", err)
	}

	// Capability denial: FS not granted.
	img, proto = compileNativeEffectProg(t, "__fs_readFile", []stmt.Expr{stmt.LitString{Value: rawPath}})
	m = NewVM(img)
	m.Effects = effects.NewEffContext(nil)
	if _, err := m.Run(proto, nil); err == nil || !strings.Contains(err.Error(), "FS") {
		t.Fatalf("expected FS capability denial, got %v", err)
	}
}

func TestListDirResultNativeVM(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	img, proto := compileNativeEffectProg(t, "__fs_listDirResult", []stmt.Expr{stmt.LitString{Value: missing}})
	m := NewVM(img)
	m.Effects = effects.NewEffContext(nil)
	m.Effects.Grant(effects.NewCapability("FS"))
	got, err := m.Run(proto, nil)
	if err != nil || got.Tag != bytecode.TagADT || got.AsADT().Ctor() != "Err" {
		t.Fatalf("listDirResult on missing directory: got=%v err=%v", got, err)
	}
}
