package builtins

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

// ============================================================================
// helpers
// ============================================================================

// buildTestZipB64 constructs a deterministic base64-encoded ZIP in memory.
func buildTestZipB64(t *testing.T, entries [][2]string) string {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, pair := range entries {
		ew, err := w.Create(pair[0])
		if err != nil {
			t.Fatalf("create entry %s: %v", pair[0], err)
		}
		if _, err := ew.Write([]byte(pair[1])); err != nil {
			t.Fatalf("write entry %s: %v", pair[0], err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// pureFoldCtx creates an EffContext with NO capabilities (no FS) and FnCallerN wired.
func pureFoldCtx() *effects.EffContext {
	ctx := effects.NewEffContext(nil)
	ctx.FnCallerN = func(fn eval.Value, args []eval.Value) (eval.Value, error) {
		goFn, ok := fn.(*eval.BuiltinFunction)
		if !ok {
			return nil, fmt.Errorf("test FnCallerN: expected BuiltinFunction, got %T", fn)
		}
		return goFn.Fn(args)
	}
	return ctx
}

func collectTextHandler() *eval.BuiltinFunction {
	return &eval.BuiltinFunction{
		Name: "collect_text",
		Fn: func(args []eval.Value) (eval.Value, error) {
			acc := args[0].(*eval.ListValue)
			node := args[1]
			var buf strings.Builder
			collectText(node, &buf)
			newElems := make([]eval.Value, len(acc.Elements)+1)
			copy(newElems, acc.Elements)
			newElems[len(acc.Elements)] = &eval.StringValue{Value: buf.String()}
			return &eval.ListValue{Elements: newElems}, nil
		},
	}
}

func makeFoldStep(ctor string, val eval.Value) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/iter",
		TypeName:   "FoldStep",
		CtorName:   ctor,
		Fields:     []eval.Value{val},
	}
}

// ============================================================================
// Registration & Purity
// ============================================================================

func TestZipReadMemory_RegisteredPure(t *testing.T) {
	wantArgs := map[string]int{
		"_zip_listEntriesBytes":     1,
		"_zip_readEntryFrom":        2,
		"_zip_readEntryBytesFrom":   2,
		"_zip_xml_scanFoldFrom":     5,
		"_zip_xml_scanFoldStepFrom": 5,
	}
	for name, arity := range wantArgs {
		spec, ok := GetSpec(name)
		if !ok {
			t.Fatalf("%s is not registered", name)
		}
		if !spec.IsPure {
			t.Errorf("%s: IsPure = false, want true", name)
		}
		if spec.Effect != "" {
			t.Errorf("%s: Effect = %q, want \"\"", name, spec.Effect)
		}
		if spec.NumArgs != arity {
			t.Errorf("%s: NumArgs = %d, want %d", name, spec.NumArgs, arity)
		}
		if sig := spec.Type().String(); strings.Contains(sig, "FS") {
			t.Errorf("%s: signature %q must not mention FS", name, sig)
		}
	}

	// Control: FS siblings must remain impure with Effect: "FS".
	for _, name := range []string{"_zip_listEntries", "_zip_readEntry", "_zip_readEntryBytes", "_zip_xml_scanFold", "_zip_xml_scanFoldStep"} {
		spec, ok := GetSpec(name)
		if !ok {
			t.Fatalf("control %s is not registered", name)
		}
		if spec.IsPure || spec.Effect != "FS" {
			t.Errorf("control %s: IsPure=%v Effect=%q, want false/\"FS\"", name, spec.IsPure, spec.Effect)
		}
	}
}

// ============================================================================
// _zip_listEntriesBytes
// ============================================================================

func TestZipListEntriesBytes_HappyPath(t *testing.T) {
	b64 := buildTestZipB64(t, [][2]string{
		{"hello.txt", "Hello, World!"},
		{"data/config.xml", "<config/>"},
	})

	// nil EffContext verifies purity.
	res, err := zipListEntriesBytesImpl(nil, []eval.Value{&eval.StringValue{Value: b64}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	inner := assertOk(t, res)
	list, ok := inner.(*eval.ListValue)
	if !ok {
		t.Fatalf("expected ListValue, got %T", inner)
	}
	if len(list.Elements) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(list.Elements))
	}
	if got := list.Elements[0].(*eval.StringValue).Value; got != "hello.txt" {
		t.Errorf("entry 0 = %q, want %q", got, "hello.txt")
	}
	if got := list.Elements[1].(*eval.StringValue).Value; got != "data/config.xml" {
		t.Errorf("entry 1 = %q, want %q", got, "data/config.xml")
	}
}

func TestZipListEntriesBytes_EmptyZip(t *testing.T) {
	b64 := buildTestZipB64(t, nil)
	res, err := zipListEntriesBytesImpl(nil, []eval.Value{&eval.StringValue{Value: b64}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	list := assertOk(t, res).(*eval.ListValue)
	if len(list.Elements) != 0 {
		t.Fatalf("expected 0 entries, got %d", len(list.Elements))
	}
}

func TestZipListEntriesBytes_Errors(t *testing.T) {
	// Invalid base64
	res, err := zipListEntriesBytesImpl(nil, []eval.Value{&eval.StringValue{Value: "!!!not-base64!!!"}})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	assertErr(t, res, "invalid base64")

	// Valid base64 but corrupt ZIP
	corrupt := base64.StdEncoding.EncodeToString([]byte("definitely not a zip"))
	res, err = zipListEntriesBytesImpl(nil, []eval.Value{&eval.StringValue{Value: corrupt}})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	assertErr(t, res, "cannot open ZIP")

	// Oversized decoded archive
	saved := zipMaxArchiveContentSize
	zipMaxArchiveContentSize = 16
	defer func() { zipMaxArchiveContentSize = saved }()
	b64 := buildTestZipB64(t, [][2]string{{"a.txt", "hello world"}})
	res, err = zipListEntriesBytesImpl(nil, []eval.Value{&eval.StringValue{Value: b64}})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	assertErr(t, res, "archive too large")
}

func TestZipListEntriesBytes_TooManyEntries(t *testing.T) {
	pairs := make([][2]string, zipMaxEntries+1)
	for i := range pairs {
		pairs[i] = [2]string{fmt.Sprintf("f%d.txt", i), ""}
	}
	b64 := buildTestZipB64(t, pairs)
	res, err := zipListEntriesBytesImpl(nil, []eval.Value{&eval.StringValue{Value: b64}})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	assertErr(t, res, "too many entries")
}

// ============================================================================
// _zip_readEntryFrom
// ============================================================================

func TestZipReadEntryFrom_HappyPathAndErrors(t *testing.T) {
	xmlDoc := `<?xml version="1.0"?><w:document><w:body><w:p>Hello</w:p></w:body></w:document>`
	b64 := buildTestZipB64(t, [][2]string{
		{"word/document.xml", xmlDoc},
		{"hello.txt", "hi"},
	})

	res, err := zipReadEntryFromImpl(nil, []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "word/document.xml"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := assertOk(t, res).(*eval.StringValue).Value; got != xmlDoc {
		t.Fatalf("got %q, want %q", got, xmlDoc)
	}

	// Missing entry
	res, err = zipReadEntryFromImpl(nil, []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "missing.xml"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertErr(t, res, "entry not found")

	// Path traversal rejected even before opening archive
	res, err = zipReadEntryFromImpl(nil, []eval.Value{
		&eval.StringValue{Value: "!!!invalid!!!"},
		&eval.StringValue{Value: "../../etc/passwd"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertErr(t, res, "path traversal rejected")

	// Invalid base64
	res, err = zipReadEntryFromImpl(nil, []eval.Value{
		&eval.StringValue{Value: "!!!invalid!!!"},
		&eval.StringValue{Value: "hello.txt"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertErr(t, res, "invalid base64")

	// Corrupt ZIP
	corrupt := base64.StdEncoding.EncodeToString([]byte("not a zip"))
	res, err = zipReadEntryFromImpl(nil, []eval.Value{
		&eval.StringValue{Value: corrupt},
		&eval.StringValue{Value: "hello.txt"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertErr(t, res, "cannot open ZIP")

	// Oversized decoded archive
	saved := zipMaxArchiveContentSize
	zipMaxArchiveContentSize = 16
	defer func() { zipMaxArchiveContentSize = saved }()
	res, err = zipReadEntryFromImpl(nil, []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "hello.txt"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertErr(t, res, "archive too large")
}

// ============================================================================
// _zip_readEntryBytesFrom (including nested zip-in-zip chaining)
// ============================================================================

func TestZipReadEntryBytesFrom_BinaryAndNestedZip(t *testing.T) {
	rawBin := []byte{0x89, 0x50, 0x4E, 0x47, 0x00, 0xFF, 0xFE}
	innerZipB64 := buildTestZipB64(t, [][2]string{
		{"word/document.xml", "<w:document><w:t>Nested</w:t></w:document>"},
		{"word/media/img.bin", string(rawBin)},
	})
	innerZipRaw, err := base64.StdEncoding.DecodeString(innerZipB64)
	if err != nil {
		t.Fatalf("decode inner zip: %v", err)
	}
	outerZipB64 := buildTestZipB64(t, [][2]string{
		{"docs/report.docx", string(innerZipRaw)},
	})

	// Extract nested archive purely
	res, err := zipReadEntryBytesFromImpl(nil, []eval.Value{
		&eval.StringValue{Value: outerZipB64},
		&eval.StringValue{Value: "docs/report.docx"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	extractedB64 := assertOk(t, res).(*eval.StringValue).Value

	// Read binary entry from nested archive purely
	res, err = zipReadEntryBytesFromImpl(nil, []eval.Value{
		&eval.StringValue{Value: extractedB64},
		&eval.StringValue{Value: "word/media/img.bin"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	gotBin, err := base64.StdEncoding.DecodeString(assertOk(t, res).(*eval.StringValue).Value)
	if err != nil {
		t.Fatalf("decode extracted binary: %v", err)
	}
	if !bytes.Equal(gotBin, rawBin) {
		t.Fatalf("binary mismatch: got %x, want %x", gotBin, rawBin)
	}

	// Missing entry, path traversal, invalid base64, corrupt zip
	res, _ = zipReadEntryBytesFromImpl(nil, []eval.Value{
		&eval.StringValue{Value: outerZipB64},
		&eval.StringValue{Value: "nope.docx"},
	})
	assertErr(t, res, "entry not found")

	res, _ = zipReadEntryBytesFromImpl(nil, []eval.Value{
		&eval.StringValue{Value: outerZipB64},
		&eval.StringValue{Value: "../secret.bin"},
	})
	assertErr(t, res, "path traversal rejected")

	res, _ = zipReadEntryBytesFromImpl(nil, []eval.Value{
		&eval.StringValue{Value: "!!!invalid!!!"},
		&eval.StringValue{Value: "docs/report.docx"},
	})
	assertErr(t, res, "invalid base64")

	corrupt := base64.StdEncoding.EncodeToString([]byte("corrupt"))
	res, _ = zipReadEntryBytesFromImpl(nil, []eval.Value{
		&eval.StringValue{Value: corrupt},
		&eval.StringValue{Value: "docs/report.docx"},
	})
	assertErr(t, res, "cannot open ZIP")
}

// ============================================================================
// _zip_xml_scanFoldFrom & _zip_xml_scanFoldStepFrom
// ============================================================================

func TestZipXmlScanFoldFrom_BasicAndErrors(t *testing.T) {
	b64 := buildTestZipB64(t, [][2]string{
		{"xl/sharedStrings.xml", `<sst><si><t>alpha</t></si><si><t>beta</t></si><si><t>gamma</t></si></sst>`},
	})
	ctx := pureFoldCtx()

	res, err := zipXmlScanFoldFromImpl(ctx, []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "xl/sharedStrings.xml"},
		&eval.StringValue{Value: "si"},
		&eval.ListValue{Elements: nil},
		collectTextHandler(),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	list := assertOk(t, res).(*eval.ListValue)
	want := []string{"alpha", "beta", "gamma"}
	if len(list.Elements) != len(want) {
		t.Fatalf("got %d elements, want %d", len(list.Elements), len(want))
	}
	for i, w := range want {
		if got := list.Elements[i].(*eval.StringValue).Value; got != w {
			t.Errorf("element %d = %q, want %q", i, got, w)
		}
	}

	// Nil FnCallerN returns Go error
	_, err = zipXmlScanFoldFromImpl(effects.NewEffContext(nil), []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "xl/sharedStrings.xml"},
		&eval.StringValue{Value: "si"},
		&eval.IntValue{Value: 0},
		collectTextHandler(),
	})
	if err == nil || !strings.Contains(err.Error(), "FnCallerN not set") {
		t.Fatalf("expected FnCallerN error, got %v", err)
	}

	// Path traversal
	res, err = zipXmlScanFoldFromImpl(ctx, []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "../evil.xml"},
		&eval.StringValue{Value: "si"},
		&eval.IntValue{Value: 0},
		collectTextHandler(),
	})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	assertErr(t, res, "path traversal rejected")

	// Entry not found
	res, _ = zipXmlScanFoldFromImpl(ctx, []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "missing.xml"},
		&eval.StringValue{Value: "si"},
		&eval.IntValue{Value: 0},
		collectTextHandler(),
	})
	assertErr(t, res, "entry not found")

	// Invalid base64
	res, _ = zipXmlScanFoldFromImpl(ctx, []eval.Value{
		&eval.StringValue{Value: "!!!bad!!!"},
		&eval.StringValue{Value: "xl/sharedStrings.xml"},
		&eval.StringValue{Value: "si"},
		&eval.IntValue{Value: 0},
		collectTextHandler(),
	})
	assertErr(t, res, "invalid base64")

	// Handler error
	errHandler := &eval.BuiltinFunction{
		Name: "boom",
		Fn:   func(args []eval.Value) (eval.Value, error) { return nil, fmt.Errorf("handler exploded") },
	}
	res, _ = zipXmlScanFoldFromImpl(ctx, []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "xl/sharedStrings.xml"},
		&eval.StringValue{Value: "si"},
		&eval.IntValue{Value: 0},
		errHandler,
	})
	assertErr(t, res, "handler exploded")
}

func TestZipXmlScanFoldStepFrom_EarlyStopAndErrors(t *testing.T) {
	b64 := buildTestZipB64(t, [][2]string{
		{"sheet1.xml", `<sheetData><row r="1"><c>a</c></row><row r="2"><c>b</c></row><row r="3"><c>c</c></row><row r="4"><c>d</c></row></sheetData>`},
	})
	ctx := pureFoldCtx()

	calls := 0
	takeTwo := &eval.BuiltinFunction{
		Name: "take_two",
		Fn: func(args []eval.Value) (eval.Value, error) {
			calls++
			acc := args[0].(*eval.ListValue)
			var buf strings.Builder
			collectText(args[1], &buf)
			next := make([]eval.Value, len(acc.Elements)+1)
			copy(next, acc.Elements)
			next[len(acc.Elements)] = &eval.StringValue{Value: buf.String()}
			nextList := &eval.ListValue{Elements: next}
			if len(next) >= 2 {
				return makeFoldStep("Stop", nextList), nil
			}
			return makeFoldStep("Continue", nextList), nil
		},
	}

	res, err := zipXmlScanFoldStepFromImpl(ctx, []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "sheet1.xml"},
		&eval.StringValue{Value: "row"},
		&eval.ListValue{Elements: nil},
		takeTwo,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected early Stop after 2 calls, got %d", calls)
	}
	list := assertOk(t, res).(*eval.ListValue)
	if len(list.Elements) != 2 || list.Elements[0].(*eval.StringValue).Value != "a" || list.Elements[1].(*eval.StringValue).Value != "b" {
		t.Fatalf("unexpected result: %v", list.Elements)
	}

	// Nil FnCallerN returns Go error
	_, err = zipXmlScanFoldStepFromImpl(effects.NewEffContext(nil), []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "sheet1.xml"},
		&eval.StringValue{Value: "row"},
		&eval.ListValue{Elements: nil},
		takeTwo,
	})
	if err == nil || !strings.Contains(err.Error(), "FnCallerN not set") {
		t.Fatalf("expected FnCallerN error, got %v", err)
	}

	// Path traversal
	res, _ = zipXmlScanFoldStepFromImpl(ctx, []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "../secret.xml"},
		&eval.StringValue{Value: "row"},
		&eval.ListValue{Elements: nil},
		takeTwo,
	})
	assertErr(t, res, "path traversal rejected")

	// Missing entry
	res, _ = zipXmlScanFoldStepFromImpl(ctx, []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "missing.xml"},
		&eval.StringValue{Value: "row"},
		&eval.ListValue{Elements: nil},
		takeTwo,
	})
	assertErr(t, res, "entry not found")

	// Invalid base64
	res, _ = zipXmlScanFoldStepFromImpl(ctx, []eval.Value{
		&eval.StringValue{Value: "!!!invalid!!!"},
		&eval.StringValue{Value: "sheet1.xml"},
		&eval.StringValue{Value: "row"},
		&eval.ListValue{Elements: nil},
		takeTwo,
	})
	assertErr(t, res, "invalid base64")

	// Oversized decoded archive
	saved := zipMaxArchiveContentSize
	zipMaxArchiveContentSize = 16
	defer func() { zipMaxArchiveContentSize = saved }()
	res, _ = zipXmlScanFoldStepFromImpl(ctx, []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "sheet1.xml"},
		&eval.StringValue{Value: "row"},
		&eval.ListValue{Elements: nil},
		takeTwo,
	})
	assertErr(t, res, "archive too large")
}

// ============================================================================
// Determinism (also executed under -count=20)
// ============================================================================

func TestZipReadMemory_Deterministic(t *testing.T) {
	b64 := buildTestZipB64(t, [][2]string{
		{"a.txt", "alpha"},
		{"b.xml", `<root><si><t>one</t></si><si><t>two</t></si></root>`},
		{"c.bin", string([]byte{0x01, 0x02, 0xfe, 0xff})},
	})
	ctx := pureFoldCtx()
	must := func(v eval.Value, err error) eval.Value {
		t.Helper()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return v
	}

	entriesFirst := assertOk(t, must(zipListEntriesBytesImpl(nil, []eval.Value{&eval.StringValue{Value: b64}}))).String()
	textFirst := assertOk(t, must(zipReadEntryFromImpl(nil, []eval.Value{&eval.StringValue{Value: b64}, &eval.StringValue{Value: "a.txt"}}))).String()
	bytesFirst := assertOk(t, must(zipReadEntryBytesFromImpl(nil, []eval.Value{&eval.StringValue{Value: b64}, &eval.StringValue{Value: "c.bin"}}))).String()
	foldFirst := assertOk(t, must(zipXmlScanFoldFromImpl(ctx, []eval.Value{
		&eval.StringValue{Value: b64},
		&eval.StringValue{Value: "b.xml"},
		&eval.StringValue{Value: "si"},
		&eval.ListValue{Elements: nil},
		collectTextHandler(),
	}))).String()

	for i := 0; i < 20; i++ {
		if got := assertOk(t, must(zipListEntriesBytesImpl(nil, []eval.Value{&eval.StringValue{Value: b64}}))).String(); got != entriesFirst {
			t.Fatalf("run %d listEntriesBytes mismatch: %s vs %s", i, got, entriesFirst)
		}
		if got := assertOk(t, must(zipReadEntryFromImpl(nil, []eval.Value{&eval.StringValue{Value: b64}, &eval.StringValue{Value: "a.txt"}}))).String(); got != textFirst {
			t.Fatalf("run %d readEntryFrom mismatch: %s vs %s", i, got, textFirst)
		}
		if got := assertOk(t, must(zipReadEntryBytesFromImpl(nil, []eval.Value{&eval.StringValue{Value: b64}, &eval.StringValue{Value: "c.bin"}}))).String(); got != bytesFirst {
			t.Fatalf("run %d readEntryBytesFrom mismatch: %s vs %s", i, got, bytesFirst)
		}
		if got := assertOk(t, must(zipXmlScanFoldFromImpl(ctx, []eval.Value{
			&eval.StringValue{Value: b64},
			&eval.StringValue{Value: "b.xml"},
			&eval.StringValue{Value: "si"},
			&eval.ListValue{Elements: nil},
			collectTextHandler(),
		}))).String(); got != foldFirst {
			t.Fatalf("run %d scanFoldFrom mismatch: %s vs %s", i, got, foldFirst)
		}
	}
}
