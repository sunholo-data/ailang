package builtins

import (
	"bytes"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

func assertResultOkBytes(t *testing.T, v eval.Value) []byte {
	t.Helper()
	tv, ok := v.(*eval.TaggedValue)
	if !ok || tv.CtorName != "Ok" || len(tv.Fields) != 1 {
		t.Fatalf("expected Ok(bytes), got %v", v)
	}
	bv, ok := tv.Fields[0].(*eval.BytesValue)
	if !ok {
		t.Fatalf("expected BytesValue inside Ok, got %T", tv.Fields[0])
	}
	return bv.Value
}

func assertResultErr(t *testing.T, v eval.Value) {
	t.Helper()
	tv, ok := v.(*eval.TaggedValue)
	if !ok || tv.CtorName != "Err" {
		t.Fatalf("expected Err, got %v", v)
	}
}

func TestCompressionBytes_GzipRoundTrip(t *testing.T) {
	payload := bytes.Repeat([]byte("AILANG binary compression test! "), 64)
	compressed := assertResultOkBytes(t, callCore3Builtin(t, "_gzip_compress_bytes", &eval.BytesValue{Value: payload}, &eval.IntValue{Value: -1}))
	if len(compressed) >= len(payload) {
		t.Fatalf("expected gzip compression to shrink payload (%d >= %d)", len(compressed), len(payload))
	}
	got := assertResultOkBytes(t, callCore3Builtin(t, "_gzip_decompress_bytes", &eval.BytesValue{Value: compressed}))
	if !bytes.Equal(got, payload) {
		t.Fatalf("gzip round-trip mismatch")
	}

	// Empty payload round-trip
	emptyComp := assertResultOkBytes(t, callCore3Builtin(t, "_gzip_compress_bytes", &eval.BytesValue{Value: nil}, &eval.IntValue{Value: 6}))
	emptyOut := assertResultOkBytes(t, callCore3Builtin(t, "_gzip_decompress_bytes", &eval.BytesValue{Value: emptyComp}))
	if len(emptyOut) != 0 {
		t.Fatalf("expected empty decompressed output, got %d bytes", len(emptyOut))
	}

	// Invalid level & corrupt input
	assertResultErr(t, callCore3Builtin(t, "_gzip_compress_bytes", &eval.BytesValue{Value: payload}, &eval.IntValue{Value: 10}))
	assertResultErr(t, callCore3Builtin(t, "_gzip_compress_bytes", &eval.BytesValue{Value: payload}, &eval.IntValue{Value: -2}))
	assertResultErr(t, callCore3Builtin(t, "_gzip_decompress_bytes", &eval.BytesValue{Value: []byte("not gzip")}))
}

func TestCompressionBytes_DeflateAndZlibRoundTrip(t *testing.T) {
	payload := bytes.Repeat([]byte{0x00, 0x01, 0x02, 0x03, 0xFE, 0xFF}, 100)

	// Raw deflate (RFC 1951)
	rawComp := assertResultOkBytes(t, callCore3Builtin(t, "_deflate_compress_bytes", &eval.BytesValue{Value: payload}, &eval.IntValue{Value: 6}))
	rawOut := assertResultOkBytes(t, callCore3Builtin(t, "_deflate_decompress_bytes", &eval.BytesValue{Value: rawComp}))
	if !bytes.Equal(rawOut, payload) {
		t.Fatalf("deflate round-trip mismatch")
	}

	// Zlib (RFC 1950) — PNG IDAT format
	zComp := assertResultOkBytes(t, callCore3Builtin(t, "_deflate_zlib_compress_bytes", &eval.BytesValue{Value: payload}, &eval.IntValue{Value: -1}))
	if len(zComp) < 6 || zComp[0] != 0x78 {
		t.Fatalf("expected zlib header starting with 0x78, got %x", zComp)
	}
	zOut := assertResultOkBytes(t, callCore3Builtin(t, "_deflate_zlib_decompress_bytes", &eval.BytesValue{Value: zComp}))
	if !bytes.Equal(zOut, payload) {
		t.Fatalf("zlib round-trip mismatch")
	}

	// Cross-format rejection & invalid level
	assertResultErr(t, callCore3Builtin(t, "_deflate_zlib_decompress_bytes", &eval.BytesValue{Value: rawComp}))
	assertResultErr(t, callCore3Builtin(t, "_deflate_decompress_bytes", &eval.BytesValue{Value: []byte{0x01, 0x02}}))
	assertResultErr(t, callCore3Builtin(t, "_deflate_compress_bytes", &eval.BytesValue{Value: payload}, &eval.IntValue{Value: 42}))
	assertResultErr(t, callCore3Builtin(t, "_deflate_zlib_compress_bytes", &eval.BytesValue{Value: payload}, &eval.IntValue{Value: -5}))
}

func TestCompressionBytes_ZipInMemory(t *testing.T) {
	entries := &eval.ListValue{
		Elements: []eval.Value{
			&eval.RecordValue{Fields: map[string]eval.Value{
				"name": &eval.StringValue{Value: "hello.txt"},
				"data": &eval.BytesValue{Value: []byte("hello world")},
			}},
			&eval.RecordValue{Fields: map[string]eval.Value{
				"name": &eval.StringValue{Value: "bin/raw.dat"},
				"data": &eval.BytesValue{Value: []byte{0x00, 0x89, 0x50, 0x4E, 0x47, 0xFF}},
			}},
		},
	}

	archive1 := assertResultOkBytes(t, callCore3Builtin(t, "_zip_create_archive_bytes", entries))
	archive2 := assertResultOkBytes(t, callCore3Builtin(t, "_zip_create_archive_bytes", entries))
	if !bytes.Equal(archive1, archive2) {
		t.Fatalf("expected deterministic ZIP bytes across identical calls")
	}

	listRes := callCore3Builtin(t, "_zip_list_entries_from_bytes", &eval.BytesValue{Value: archive1}).(*eval.TaggedValue)
	if listRes.CtorName != "Ok" {
		t.Fatalf("listEntriesFromBytes failed: %v", listRes)
	}
	names := listRes.Fields[0].(*eval.ListValue).Elements
	if len(names) != 2 || names[0].(*eval.StringValue).Value != "hello.txt" || names[1].(*eval.StringValue).Value != "bin/raw.dat" {
		t.Fatalf("unexpected entries: %v", names)
	}

	gotBin := assertResultOkBytes(t, callCore3Builtin(t, "_zip_read_entry_from_bytes", &eval.BytesValue{Value: archive1}, &eval.StringValue{Value: "bin/raw.dat"}))
	if !bytes.Equal(gotBin, []byte{0x00, 0x89, 0x50, 0x4E, 0x47, 0xFF}) {
		t.Fatalf("unexpected binary entry content: %x", gotBin)
	}

	// Path traversal rejected on both write and read
	badEntries := &eval.ListValue{
		Elements: []eval.Value{
			&eval.RecordValue{Fields: map[string]eval.Value{
				"name": &eval.StringValue{Value: "../evil.txt"},
				"data": &eval.BytesValue{Value: []byte("nope")},
			}},
		},
	}
	assertResultErr(t, callCore3Builtin(t, "_zip_create_archive_bytes", badEntries))
	assertResultErr(t, callCore3Builtin(t, "_zip_read_entry_from_bytes", &eval.BytesValue{Value: archive1}, &eval.StringValue{Value: "../evil.txt"}))
	assertResultErr(t, callCore3Builtin(t, "_zip_read_entry_from_bytes", &eval.BytesValue{Value: archive1}, &eval.StringValue{Value: "missing.txt"}))
	assertResultErr(t, callCore3Builtin(t, "_zip_list_entries_from_bytes", &eval.BytesValue{Value: []byte("not a zip")}))
}
