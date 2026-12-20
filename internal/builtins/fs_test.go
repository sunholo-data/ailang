package builtins

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

// ============================================================================
// _fs_readFileBytes tests
// ============================================================================

func TestFSReadFileBytes_BinaryContent(t *testing.T) {
	dir := t.TempDir()
	binaryData := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A} // PNG header
	path := filepath.Join(dir, "image.png")
	if err := os.WriteFile(path, binaryData, 0644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	ctx := makeTestCtx(t)
	args := []eval.Value{&eval.StringValue{Value: path}}

	impl := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "readFileBytes", args)
	}

	result, err := impl(ctx, args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	inner := assertOk(t, result)
	sv, ok := inner.(*eval.StringValue)
	if !ok {
		t.Fatalf("expected StringValue, got %T", inner)
	}

	// Verify base64 encoding
	expected := base64.StdEncoding.EncodeToString(binaryData)
	if sv.Value != expected {
		t.Fatalf("expected base64 %q, got %q", expected, sv.Value)
	}

	// Verify roundtrip
	decoded, err := base64.StdEncoding.DecodeString(sv.Value)
	if err != nil {
		t.Fatalf("failed to decode base64: %v", err)
	}
	if string(decoded) != string(binaryData) {
		t.Fatalf("roundtrip failed: got %v, want %v", decoded, binaryData)
	}
}

func TestFSReadFileBytes_TextContent(t *testing.T) {
	dir := t.TempDir()
	textData := []byte("Hello, World!")
	path := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(path, textData, 0644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	ctx := makeTestCtx(t)
	args := []eval.Value{&eval.StringValue{Value: path}}

	impl := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "readFileBytes", args)
	}

	result, err := impl(ctx, args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	inner := assertOk(t, result)
	sv, ok := inner.(*eval.StringValue)
	if !ok {
		t.Fatalf("expected StringValue, got %T", inner)
	}

	expected := base64.StdEncoding.EncodeToString(textData)
	if sv.Value != expected {
		t.Fatalf("expected base64 %q, got %q", expected, sv.Value)
	}
}

func TestFSReadFileBytes_MissingFile(t *testing.T) {
	ctx := makeTestCtx(t)
	args := []eval.Value{&eval.StringValue{Value: "/nonexistent/file.bin"}}

	impl := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "readFileBytes", args)
	}

	result, err := impl(ctx, args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	assertErr(t, result, "cannot read file")
}

func TestFSReadFileBytes_Sandbox(t *testing.T) {
	dir := t.TempDir()
	data := []byte{0xDE, 0xAD, 0xBE, 0xEF}
	if err := os.WriteFile(filepath.Join(dir, "data.bin"), data, 0644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	ctx := makeTestCtx(t)
	ctx.Env.Sandbox = dir
	t.Cleanup(func() { _ = ctx.CloseFSRoot() }) // the root handle pins the dir on Windows

	// Use relative path — sandbox should resolve it
	args := []eval.Value{&eval.StringValue{Value: "data.bin"}}

	impl := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "readFileBytes", args)
	}

	result, err := impl(ctx, args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	inner := assertOk(t, result)
	sv, ok := inner.(*eval.StringValue)
	if !ok {
		t.Fatalf("expected StringValue, got %T", inner)
	}

	expected := base64.StdEncoding.EncodeToString(data)
	if sv.Value != expected {
		t.Fatalf("expected base64 %q, got %q", expected, sv.Value)
	}
}

func TestFSReadFileBytes_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "empty.bin")
	if err := os.WriteFile(path, []byte{}, 0644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	ctx := makeTestCtx(t)
	args := []eval.Value{&eval.StringValue{Value: path}}

	impl := func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
		return effects.Call(ctx, "FS", "readFileBytes", args)
	}

	result, err := impl(ctx, args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	inner := assertOk(t, result)
	sv, ok := inner.(*eval.StringValue)
	if !ok {
		t.Fatalf("expected StringValue, got %T", inner)
	}

	// Empty file should return empty base64 string
	if sv.Value != "" {
		t.Fatalf("expected empty string for empty file, got %q", sv.Value)
	}
}

// ============================================================================
// _fs_readFile / _fs_readFileResult UTF-8 normalization regression tests
// ============================================================================

