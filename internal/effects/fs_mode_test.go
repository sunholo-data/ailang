package effects

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

func newReadOnlyFSCtx(t *testing.T, sandbox string) *EffContext {
	t.Helper()
	ctx := NewEffContext(nil)
	ctx.Grant(NewCapability("FS"))
	ctx.Env.Sandbox = sandbox
	ctx.Env.FSReadOnly = true
	// Explicitly leave ProtectGitDir false and DenyWrite empty to prove
	// FSReadOnly refuses mutations before the gitdir/deny-write early return.
	ctx.Env.ProtectGitDir = false
	ctx.Env.DenyWrite = nil
	t.Cleanup(func() { _ = ctx.CloseFSRoot() })
	return ctx
}

func assertReadOnlyResultErr(t *testing.T, name string, val eval.Value, err error, substr string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: expected Result Err, got Go error: %v", name, err)
	}
	assertResultErrContains(t, val, substr)
}

func TestFSReadOnly_AllowsAllReadAndQueryOps(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hi!"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	ctx := newReadOnlyFSCtx(t, dir)

	t.Run("readFile", func(t *testing.T) {
		v, err := fsReadFile(ctx, []eval.Value{&eval.StringValue{Value: "hello.txt"}})
		if err != nil {
			t.Fatal(err)
		}
		if sv, ok := v.(*eval.StringValue); !ok || sv.Value != "hi!" {
			t.Fatalf("got %#v, want \"hi!\"", v)
		}
	})
	t.Run("readFileBytes", func(t *testing.T) {
		v, err := fsReadFileBytes(ctx, []eval.Value{&eval.StringValue{Value: "hello.txt"}})
		if err != nil {
			t.Fatal(err)
		}
		if tv, ok := v.(*eval.TaggedValue); !ok || tv.CtorName != "Ok" {
			t.Fatalf("got %#v, want Ok", v)
		}
	})
	t.Run("readFileResult", func(t *testing.T) {
		v, err := fsReadFileResult(ctx, []eval.Value{&eval.StringValue{Value: "hello.txt"}})
		if err != nil {
			t.Fatal(err)
		}
		if tv, ok := v.(*eval.TaggedValue); !ok || tv.CtorName != "Ok" {
			t.Fatalf("got %#v, want Ok", v)
		}
	})
	t.Run("readFileRaw", func(t *testing.T) {
		v, err := fsReadFileRaw(ctx, []eval.Value{&eval.StringValue{Value: "hello.txt"}})
		if err != nil {
			t.Fatal(err)
		}
		if tv, ok := v.(*eval.TaggedValue); !ok || tv.CtorName != "Ok" {
			t.Fatalf("got %#v, want Ok", v)
		}
	})
	t.Run("exists", func(t *testing.T) {
		v, err := fsExists(ctx, []eval.Value{&eval.StringValue{Value: "hello.txt"}})
		if err != nil {
			t.Fatal(err)
		}
		if bv, ok := v.(*eval.BoolValue); !ok || !bv.Value {
			t.Fatalf("got %#v, want true", v)
		}
	})
	t.Run("isDir", func(t *testing.T) {
		v, err := fsIsDir(ctx, []eval.Value{&eval.StringValue{Value: "sub"}})
		if err != nil {
			t.Fatal(err)
		}
		if bv, ok := v.(*eval.BoolValue); !ok || !bv.Value {
			t.Fatalf("got %#v, want true", v)
		}
	})
	t.Run("isFile", func(t *testing.T) {
		v, err := fsIsFile(ctx, []eval.Value{&eval.StringValue{Value: "hello.txt"}})
		if err != nil {
			t.Fatal(err)
		}
		if bv, ok := v.(*eval.BoolValue); !ok || !bv.Value {
			t.Fatalf("got %#v, want true", v)
		}
	})
	t.Run("listDir", func(t *testing.T) {
		v, err := fsListDir(ctx, []eval.Value{&eval.StringValue{Value: "."}})
		if err != nil {
			t.Fatal(err)
		}
		if lv, ok := v.(*eval.ListValue); !ok || len(lv.Elements) != 2 {
			t.Fatalf("got %#v, want 2 entries", v)
		}
	})
	t.Run("FSOpen and FSStat", func(t *testing.T) {
		f, err := ctx.FSOpen("hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
		if _, err := ctx.FSStat("hello.txt"); err != nil {
			t.Fatal(err)
		}
	})
}

func TestFSReadOnly_RefusesAllMutatingOps(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(existing, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	emptyDir := filepath.Join(dir, "empty")
	if err := os.Mkdir(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}

	ctx := newReadOnlyFSCtx(t, dir)
	if !ctx.FSReadOnly() {
		t.Fatal("expected FSReadOnly() == true")
	}

	// Panicking (Go error) ops.
	errCases := []struct {
		name string
		fn   func() (eval.Value, error)
	}{
		{"writeFile", func() (eval.Value, error) {
			return fsWriteFile(ctx, []eval.Value{&eval.StringValue{Value: "new.txt"}, &eval.StringValue{Value: "x"}})
		}},
		{"writeFileBytes", func() (eval.Value, error) {
			return fsWriteFileBytes(ctx, []eval.Value{&eval.StringValue{Value: "new.bin"}, &eval.BytesValue{Value: []byte("x")}})
		}},
		{"appendFile", func() (eval.Value, error) {
			return fsAppendFile(ctx, []eval.Value{&eval.StringValue{Value: "keep.txt"}, &eval.StringValue{Value: "x"}})
		}},
		{"appendFileBytes", func() (eval.Value, error) {
			return fsAppendFileBytes(ctx, []eval.Value{&eval.StringValue{Value: "keep.txt"}, &eval.BytesValue{Value: []byte("x")}})
		}},
		{"mkdir", func() (eval.Value, error) {
			return fsMkdir(ctx, []eval.Value{&eval.StringValue{Value: "d1"}})
		}},
		{"mkdirAll", func() (eval.Value, error) {
			return fsMkdirAll(ctx, []eval.Value{&eval.StringValue{Value: "a/b/c"}})
		}},
		{"removeFile", func() (eval.Value, error) {
			return fsRemoveFile(ctx, []eval.Value{&eval.StringValue{Value: "keep.txt"}})
		}},
		{"renameFile", func() (eval.Value, error) {
			return fsRenameFile(ctx, []eval.Value{&eval.StringValue{Value: "keep.txt"}, &eval.StringValue{Value: "moved.txt"}})
		}},
	}
	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.fn()
			if err == nil || !strings.Contains(err.Error(), ErrCodeFSReadOnly) {
				t.Fatalf("%s: want %s error, got %v", tc.name, ErrCodeFSReadOnly, err)
			}
		})
	}

	// Result-returning ops.
	resCases := []struct {
		name string
		fn   func() (eval.Value, error)
	}{
		{"writeFileResult", func() (eval.Value, error) {
			return fsWriteFileResult(ctx, []eval.Value{&eval.StringValue{Value: "new.txt"}, &eval.StringValue{Value: "x"}})
		}},
		{"appendFileResult", func() (eval.Value, error) {
			return fsAppendFileResult(ctx, []eval.Value{&eval.StringValue{Value: "keep.txt"}, &eval.StringValue{Value: "x"}})
		}},
		{"writeFileBytesResult", func() (eval.Value, error) {
			return fsWriteFileBytesResult(ctx, []eval.Value{&eval.StringValue{Value: "new.bin"}, &eval.BytesValue{Value: []byte("x")}})
		}},
		{"removeFileResult", func() (eval.Value, error) {
			return fsRemoveFileResult(ctx, []eval.Value{&eval.StringValue{Value: "keep.txt"}})
		}},
		{"renameFileResult", func() (eval.Value, error) {
			return fsRenameFileResult(ctx, []eval.Value{&eval.StringValue{Value: "keep.txt"}, &eval.StringValue{Value: "moved.txt"}})
		}},
		{"mkdirAllResult", func() (eval.Value, error) {
			return fsMkdirAllResult(ctx, []eval.Value{&eval.StringValue{Value: "a/b"}})
		}},
		{"mkdirResult", func() (eval.Value, error) {
			return fsMkdirResult(ctx, []eval.Value{&eval.StringValue{Value: "d2"}})
		}},
		{"removeDirResult", func() (eval.Value, error) {
			return fsRemoveDirResult(ctx, []eval.Value{&eval.StringValue{Value: "empty"}})
		}},
	}
	for _, tc := range resCases {
		t.Run(tc.name, func(t *testing.T) {
			v, err := tc.fn()
			assertReadOnlyResultErr(t, tc.name, v, err, ErrCodeFSReadOnly)
		})
	}

	// Exported helpers used by tar/zip builtins.
	for _, tc := range []struct {
		name string
		fn   func() error
	}{
		{"FSCreate", func() error {
			f, err := ctx.FSCreate("tar.out")
			if f != nil {
				_ = f.Close()
			}
			return err
		}},
		{"FSWriteFile", func() error { return ctx.FSWriteFile("zip.out", []byte("data")) }},
		{"FSMkdirAll", func() error { return ctx.FSMkdirAll("extracted/dir") }},
		{"FSRemove", func() error { return ctx.FSRemove("keep.txt") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.fn()
			if err == nil || !strings.Contains(err.Error(), ErrCodeFSReadOnly) {
				t.Fatalf("%s: want %s error, got %v", tc.name, ErrCodeFSReadOnly, err)
			}
		})
	}

	// Verify filesystem is untouched.
	got, err := os.ReadFile(existing)
	if err != nil || string(got) != "original" {
		t.Fatalf("keep.txt modified: %q err=%v", string(got), err)
	}
	if _, err := os.Stat(emptyDir); err != nil {
		t.Fatalf("empty dir removed: %v", err)
	}
	for _, absent := range []string{"new.txt", "new.bin", "moved.txt", "d1", "d2", "a", "tar.out", "zip.out", "extracted"} {
		if _, err := os.Stat(filepath.Join(dir, absent)); !os.IsNotExist(err) {
			t.Fatalf("%s should not exist (err=%v)", absent, err)
		}
	}
}

