package builtins

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

func TestFSExtraBuiltinsRegistered(t *testing.T) {
	want := []struct {
		name    string
		numArgs int
	}{
		{"_fs_stat", 1},
		{"_fs_copyFile", 2},
		{"_fs_glob", 1},
		{"_fs_tempDir", 1},
		{"_fs_createTemp", 2},
		{"_fs_foldLinesStep", 3},
		{"_fs_foldChunksStep", 4},
	}
	for _, tc := range want {
		spec, ok := GetSpec(tc.name)
		if !ok {
			t.Fatalf("%s is not registered", tc.name)
		}
		if spec.Module != "std/fs" {
			t.Errorf("%s module = %q, want std/fs", tc.name, spec.Module)
		}
		if spec.Effect != "FS" || spec.IsPure {
			t.Errorf("%s effect=%q isPure=%v, want FS/false", tc.name, spec.Effect, spec.IsPure)
		}
		if spec.NumArgs != tc.numArgs {
			t.Errorf("%s NumArgs = %d, want %d", tc.name, spec.NumArgs, tc.numArgs)
		}
		if spec.Metadata == nil || spec.Metadata.Since != "v1.8.0" || spec.Metadata.Stability != StabilityExperimental {
			t.Errorf("%s metadata unexpected: %+v", tc.name, spec.Metadata)
		}
		if spec.Type() == nil {
			t.Errorf("%s Type() returned nil", tc.name)
		}
	}
}

func TestFSExtraBuiltinsEndToEnd(t *testing.T) {
	dir := t.TempDir()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	ctx := effects.NewEffContext(nil)
	ctx.Env.Sandbox = dir
	ctx.Grant(effects.NewCapability("FS"))
	t.Cleanup(func() { _ = ctx.CloseFSRoot() })

	// tempDir
	tdSpec, _ := GetSpec("_fs_tempDir")
	td, err := tdSpec.Impl(ctx, []eval.Value{&eval.UnitValue{}})
	if err != nil || td.(*eval.StringValue).Value != dir {
		t.Fatalf("_fs_tempDir = %v, %v; want %q", td, err, dir)
	}

	// createTemp
	ctSpec, _ := GetSpec("_fs_createTemp")
	ctRes, err := ctSpec.Impl(ctx, []eval.Value{&eval.StringValue{Value: ""}, &eval.StringValue{Value: "core4-*.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	tmpPath := ctRes.(*eval.TaggedValue).Fields[0].(*eval.StringValue).Value
	if err := os.WriteFile(tmpPath, []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// stat
	statSpec, _ := GetSpec("_fs_stat")
	stRes, err := statSpec.Impl(ctx, []eval.Value{&eval.StringValue{Value: tmpPath}})
	if err != nil {
		t.Fatal(err)
	}
	stRec := stRes.(*eval.TaggedValue).Fields[0].(*eval.RecordValue)
	if stRec.Fields["size"].(*eval.IntValue).Value != 14 {
		t.Errorf("stat size = %v, want 14", stRec.Fields["size"])
	}

	// copyFile
	cpSpec, _ := GetSpec("_fs_copyFile")
	cpRes, err := cpSpec.Impl(ctx, []eval.Value{&eval.StringValue{Value: tmpPath}, &eval.StringValue{Value: "copy.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := cpRes.(*eval.TaggedValue).Fields[0].(*eval.IntValue).Value; got != 14 {
		t.Errorf("copyFile = %d, want 14", got)
	}

	// glob
	globSpec, _ := GetSpec("_fs_glob")
	glRes, err := globSpec.Impl(ctx, []eval.Value{&eval.StringValue{Value: "*.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(glRes.(*eval.TaggedValue).Fields[0].(*eval.ListValue).Elements) != 2 {
		t.Errorf("glob *.txt = %v, want 2 matches", glRes)
	}

	// foldLinesStep with Stop
	ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
		n := args[0].(*eval.IntValue).Value + 1
		ctor := "Continue"
		if n == 2 {
			ctor = "Stop"
		}
		return &eval.TaggedValue{
			ModulePath: "std/iter",
			TypeName:   "FoldStep",
			CtorName:   ctor,
			Fields:     []eval.Value{&eval.IntValue{Value: n}},
		}, nil
	}
	flSpec, _ := GetSpec("_fs_foldLinesStep")
	flRes, err := flSpec.Impl(ctx, []eval.Value{
		&eval.StringValue{Value: "copy.txt"},
		&eval.IntValue{Value: 0},
		&eval.BuiltinFunction{Name: "step"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := flRes.(*eval.TaggedValue).Fields[0].(*eval.IntValue).Value; got != 2 {
		t.Errorf("foldLinesStep = %d, want 2", got)
	}

	// foldChunksStep with Stop
	fcSpec, _ := GetSpec("_fs_foldChunksStep")
	fcRes, err := fcSpec.Impl(ctx, []eval.Value{
		&eval.StringValue{Value: "copy.txt"},
		&eval.IntValue{Value: 4},
		&eval.IntValue{Value: 0},
		&eval.BuiltinFunction{Name: "step"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := fcRes.(*eval.TaggedValue).Fields[0].(*eval.IntValue).Value; got != 2 {
		t.Errorf("foldChunksStep = %d, want 2", got)
	}
}
