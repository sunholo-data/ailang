package vm_test

import "testing"

func TestBinaryIntegerReadersEngineParity(t *testing.T) {
	// Exercises all 24 M-BINARY-INTEGER-READERS primitives across std/bytes (8 scalar)
	// and std/array (8 packed + 8 strided) on both the evaluator and strict bytecode VM.
	source := `module test_int_codec_parity
import std/bytes (
  fromInts, concat,
  readI64LE, readI64BE, readI32LE, readI32BE,
  readU32LE, readU32BE, readU16LE, readU16BE
)
import std/array (
  toList,
  decodeI64LE, decodeI64BE, decodeI32LE, decodeI32BE,
  decodeU32LE, decodeU32BE, decodeU16LE, decodeU16BE,
  decodeI64LEStrided, decodeI64BEStrided, decodeI32LEStrided, decodeI32BEStrided,
  decodeU32LEStrided, decodeU32BEStrided, decodeU16LEStrided, decodeU16BEStrided
)
import std/option (Option, Some, None)
import std/result (Result, Ok, Err)
import std/string (join)

pure func optInt(o: Option[int]) -> int = match o {
  Some(v) => v,
  None => -999999
}

pure func resList(r: Result[Array[int], string]) -> [int] = match r {
  Ok(a) => toList(a),
  Err(_) => [-999999]
}

pure func isErr(r: Result[Array[int], string]) -> bool = match r {
  Ok(_) => false,
  Err(_) => true
}

export pure func main() -> string ! {} {
  -- Two 16-byte rows (32 bytes total):
  -- Row 0: [0xFF,0xFF,0xFF,0xFF, 0xFF,0xFF,0xFF,0xFF, 0x12,0x34,0x56,0x78, 0x00,0x80, 0x80,0x00]
  -- Row 1: [0x01,0x00,0x00,0x00, 0x00,0x00,0x00,0x00, 0x80,0x00,0x00,0x00, 0x34,0x12, 0x12,0x34]
  let row0 = fromInts([255, 255, 255, 255, 255, 255, 255, 255, 18, 52, 86, 120, 0, 128, 128, 0]);
  let row1 = fromInts([1, 0, 0, 0, 0, 0, 0, 0, 128, 0, 0, 0, 52, 18, 18, 52]);
  let buf = concat(row0, row1);

  -- 8 scalar readers (std/bytes)
  let scalars = [
    optInt(readI64LE(buf, 0)),
    optInt(readI64BE(buf, 16)),
    optInt(readI32LE(buf, 0)),
    optInt(readI32BE(buf, 8)),
    optInt(readU32LE(buf, 0)),
    optInt(readU32BE(buf, 24)),
    optInt(readU16LE(buf, 12)),
    optInt(readU16BE(buf, 14))
  ];

  -- 8 packed decoders (std/array) on small dedicated buffers
  let p8 = fromInts([255, 255, 255, 255, 255, 255, 255, 255, 0, 0, 0, 0, 0, 0, 0, 2]);
  let p4 = fromInts([120, 86, 52, 18, 255, 255, 255, 255]);
  let p4be = fromInts([18, 52, 86, 120, 128, 0, 0, 0]);
  let p2 = fromInts([52, 18, 255, 255]);
  let bad = fromInts([1, 2, 3]);

  join("\n", [
    "scalars=${show(scalars)}",
    "i64le=${show(resList(decodeI64LE(p8)))}",
    "i64be=${show(resList(decodeI64BE(p8)))}",
    "i32le=${show(resList(decodeI32LE(p4)))}",
    "i32be=${show(resList(decodeI32BE(p4be)))}",
    "u32le=${show(resList(decodeU32LE(p4)))}",
    "u32be=${show(resList(decodeU32BE(p4be)))}",
    "u16le=${show(resList(decodeU16LE(p2)))}",
    "u16be=${show(resList(decodeU16BE(p2)))}",
    "s_i64le=${show(resList(decodeI64LEStrided(buf, 0, 16, 2)))}",
    "s_i64be=${show(resList(decodeI64BEStrided(buf, 0, 16, 2)))}",
    "s_i32le=${show(resList(decodeI32LEStrided(buf, 0, 16, 2)))}",
    "s_i32be=${show(resList(decodeI32BEStrided(buf, 8, 16, 2)))}",
    "s_u32le=${show(resList(decodeU32LEStrided(buf, 0, 16, 2)))}",
    "s_u32be=${show(resList(decodeU32BEStrided(buf, 8, 16, 2)))}",
    "s_u16le=${show(resList(decodeU16LEStrided(buf, 12, 16, 2)))}",
    "s_u16be=${show(resList(decodeU16BEStrided(buf, 14, 16, 2)))}",
    "errs=${show([isErr(decodeI32LE(bad)), isErr(decodeU16BE(bad)), isErr(decodeI64BEStrided(buf, 0, 4, 2))])}"
  ])
}
`
	want := "scalars=[-1, 72057594037927936, -1, 305419896, 4294967295, 2147483648, 32768, 32768]\n" +
		"i64le=[-1, 144115188075855872]\n" +
		"i64be=[-1, 2]\n" +
		"i32le=[305419896, -1]\n" +
		"i32be=[305419896, -2147483648]\n" +
		"u32le=[305419896, 4294967295]\n" +
		"u32be=[305419896, 2147483648]\n" +
		"u16le=[4660, 65535]\n" +
		"u16be=[13330, 65535]\n" +
		"s_i64le=[-1, 1]\n" +
		"s_i64be=[-1, 72057594037927936]\n" +
		"s_i32le=[-1, 1]\n" +
		"s_i32be=[305419896, -2147483648]\n" +
		"s_u32le=[4294967295, 1]\n" +
		"s_u32be=[305419896, 2147483648]\n" +
		"s_u16le=[32768, 4660]\n" +
		"s_u16be=[32768, 4660]\n" +
		"errs=[true, true, true]"

	runParityProgram(t, "int_codec_parity", source, want)
}