func TestFSReadFile_InvalidUTF8ConsistentBuiltins(t *testing.T) {
	dir := t.TempDir()
	latin1Path := filepath.Join(dir, "latin1.txt")
	if err := os.WriteFile(latin1Path, []byte{0x41, 0xB0, 0x42, 0x0A}, 0o644); err != nil {
		t.Fatalf("write latin1.txt: %v", err)
	}

	ctx := makeTestCtx(t)

	readFileSpec, ok := GetSpec("_fs_readFile")
	if !ok {
		t.Fatal("_fs_readFile builtin not registered")
	}
	findSpec, ok := GetSpec("_str_find")
	if !ok {
		t.Fatal("_str_find builtin not registered")
	}
	charsSpec, ok := GetSpec("_str_chars")
	if !ok {
		t.Fatal("_str_chars builtin not registered")
	}
	charCodeSpec, ok := GetSpec("_str_charCode")
	if !ok {
		t.Fatal("_str_charCode builtin not registered")
	}
	upperSpec, ok := GetSpec("_str_upper")
	if !ok {
		t.Fatal("_str_upper builtin not registered")
	}
	fromStrSpec, ok := GetSpec("_bytes_from_string")
	if !ok {
		t.Fatal("_bytes_from_string builtin not registered")
	}

	sVal, err := readFileSpec.Impl(ctx, []eval.Value{&eval.StringValue{Value: latin1Path}})
	if err != nil {
		t.Fatalf("_fs_readFile failed: %v", err)
	}

	// contains(s, "\u{fffd}") -> find(s, "\uFFFD") >= 0
	idxVal, err := findSpec.Impl(ctx, []eval.Value{sVal, &eval.StringValue{Value: "\uFFFD"}})
	if err != nil {
		t.Fatalf("_str_find failed: %v", err)
	}
	if idx := idxVal.(*eval.IntValue).Value; idx < 0 {
		t.Errorf("contains(s, U+FFFD) = false (find=%d), want true", idx)
	}

	// map(charCode, chars(s)) == [65, 65533, 66, 10]
	charsVal, err := charsSpec.Impl(ctx, []eval.Value{sVal})
	if err != nil {
		t.Fatalf("_str_chars failed: %v", err)
	}
	elems := charsVal.(*eval.ListValue).Elements
	wantCodes := []int{65, 65533, 66, 10}
	if len(elems) != len(wantCodes) {
		t.Fatalf("len(chars(s)) = %d, want %d", len(elems), len(wantCodes))
	}
	for i, ch := range elems {
		codeVal, err := charCodeSpec.Impl(ctx, []eval.Value{ch})
		if err != nil {
			t.Fatalf("_str_charCode[%d] failed: %v", i, err)
		}
		if got := codeVal.(*eval.IntValue).Value; got != wantCodes[i] {
			t.Errorf("charCode(chars(s)[%d]) = %d, want %d", i, got, wantCodes[i])
		}
	}

	// toUpper(s) agrees with s and contains U+FFFD
	upperVal, err := upperSpec.Impl(ctx, []eval.Value{sVal})
	if err != nil {
		t.Fatalf("_str_upper failed: %v", err)
	}
	if upperVal.(*eval.StringValue).Value != sVal.(*eval.StringValue).Value {
		t.Errorf("toUpper(s) = %q, want %q", upperVal.(*eval.StringValue).Value, sVal.(*eval.StringValue).Value)
	}
	upperIdxVal, err := findSpec.Impl(ctx, []eval.Value{upperVal, &eval.StringValue{Value: "\uFFFD"}})
	if err != nil {
		t.Fatalf("_str_find(toUpper(s)) failed: %v", err)
	}
	if idx := upperIdxVal.(*eval.IntValue).Value; idx < 0 {
		t.Errorf("contains(toUpper(s), U+FFFD) = false (find=%d), want true", idx)
	}

	// fromString(s) returns the normalized UTF-8 bytes of "A\uFFFDB\n", not raw 0xB0
	bytesVal, err := fromStrSpec.Impl(ctx, []eval.Value{sVal})
	if err != nil {
		t.Fatalf("_bytes_from_string failed: %v", err)
	}
	wantBytes := []byte("A\uFFFDB\n")
	if got := bytesVal.(*eval.BytesValue).Value; !bytes.Equal(got, wantBytes) {
		t.Errorf("fromString(s) = %x, want %x", got, wantBytes)
	}

	// Valid UTF-8 file is completely unchanged
	validPath := filepath.Join(dir, "utf8.txt")
	validContent := "héllo 🌍\n"
	if err := os.WriteFile(validPath, []byte(validContent), 0o644); err != nil {
		t.Fatalf("write utf8.txt: %v", err)
	}
	validVal, err := readFileSpec.Impl(ctx, []eval.Value{&eval.StringValue{Value: validPath}})
	if err != nil {
		t.Fatalf("_fs_readFile(utf8.txt) failed: %v", err)
	}
	if got := validVal.(*eval.StringValue).Value; got != validContent {
		t.Errorf("readFile(utf8.txt) = %q, want %q", got, validContent)
	}
}
