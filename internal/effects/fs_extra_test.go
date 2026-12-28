package effects

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

func fsExtraSandboxCtx(t *testing.T) (*EffContext, string) {
	t.Helper()
	dir := t.TempDir()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	ctx := NewEffContext(nil)
	ctx.Env.Sandbox = dir
	ctx.Grant(NewCapability("FS"))
	t.Cleanup(func() { _ = ctx.CloseFSRoot() })
	return ctx, dir
}

func fsExtraHostCtx() *EffContext {
	ctx := NewEffContext(nil)
	ctx.Grant(NewCapability("FS"))
	return ctx
}

func fsExtraFoldStep(ctor string, v eval.Value) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/iter",
		TypeName:   "FoldStep",
		CtorName:   ctor,
		Fields:     []eval.Value{v},
	}
}

func TestFSExtraStat(t *testing.T) {
	ctx, dir := fsExtraSandboxCtx(t)
	filePath := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(filePath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(dir, "sub")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := Call(ctx, "FS", "stat", []eval.Value{&eval.StringValue{Value: "sample.txt"}})
	if err != nil {
		t.Fatalf("stat file error: %v", err)
	}
	rec := assertResultOk(t, res).(*eval.RecordValue)
	if got := rec.Fields["size"].(*eval.IntValue).Value; got != 5 {
		t.Errorf("size = %d, want 5", got)
	}
	if got := rec.Fields["modTimeMs"].(*eval.IntValue).Value; got <= 0 {
		t.Errorf("modTimeMs = %d, want > 0", got)
	}
	if got := rec.Fields["isDir"].(*eval.BoolValue).Value; got {
		t.Errorf("isDir = true, want false")
	}
	if got := rec.Fields["isRegular"].(*eval.BoolValue).Value; !got {
		t.Errorf("isRegular = false, want true")
	}
	if runtime.GOOS != "windows" {
		if got := rec.Fields["mode"].(*eval.IntValue).Value; got != 0o644 {
			t.Errorf("mode = %o, want 644", got)
		}
	}

	res, err = Call(ctx, "FS", "stat", []eval.Value{&eval.StringValue{Value: "sub"}})
	if err != nil {
		t.Fatalf("stat dir error: %v", err)
	}
	dirRec := assertResultOk(t, res).(*eval.RecordValue)
	if !dirRec.Fields["isDir"].(*eval.BoolValue).Value || dirRec.Fields["isRegular"].(*eval.BoolValue).Value {
		t.Errorf("dir flags unexpected: isDir=%v isRegular=%v", dirRec.Fields["isDir"], dirRec.Fields["isRegular"])
	}

	res, err = Call(ctx, "FS", "stat", []eval.Value{&eval.StringValue{Value: "missing.txt"}})
	if err != nil {
		t.Fatalf("stat missing must return Err: %v", err)
	}
	assertResultErrContains(t, res, "cannot stat path")

	res, err = Call(ctx, "FS", "stat", []eval.Value{&eval.StringValue{Value: "../escape.txt"}})
	if err != nil {
		t.Fatalf("stat escape must return Err: %v", err)
	}
	assertResultErrContains(t, res, "escapes sandbox")
}

func TestFSExtraCopyFile(t *testing.T) {
	ctx, dir := fsExtraSandboxCtx(t)
	ctx.Env.DenyWrite = []string{"protected.txt"}
	payload := append([]byte{0x00, 0xff}, bytes.Repeat([]byte("ailang"), 8000)...)
	if err := os.WriteFile(filepath.Join(dir, "src.bin"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "adir"), 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := Call(ctx, "FS", "copyFile", []eval.Value{
		&eval.StringValue{Value: "src.bin"},
		&eval.StringValue{Value: "dst.bin"},
	})
	if err != nil {
		t.Fatalf("copyFile error: %v", err)
	}
	if got := assertResultOk(t, res).(*eval.IntValue).Value; got != len(payload) {
		t.Errorf("bytes copied = %d, want %d", got, len(payload))
	}
	got, err := os.ReadFile(filepath.Join(dir, "dst.bin"))
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("copied content mismatch: err=%v len=%d", err, len(got))
	}

	// Same file refused without truncating.
	res, err = Call(ctx, "FS", "copyFile", []eval.Value{
		&eval.StringValue{Value: "src.bin"},
		&eval.StringValue{Value: "./src.bin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "same file")
	if st, _ := os.Stat(filepath.Join(dir, "src.bin")); st.Size() != int64(len(payload)) {
		t.Errorf("src.bin was truncated on same-file copy: size=%d", st.Size())
	}

	// Directory refused.
	res, err = Call(ctx, "FS", "copyFile", []eval.Value{
		&eval.StringValue{Value: "adir"},
		&eval.StringValue{Value: "out"},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "directory")

	// Protected dst refused.
	res, err = Call(ctx, "FS", "copyFile", []eval.Value{
		&eval.StringValue{Value: "src.bin"},
		&eval.StringValue{Value: "protected.txt"},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "E_FS_PROTECTED")

	// Escape refused on both sides.
	res, err = Call(ctx, "FS", "copyFile", []eval.Value{
		&eval.StringValue{Value: "../nope"},
		&eval.StringValue{Value: "x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "escapes sandbox")

	res, err = Call(ctx, "FS", "copyFile", []eval.Value{
		&eval.StringValue{Value: "src.bin"},
		&eval.StringValue{Value: "../out"},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "escapes sandbox")

	// FSMaxBytes enforced.
	ctx.Env.FSMaxBytes = 100
	res, err = Call(ctx, "FS", "copyFile", []eval.Value{
		&eval.StringValue{Value: "src.bin"},
		&eval.StringValue{Value: "too_big.bin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "E_FS_FILE_TOO_LARGE")
}

func TestFSExtraGlob(t *testing.T) {
	ctx, dir := fsExtraSandboxCtx(t)
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"b.txt", "a.txt", "sub/z.log", "sub/a1.log", "sub/a2.log"} {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Symlink pointing outside sandbox.
	_ = os.Symlink(outside, filepath.Join(dir, "esc_dir"))

	listStrings := func(v eval.Value) []string {
		t.Helper()
		lv := assertResultOk(t, v).(*eval.ListValue)
		out := make([]string, len(lv.Elements))
		for i, el := range lv.Elements {
			out[i] = el.(*eval.StringValue).Value
		}
		return out
	}

	// Relative sorted match.
	res, err := Call(ctx, "FS", "glob", []eval.Value{&eval.StringValue{Value: "*.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := listStrings(res); !slices.Equal(got, []string{"a.txt", "b.txt"}) {
		t.Errorf("glob *.txt = %v, want [a.txt b.txt]", got)
	}

	// Subdir wildcard.
	res, err = Call(ctx, "FS", "glob", []eval.Value{&eval.StringValue{Value: "sub/a?.log"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := listStrings(res); !slices.Equal(got, []string{"sub/a1.log", "sub/a2.log"}) {
		t.Errorf("glob sub/a?.log = %v, want [sub/a1.log sub/a2.log]", got)
	}

	// Absolute pattern inside sandbox preserves absolute prefix.
	res, err = Call(ctx, "FS", "glob", []eval.Value{&eval.StringValue{Value: filepath.Join(dir, "*.txt")}})
	if err != nil {
		t.Fatal(err)
	}
	wantAbs := []string{filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")}
	if got := listStrings(res); !slices.Equal(got, wantAbs) {
		t.Errorf("glob abs = %v, want %v", got, wantAbs)
	}

	// Symlink escape as a literal component fails closed with Err.
	res, err = Call(ctx, "FS", "glob", []eval.Value{&eval.StringValue{Value: "esc_dir/*.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "escapes sandbox")

	// Symlink escape encountered via wildcard is skipped without leaking outside files.
	res, err = Call(ctx, "FS", "glob", []eval.Value{&eval.StringValue{Value: "*/*.log"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := listStrings(res); !slices.Equal(got, []string{"sub/a1.log", "sub/a2.log", "sub/z.log"}) {
		t.Errorf("glob */*.log = %v, want [sub/a1.log sub/a2.log sub/z.log]", got)
	}

	// Direct escape returns Err.
	for _, pat := range []string{"../*", filepath.Join(outside, "*.txt")} {
		res, err = Call(ctx, "FS", "glob", []eval.Value{&eval.StringValue{Value: pat}})
		if err != nil {
			t.Fatal(err)
		}
		assertResultErrContains(t, res, "escapes sandbox")
	}

	// Malformed pattern returns Err.
	res, err = Call(ctx, "FS", "glob", []eval.Value{&eval.StringValue{Value: "["}})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "invalid glob pattern")

	// Empty pattern returns Ok([]).
	res, err = Call(ctx, "FS", "glob", []eval.Value{&eval.StringValue{Value: ""}})
	if err != nil {
		t.Fatal(err)
	}
	if got := listStrings(res); len(got) != 0 {
		t.Errorf("glob empty = %v, want []", got)
	}

	// Unsandboxed glob.
	hostCtx := fsExtraHostCtx()
	res, err = Call(hostCtx, "FS", "glob", []eval.Value{&eval.StringValue{Value: filepath.Join(outside, "*.txt")}})
	if err != nil {
		t.Fatal(err)
	}
	if got := listStrings(res); !slices.Equal(got, []string{outsideFile}) {
		t.Errorf("unsandboxed glob = %v, want [%s]", got, outsideFile)
	}
}

func TestFSExtraTempDirAndCreateTemp(t *testing.T) {
	hostCtx := fsExtraHostCtx()
	td, err := Call(hostCtx, "FS", "tempDir", []eval.Value{&eval.UnitValue{}})
	if err != nil {
		t.Fatalf("host tempDir error: %v", err)
	}
	if got := td.(*eval.StringValue).Value; got != os.TempDir() {
		t.Errorf("host tempDir = %q, want %q", got, os.TempDir())
	}

	ctx, dir := fsExtraSandboxCtx(t)
	ctx.Env.DenyWrite = []string{"denied-*.tmp"}
	td, err = Call(ctx, "FS", "tempDir", []eval.Value{&eval.UnitValue{}})
	if err != nil {
		t.Fatalf("sandbox tempDir error: %v", err)
	}
	if got := td.(*eval.StringValue).Value; got != dir {
		t.Errorf("sandbox tempDir = %q, want %q", got, dir)
	}

	// Empty dir defaults to sandbox root; wildcard replaced.
	res1, err := Call(ctx, "FS", "createTemp", []eval.Value{
		&eval.StringValue{Value: ""},
		&eval.StringValue{Value: "job-*.tmp"},
	})
	if err != nil {
		t.Fatal(err)
	}
	p1 := assertResultOk(t, res1).(*eval.StringValue).Value
	if !strings.HasPrefix(p1, dir+string(filepath.Separator)+"job-") || !strings.HasSuffix(p1, ".tmp") {
		t.Errorf("unexpected temp path %q", p1)
	}
	if info, err := os.Stat(p1); err != nil {
		t.Errorf("temp file stat err=%v", err)
	} else if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("temp file mode=%o, want 0600", info.Mode().Perm())
	}

	// Prefix without '*' appends random suffix and yields unique name.
	res2, err := Call(ctx, "FS", "createTemp", []eval.Value{
		&eval.StringValue{Value: ""},
		&eval.StringValue{Value: "plain-"},
	})
	if err != nil {
		t.Fatal(err)
	}
	p2 := assertResultOk(t, res2).(*eval.StringValue).Value
	if p1 == p2 || !strings.HasPrefix(filepath.Base(p2), "plain-") {
		t.Errorf("unexpected second temp path %q", p2)
	}

	// Bad prefix refused.
	for _, bad := range []string{"a/b", `a\b`, "..x"} {
		res, err := Call(ctx, "FS", "createTemp", []eval.Value{
			&eval.StringValue{Value: ""},
			&eval.StringValue{Value: bad},
		})
		if err != nil {
			t.Fatal(err)
		}
		assertResultErrContains(t, res, "invalid temp prefix")
	}

	// Deny-write honored.
	res, err := Call(ctx, "FS", "createTemp", []eval.Value{
		&eval.StringValue{Value: ""},
		&eval.StringValue{Value: "denied-*.tmp"},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "E_FS_PROTECTED")

	// Escape dir refused.
	res, err = Call(ctx, "FS", "createTemp", []eval.Value{
		&eval.StringValue{Value: "/etc"},
		&eval.StringValue{Value: "x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "escapes sandbox")
}

func TestFSExtraFoldLinesStep(t *testing.T) {
	ctx, dir := fsExtraSandboxCtx(t)
	longLine := strings.Repeat("L", 80*1024) // > 64 KiB bufio.Scanner default limit
	content := "alpha\r\nbeta\n\n" + longLine + "\ngamma\xff"
	if err := os.WriteFile(filepath.Join(dir, "lines.txt"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "empty.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	var seen []string
	ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
		n := args[0].(*eval.IntValue).Value
		line := args[1].(*eval.StringValue).Value
		seen = append(seen, line)
		return fsExtraFoldStep("Continue", &eval.IntValue{Value: n + 1}), nil
	}
	fn := &eval.BuiltinFunction{Name: "step"}

	res, err := Call(ctx, "FS", "foldLinesStep", []eval.Value{
		&eval.StringValue{Value: "lines.txt"},
		&eval.IntValue{Value: 0},
		fn,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := assertResultOk(t, res).(*eval.IntValue).Value; got != 5 {
		t.Errorf("line count = %d, want 5", got)
	}
	if seen[0] != "alpha" || seen[1] != "beta" || seen[2] != "" || seen[3] != longLine || seen[4] != "gamma\uFFFD" {
		t.Errorf("unexpected lines: [0]=%q [1]=%q [2]=%q len[3]=%d [4]=%q", seen[0], seen[1], seen[2], len(seen[3]), seen[4])
	}

	// Early Stop.
	calls := 0
	ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
		calls++
		n := args[0].(*eval.IntValue).Value + 1
		if n == 2 {
			return fsExtraFoldStep("Stop", &eval.IntValue{Value: n}), nil
		}
		return fsExtraFoldStep("Continue", &eval.IntValue{Value: n}), nil
	}
	res, err = Call(ctx, "FS", "foldLinesStep", []eval.Value{
		&eval.StringValue{Value: "lines.txt"},
		&eval.IntValue{Value: 0},
		fn,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := assertResultOk(t, res).(*eval.IntValue).Value; got != 2 || calls != 2 {
		t.Errorf("Stop returned %d with %d calls, want 2 and 2", got, calls)
	}

	// Empty file => 0 calls.
	calls = 0
	res, err = Call(ctx, "FS", "foldLinesStep", []eval.Value{
		&eval.StringValue{Value: "empty.txt"},
		&eval.IntValue{Value: 42},
		fn,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := assertResultOk(t, res).(*eval.IntValue).Value; got != 42 || calls != 0 {
		t.Errorf("empty file returned %d with %d calls, want 42 and 0", got, calls)
	}

	// Handler error & bad FoldStep.
	ctx.FnCallerN = func(_ eval.Value, _ []eval.Value) (eval.Value, error) {
		return nil, fmt.Errorf("boom")
	}
	res, err = Call(ctx, "FS", "foldLinesStep", []eval.Value{
		&eval.StringValue{Value: "lines.txt"},
		&eval.IntValue{Value: 0},
		fn,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "boom")

	ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
		return fsExtraFoldStep("Bogus", args[0]), nil
	}
	res, err = Call(ctx, "FS", "foldLinesStep", []eval.Value{
		&eval.StringValue{Value: "lines.txt"},
		&eval.IntValue{Value: 0},
		fn,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "unknown FoldStep")

	// Missing & escape return Err.
	res, err = Call(ctx, "FS", "foldLinesStep", []eval.Value{
		&eval.StringValue{Value: "../escape"},
		&eval.IntValue{Value: 0},
		fn,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "escapes sandbox")

	// Nil FnCallerN returns Go error.
	ctx.FnCallerN = nil
	if _, err := Call(ctx, "FS", "foldLinesStep", []eval.Value{
		&eval.StringValue{Value: "lines.txt"},
		&eval.IntValue{Value: 0},
		fn,
	}); err == nil || !strings.Contains(err.Error(), "FnCallerN") {
		t.Errorf("want FnCallerN error, got %v", err)
	}
}

func TestFSExtraFoldChunksStep(t *testing.T) {
	ctx, dir := fsExtraSandboxCtx(t)
	data := []byte("0123456789abc") // 13 bytes -> chunks of 4, 4, 4, 1
	if err := os.WriteFile(filepath.Join(dir, "data.bin"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	fn := &eval.BuiltinFunction{Name: "step"}

	var chunks [][]byte
	ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
		n := args[0].(*eval.IntValue).Value
		c := args[1].(*eval.BytesValue).Value
		chunks = append(chunks, c)
		return fsExtraFoldStep("Continue", &eval.IntValue{Value: n + len(c)}), nil
	}
	res, err := Call(ctx, "FS", "foldChunksStep", []eval.Value{
		&eval.StringValue{Value: "data.bin"},
		&eval.IntValue{Value: 4},
		&eval.IntValue{Value: 0},
		fn,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := assertResultOk(t, res).(*eval.IntValue).Value; got != len(data) {
		t.Errorf("total bytes = %d, want %d", got, len(data))
	}
	if len(chunks) != 4 || string(chunks[0]) != "0123" || string(chunks[1]) != "4567" || string(chunks[2]) != "89ab" || string(chunks[3]) != "c" {
		t.Errorf("unexpected chunks: %q", chunks)
	}

	// Early Stop after 2 chunks.
	calls := 0
	ctx.FnCallerN = func(_ eval.Value, args []eval.Value) (eval.Value, error) {
		calls++
		n := args[0].(*eval.IntValue).Value + len(args[1].(*eval.BytesValue).Value)
		if calls == 2 {
			return fsExtraFoldStep("Stop", &eval.IntValue{Value: n}), nil
		}
		return fsExtraFoldStep("Continue", &eval.IntValue{Value: n}), nil
	}
	res, err = Call(ctx, "FS", "foldChunksStep", []eval.Value{
		&eval.StringValue{Value: "data.bin"},
		&eval.IntValue{Value: 4},
		&eval.IntValue{Value: 0},
		fn,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := assertResultOk(t, res).(*eval.IntValue).Value; got != 8 || calls != 2 {
		t.Errorf("Stop returned %d with %d calls, want 8 and 2", got, calls)
	}

	// Invalid chunkSize returns Err.
	for _, bad := range []int{0, -5, fsMaxChunkSize + 1} {
		res, err = Call(ctx, "FS", "foldChunksStep", []eval.Value{
			&eval.StringValue{Value: "data.bin"},
			&eval.IntValue{Value: bad},
			&eval.IntValue{Value: 0},
			fn,
		})
		if err != nil {
			t.Fatal(err)
		}
		assertResultErrContains(t, res, "chunkSize")
	}

	// Escape returns Err.
	res, err = Call(ctx, "FS", "foldChunksStep", []eval.Value{
		&eval.StringValue{Value: "../escape"},
		&eval.IntValue{Value: 4},
		&eval.IntValue{Value: 0},
		fn,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertResultErrContains(t, res, "escapes sandbox")
}

func TestFSExtraRequireFSCapability(t *testing.T) {
	ctx := NewEffContext(nil) // no FS capability
	fn := &eval.BuiltinFunction{Name: "step"}
	cases := []struct {
		op   string
		args []eval.Value
	}{
		{"stat", []eval.Value{&eval.StringValue{Value: "a"}}},
		{"copyFile", []eval.Value{&eval.StringValue{Value: "a"}, &eval.StringValue{Value: "b"}}},
		{"glob", []eval.Value{&eval.StringValue{Value: "*.txt"}}},
		{"tempDir", []eval.Value{&eval.UnitValue{}}},
		{"createTemp", []eval.Value{&eval.StringValue{Value: ""}, &eval.StringValue{Value: "p"}}},
		{"foldLinesStep", []eval.Value{&eval.StringValue{Value: "a"}, &eval.IntValue{Value: 0}, fn}},
		{"foldChunksStep", []eval.Value{&eval.StringValue{Value: "a"}, &eval.IntValue{Value: 4}, &eval.IntValue{Value: 0}, fn}},
	}
	for _, tc := range cases {
		_, err := Call(ctx, "FS", tc.op, tc.args)
		capErr, ok := err.(*CapabilityError)
		if !ok || capErr.Effect != "FS" {
			t.Errorf("%s without FS cap: got %T %v, want *CapabilityError{FS}", tc.op, err, err)
		}
	}
}