func TestFSReadOnly_BeatsWriteSizeCap(t *testing.T) {
	dir := t.TempDir()
	ctx := newReadOnlyFSCtx(t, dir)
	ctx.Env.FSMaxBytes = 2

	_, err := fsWriteFile(ctx, []eval.Value{&eval.StringValue{Value: "big.txt"}, &eval.StringValue{Value: "way too big"}})
	if err == nil || !strings.Contains(err.Error(), ErrCodeFSReadOnly) {
		t.Fatalf("writeFile: want %s before E_FS_WRITE_TOO_LARGE, got %v", ErrCodeFSReadOnly, err)
	}
	v, err := fsWriteFileResult(ctx, []eval.Value{&eval.StringValue{Value: "big.txt"}, &eval.StringValue{Value: "way too big"}})
	assertReadOnlyResultErr(t, "writeFileResult", v, err, ErrCodeFSReadOnly)

	v, err = fsWriteFileBytesResult(ctx, []eval.Value{&eval.StringValue{Value: "big.bin"}, &eval.BytesValue{Value: []byte("way too big")}})
	assertReadOnlyResultErr(t, "writeFileBytesResult", v, err, ErrCodeFSReadOnly)
}

func TestFSReadOnly_UnsandboxedRefusesWrites(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "nope.txt")
	ctx := NewEffContext(nil)
	ctx.Grant(NewCapability("FS"))
	ctx.Env.FSReadOnly = true

	_, err := fsWriteFile(ctx, []eval.Value{&eval.StringValue{Value: target}, &eval.StringValue{Value: "nope"}})
	if err == nil || !strings.Contains(err.Error(), ErrCodeFSReadOnly) {
		t.Fatalf("unsandboxed writeFile: want %s, got %v", ErrCodeFSReadOnly, err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("unsandboxed write created file: %v", err)
	}
}

func TestFSReadOnly_PreservedByWithBudgetAndClone(t *testing.T) {
	ctx := NewEffContext(nil)
	ctx.Env.FSReadOnly = true

	ten := 10
	wb := ctx.WithBudget(NewBudgetContext(map[string]*int{"FS": &ten}))
	if !wb.FSReadOnly() {
		t.Fatal("WithBudget dropped FSReadOnly")
	}
	cl, ok := ctx.Clone().(*EffContext)
	if !ok || !cl.FSReadOnly() {
		t.Fatal("Clone dropped FSReadOnly")
	}
}
