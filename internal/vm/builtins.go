package vm

import (
	"fmt"
	"strconv"

	"github.com/sunholo-data/ailang/internal/bytecode"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/eval"
)

// BuiltinFunc is a pure-builtin handler. It receives the argument slice
// (read directly from the caller's register window) and returns a result
// value or an error.
type BuiltinFunc func(args []bytecode.Value) (bytecode.Value, error)

// ClosureCaller is the minimal interface a HOF builtin needs to invoke
// closure arguments. Implemented by *VM. Keeps HOF builtins decoupled
// from VM internals.
//
// CallClosure must not retain args past the call: HOF builtins pass the same
// callArgs buffer for every element (#1501). *VM copies args into the callee's
// registers; the eval bridge converts them into a fresh slice.
type ClosureCaller interface {
	CallClosure(closure bytecode.Value, args []bytecode.Value) (bytecode.Value, error)
}

// callArgs is a HOF builtin's argument buffer for its per-element callback.
// Building a []bytecode.Value literal per element was one heap allocation per
// callback (the slice escapes through the ClosureCaller interface); a callArgs
// declared once per builtin call costs one allocation for the whole loop.
type callArgs struct{ buf [2]bytecode.Value }

func (a *callArgs) of1(x bytecode.Value) []bytecode.Value {
	a.buf[0] = x
	return a.buf[:1]
}

func (a *callArgs) of2(x, y bytecode.Value) []bytecode.Value {
	a.buf[0], a.buf[1] = x, y
	return a.buf[:2]
}

// HOFBuiltinFunc is a higher-order builtin that can call VM closures.
// Used by OpBuiltinCallHOF dispatch.
type HOFBuiltinFunc func(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error)

// HOFBuiltinTable is the VM-side dispatch table for OpBuiltinCallHOF.
// The order MUST match bytecode.HOFBuiltinNames — both lists are
// validated at package init by validateBuiltinTables (builtins_adapted.go).
var HOFBuiltinTable = []HOFBuiltinFunc{
	hofBuiltinListMap,          // __list_map
	hofBuiltinListFilter,       // __list_filter
	hofBuiltinListFoldl,        // __list_foldl
	hofBuiltinStrFoldChars,     // __str_foldChars
	hofBuiltinStrFoldSlices,    // __str_foldSlices
	hofBuiltinStrMapSlicesJoin, // __str_mapSlicesJoin
	hofBuiltinXmlParseFold,     // __xml_parseFold
	hofBuiltinListSortBy,       // __list_sortBy
	hofBuiltinListFlatMap,      // __list_flatMap
	hofBuiltinListAny,          // __list_any (#1518)
	hofBuiltinListFindIndex,    // __list_findIndex (#1518)
	hofBuiltinListFoldr,        // __list_foldr
	hofBuiltinListMapAccumL,    // __list_mapAccumL (#1501)
	hofBuiltinArrayAccumulate,  // __array_accumulate (M-PERSISTENT-COLLECTIONS 1c)
	hofBuiltinMapFromListWith,  // __map_from_list_with (M-MAP-FROM-LIST-WITH)
	// M-VM-FULL-COVERAGE C
	hofBuiltinListTakeMap,            // __list_takeMap
	hofBuiltinListTakeFlatMap,        // __list_takeFlatMap
	hofBuiltinXmlFlatMapChildren,     // __xml_flatMapChildren
	hofBuiltinXmlMapChildren,         // __xml_mapChildren
	hofBuiltinXmlFoldChildren,        // __xml_foldChildren
	hofBuiltinXmlFoldChildrenStep,    // __xml_foldChildrenStep
	hofBuiltinXmlParseFoldStep,       // __xml_parseFoldStep
	hofBuiltinZipXmlScanFoldFrom,     // __zip_xml_scanFoldFrom
	hofBuiltinZipXmlScanFoldStepFrom, // __zip_xml_scanFoldStepFrom
	contractForall,                   // $contract_forall
	// Core-2: polymorphic std/array HOFs
	hofBuiltinArrayMap,    // __array_map
	hofBuiltinArrayFoldl,  // __array_foldl
	hofBuiltinArrayFilter, // __array_filter
	hofBuiltinArraySortBy, // __array_sortBy
}

// BuiltinTable is the VM-side dispatch table for OpBuiltinCall. The order
// MUST match bytecode.BuiltinNames — both lists are validated at startup
// by validateBuiltinTables at package init (builtins_adapted.go).
//
// Phase 2C scope: only the pure builtins reachable from the golden corpus
// (`tests/golden/codegen/`). All other builtins lower to OpBuiltinTrap and
// will be wired through the evaluator in Phase 2E.
var BuiltinTable = []BuiltinFunc{
	builtinShow,         // _show
	builtinLen,          // _len
	builtinListGet,      // _list_get
	builtinListTail,     // _list_tail
	builtinConcatString, // _concat_String
	builtinRecordGet,    // _record_get
	builtinNotBool,      // _not_Bool
	builtinIntToFloat,   // _intToFloat
	builtinListLength,   // __list_length
	builtinConcatList,   // _concat_List
	// M-BYTECODE-STDLIB-BUILTINS M1: string builtins
	builtinStrLen,           // __str_len
	builtinStrCompare,       // __str_compare
	builtinStrEq,            // __str_eq
	builtinStrFind,          // __str_find
	builtinStrSlice,         // __str_slice
	builtinStrTrim,          // __str_trim
	builtinStrUpper,         // __str_upper
	builtinStrLower,         // __str_lower
	builtinStrSplit,         // __str_split
	builtinStrChars,         // __str_chars
	builtinStrStartsWith,    // __str_startsWith
	builtinStrEndsWith,      // __str_endsWith
	builtinStrJoin,          // __str_join
	builtinStrWords,         // __str_words
	builtinStrSplitAny,      // __str_splitAny
	builtinStrReplace,       // __str_replace
	builtinStrReplaceMany,   // __str_replaceMany
	builtinStrStartsWithIC,  // __str_startsWithIC
	builtinStrCharAt,        // __str_charAt
	builtinStrCharCode,      // __str_charCode
	builtinStrDecodeQP,      // __str_decodeQP
	builtinEscapeXml,        // __escapeXml
	builtinStringIntToStr,   // __string_intToStr
	builtinStringFloatToStr, // __string_floatToStr
	builtinStringToInt,      // __stringToInt
	builtinStringToFloat,    // __stringToFloat
	// M-BYTECODE-STDLIB-BUILTINS M2: math + conversion builtins
	builtinMathSin,      // __math_sin
	builtinMathCos,      // __math_cos
	builtinMathTan,      // __math_tan
	builtinMathAsin,     // __math_asin
	builtinMathAcos,     // __math_acos
	builtinMathAtan,     // __math_atan
	builtinMathAtan2,    // __math_atan2
	builtinMathSqrt,     // __math_sqrt
	builtinMathPow,      // __math_pow
	builtinMathExp,      // __math_exp
	builtinMathLog,      // __math_log
	builtinMathLog10,    // __math_log10
	builtinMathFloor,    // __math_floor
	builtinMathCeil,     // __math_ceil
	builtinMathRound,    // __math_round
	builtinMathAbsFloat, // __math_abs_Float
	builtinMathAbsInt,   // __math_abs_Int
	builtinMathPI,       // __math_PI
	builtinMathE,        // __math_E
	builtinFloatToInt,   // _floatToInt
	builtinModInt,       // _mod_Int
	builtinFloatToInt2,  // __float_to_int
	builtinIntToFloat2,  // __int_to_float
	// M-BYTECODE-STDLIB-BUILTINS M3: list builtins
	builtinListNth,        // __list_nth
	builtinListMember,     // __list_member
	builtinListDedup,      // __list_dedup
	builtinListDifference, // __list_difference
	builtinListIntersect,  // __list_intersect
	builtinListUnion,      // __list_union
	// M-BYTECODE-PURE-EFFECTS M1: JSON builtins
	builtinJsonEncode, // __json_encode
	builtinJsonDecode, // __json_decode
	builtinJsonRepair, // __json_repair
	// M-BYTECODE-XML-BUILTINS: XML builtins
	builtinXmlElement,           // __xmlElement
	builtinXmlText,              // __xmlText
	builtinXmlComment,           // __xmlComment
	builtinXmlGetText,           // __xml_getText
	builtinXmlGetTag,            // __xml_getTag
	builtinXmlSerialize,         // __xml_serialize
	builtinXmlSerializeWithDecl, // __xml_serializeWithDecl
	builtinXmlParse,             // __xml_parse
	builtinXmlParseElements,     // __xml_parseElements
	builtinXmlParseWithLimit,    // __xml_parseWithLimit
	builtinXmlFindAll,           // __xml_findAll
	builtinXmlFindFirst,         // __xml_findFirst
	builtinXmlGetAttr,           // __xml_getAttr
	builtinXmlGetChildren,       // __xml_getChildren
	builtinXmlFindAllTexts,      // __xml_findAllTexts
	builtinXmlFindAllAttrs,      // __xml_findAllAttrs
	// ailang#1354/#1355: by-name record update for bases of unknown type
	builtinRecordSet, // _record_set
	// M-VM-PURE-BUILTIN-COVERAGE M3 (#1447): polymorphic list ops
	builtinListReverse,  // __list_reverse
	builtinListTake,     // __list_take
	builtinListDrop,     // __list_drop
	builtinListZip,      // __list_zip
	builtinListContains, // __list_contains
	builtinListHead,     // __list_head
	builtinListExtract,  // __list_extract
	// polymorphic std/array ops (stapledons_godot 2026-10-01)
	builtinArrayEmpty,      // __array_empty
	builtinArrayMake,       // __array_make
	builtinArrayGet,        // __array_get
	builtinArrayUnsafeGet,  // __array_unsafe_get
	builtinArrayLength,     // __array_length
	builtinArraySet,        // __array_set
	builtinArrayFromList,   // __array_from_list
	builtinArrayToList,     // __array_to_list
	builtinArrayAppend,     // __array_append
	builtinArrayUpdateMany, // __array_update_many
	builtinYamlEncode,      // __yaml_encode
	builtinMapEmpty,
	builtinMapInsert,
	builtinMapLookup,
	builtinMapMember,
	builtinMapRemove,
	builtinMapSize,
	builtinMapFromList,
	builtinMapToList,
	builtinMapKeys,
	builtinMapValues,
	builtinShowPreview,     // __show_preview (std/string._show_preview, M-V1-SHOW-TOTAL M3)
	builtinUnreachable,     // _unreachable
	builtinStrFromCharCode, // __str_fromCharCode (#2768)
	// #2613: hyperbolic and numerically stable exp/log math builtins
	builtinMathSinh,    // __math_sinh
	builtinMathCosh,    // __math_cosh
	builtinMathTanh,    // __math_tanh
	builtinMathAsinh,   // __math_asinh
	builtinMathAcosh,   // __math_acosh
	builtinMathAtanh,   // __math_atanh
	builtinMathExpm1,   // __math_expm1
	builtinMathLog1p,   // __math_log1p
	builtinListRange,   // __list_range (M-VM-GRID-HOTPATH W1)
	builtinXmlNodeKind, // __xml_nodeKind
	// M-VM-FULL-COVERAGE C
	builtinXmlGetAttrMap,     // __xml_getAttrMap
	builtinHtmlParse,         // __html_parse
	builtinHtmlParseFragment, // __html_parseFragment
	builtinGetHeader,         // __get_header
	builtinHasHeader,         // __has_header
	// Core-1: std/math deterministic specials & IEEE-754 helpers
	builtinMathIsInf,    // __math_isInf
	builtinMathIsFinite, // __math_isFinite
	builtinMathCopysign, // __math_copysign
	builtinMathLgamma,   // __math_lgamma
	builtinMathErf,      // __math_erf
	builtinMathErfc,     // __math_erfc
	builtinMathLog2,     // __math_log2
	builtinMathCbrt,     // __math_cbrt
	builtinMathHypot,    // __math_hypot
	// Core-2: polymorphic std/array bulk slice
	builtinArraySlice, // __array_slice
	// Core-3: std/bytes binary readers/writers + fromHex & bytes-native compression
	builtinBytesFromHex,               // __bytes_from_hex
	builtinBytesReadU16LE,             // __bytes_read_u16le
	builtinBytesReadU16BE,             // __bytes_read_u16be
	builtinBytesReadI32LE,             // __bytes_read_i32le
	builtinBytesReadI32BE,             // __bytes_read_i32be
	builtinBytesReadU32LE,             // __bytes_read_u32le
	builtinBytesReadU32BE,             // __bytes_read_u32be
	builtinBytesReadI64LE,             // __bytes_read_i64le
	builtinBytesReadI64BE,             // __bytes_read_i64be
	builtinBytesReadF32LE,             // __bytes_read_f32le
	builtinBytesReadF32BE,             // __bytes_read_f32be
	builtinBytesReadF64LE,             // __bytes_read_f64le
	builtinBytesReadF64BE,             // __bytes_read_f64be
	builtinBytesWriteU16LE,            // __bytes_write_u16le
	builtinBytesWriteU16BE,            // __bytes_write_u16be
	builtinBytesWriteI32LE,            // __bytes_write_i32le
	builtinBytesWriteI32BE,            // __bytes_write_i32be
	builtinBytesWriteU32LE,            // __bytes_write_u32le
	builtinBytesWriteU32BE,            // __bytes_write_u32be
	builtinBytesWriteI64LE,            // __bytes_write_i64le
	builtinBytesWriteI64BE,            // __bytes_write_i64be
	builtinBytesWriteF32LE,            // __bytes_write_f32le
	builtinBytesWriteF32BE,            // __bytes_write_f32be
	builtinBytesWriteF64LE,            // __bytes_write_f64le
	builtinBytesWriteF64BE,            // __bytes_write_f64be
	builtinGzipCompressBytes,          // __gzip_compress_bytes
	builtinGzipDecompressBytes,        // __gzip_decompress_bytes
	builtinDeflateCompressBytes,       // __deflate_compress_bytes
	builtinDeflateDecompressBytes,     // __deflate_decompress_bytes
	builtinDeflateZlibCompressBytes,   // __deflate_zlib_compress_bytes
	builtinDeflateZlibDecompressBytes, // __deflate_zlib_decompress_bytes
	builtinZipListEntriesFromBytes,    // __zip_list_entries_from_bytes
	builtinZipReadEntryFromBytes,      // __zip_read_entry_from_bytes
	builtinZipCreateArchiveBytes,      // __zip_create_archive_bytes
	// Core-5: std/datetime IANA tz + strftime/strptime & std/json strict decode
	builtinDtFormatWith,          // __dt_formatWith
	builtinDtParseFormat,         // __dt_parseFormat
	builtinDtFormatInTimezone,    // __dt_formatInTimezone
	builtinDtTzOffsetMs,          // __dt_tzOffsetMs
	builtinDtTzAbbrev,            // __dt_tzAbbrev
	builtinDtLocalComponentsInTz, // __dt_localComponentsInTz
	builtinDtParseInTimezone,     // __dt_parseInTimezone
	builtinJsonDecodeStrict,      // __json_decode_strict
	// Core-6: std/crypto SHA-512 / AEAD / Ed25519 / KDF
	builtinCryptoSha512Hex,       // __crypto_sha512hex
	builtinCryptoSha512Bytes,     // __crypto_sha512bytes
	builtinCryptoHmacSha512,      // __crypto_hmacsha512
	builtinCryptoHmacSha512Bytes, // __crypto_hmacsha512bytes
	builtinCryptoAesGcmEncrypt,   // __crypto_aes_gcm_encrypt
	builtinCryptoAesGcmDecrypt,   // __crypto_aes_gcm_decrypt
	builtinCryptoEd25519FromSeed, // __crypto_ed25519_from_seed
	builtinCryptoEd25519Sign,     // __crypto_ed25519_sign
	builtinCryptoEd25519Verify,   // __crypto_ed25519_verify
	builtinCryptoHkdfSha256,      // __crypto_hkdf_sha256
	builtinCryptoPbkdf2Sha256,    // __crypto_pbkdf2_sha256
}

// builtinUnreachable is `unreachable(msg)`: RT010 with the evaluator's error
// type and text (M-V1-MATCH-EXHAUSTIVENESS).
func builtinUnreachable(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 || args[0].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_unreachable: expected 1 string arg")
	}
	return bytecode.Value{}, &ailerrors.UnreachableError{Msg: args[0].AsString()}
}

// builtinRecordGet returns the value of the named field in a record. Used as
// a fallback for FieldAccess when the bytecode compiler could not resolve
// the field's static index at compile time (e.g. row-polymorphic records
// whose full field set wasn't known). The record carries its field names
// at runtime, so a linear scan gives us the answer.
//
// Added for M-BYTECODE-MULTIMODULE M3.
func builtinRecordGet(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 {
		return bytecode.Value{}, fmt.Errorf("_record_get: expected 2 args, got %d", len(args))
	}
	target := args[0]
	// M-STREAM-DX/M4 (#2294): Auto-unwrap single-field ADT wrapping a record
	// (newtype pattern), matching evalCoreRecordAccess in internal/eval.
	if target.Tag == bytecode.TagADT {
		fields := target.AsADT().Fields
		if len(fields) == 1 && fields[0].Tag == bytecode.TagRecord {
			target = fields[0]
		}
	}
	if target.Tag != bytecode.TagRecord {
		return bytecode.Value{}, fmt.Errorf("_record_get: arg 0 must be record, got %s", args[0].Tag)
	}
	if args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_record_get: arg 1 must be string, got %s", args[1].Tag)
	}
	name := args[1].AsString()
	for _, f := range target.AsRecord() {
		if f.Name == name {
			return f.Value, nil
		}
	}
	return bytecode.Value{}, fmt.Errorf("_record_get: field %q not found", name)
}

// builtinRecordSet returns a copy of a record with the named field set to a
// new value, adding the field when absent — the evaluator's record-update
// semantics (evalCoreRecordUpdate). The compiler emits it for `{r | f: v}`
// when r's static type is unknown, instead of guessing r's shape from some
// other registered type (ailang#1354, #1355).
func builtinRecordSet(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 3 {
		return bytecode.Value{}, fmt.Errorf("_record_set: expected 3 args, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagRecord {
		return bytecode.Value{}, fmt.Errorf("_record_set: arg 0 must be record, got %s", args[0].Tag)
	}
	if args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_record_set: arg 1 must be string, got %s", args[1].Tag)
	}
	name := args[1].AsString()
	old := args[0].AsRecord()
	fields := make([]bytecode.RecordField, 0, len(old)+1)
	replaced := false
	for _, f := range old {
		if f.Name == name {
			f.Value = args[2]
			replaced = true
		}
		fields = append(fields, f)
	}
	if !replaced {
		fields = append(fields, bytecode.RecordField{Name: name, Value: args[2]})
	}
	return bytecode.NewRecord(fields), nil
}

// builtinShow returns a string representation of any value. Matches the
// evaluator's `_show` semantics (see internal/builtins/show.go:showValue)
// for every Value shape the VM can produce.
//
// M-BYTECODE-MULTIMODULE M1 exposed a pre-existing gap: compound shapes
// (List/Tuple/Record/ADT) fell through to a "<TagName>" fallback. This
// was masked before M1 because stdlib call sites were never lowered to
// the VM path and went through the eval bridge instead. With M1 lowering
// all reachable modules, this builtin must fully mirror the evaluator.
func builtinShow(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_show: expected 1 arg, got %d", len(args))
	}
	return bytecode.NewString(showValue(args[0])), nil
}

// showValue renders a VM value through the evaluator's show renderer
// (eval.RenderShow), so `show` is byte-identical on both engines (#1453).
func showValue(v bytecode.Value) string {
	return eval.RenderShow(v, inspectVMShow)
}

// Show renders a VM value exactly as the `show` builtin does. The runner uses
// it to print an entry's result (`run --print`).
func Show(v bytecode.Value) string { return showValue(v) }

// builtinShowPreview is _show_preview (std/string.showPreview): the same
// bounded walk as the evaluator's eval.ShowPreview.
func builtinShowPreview(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 {
		return bytecode.Value{}, fmt.Errorf("_show_preview: expected 2 args, got %d", len(args))
	}
	if args[1].Tag != bytecode.TagInt {
		return bytecode.Value{}, fmt.Errorf("_show_preview: arg 1 (maxChars) - expected int, got %s", args[1].Tag)
	}
	return bytecode.NewString(eval.RenderShowPreview(args[0], inspectVMShow, int(args[1].Int))), nil
}

type vmShowNode = eval.ShowNode[bytecode.Value]

// inspectVMShow describes a VM value for eval.RenderShow. Every case must
// match the evaluator's inspectShow (internal/eval/show.go) node for node;
// TestShowEnginesAgree generates values of every shape to hold it there.
func inspectVMShow(v bytecode.Value) vmShowNode {
	switch v.Tag {
	case bytecode.TagInt:
		return vmShowNode{Kind: eval.ShowInt, Int: v.Int}
	case bytecode.TagFloat:
		return vmShowNode{Kind: eval.ShowFloat, Float: v.Float()}
	case bytecode.TagBool:
		return vmShowNode{Text: strconv.FormatBool(v.Bool)}
	case bytecode.TagString:
		return vmShowNode{Kind: eval.ShowString, Text: v.AsString()}
	case bytecode.TagUnit:
		return vmShowNode{Text: "()"}
	case bytecode.TagList:
		return vmShowNode{Kind: eval.ShowList, Items: v.AsList()}
	case bytecode.TagArray:
		a := v.AsArray()
		items := make([]bytecode.Value, a.Len())
		for i := range items {
			items[i] = a.At(i)
		}
		return vmShowNode{Kind: eval.ShowArray, Items: items}
	case bytecode.TagTuple:
		return vmShowNode{Kind: eval.ShowTuple, Items: v.AsTuple()}
	case bytecode.TagRecord:
		fields := v.AsRecord()
		names := make([]string, len(fields))
		items := make([]bytecode.Value, len(fields))
		for i, f := range fields {
			names[i], items[i] = f.Name, f.Value
		}
		return vmShowNode{Kind: eval.ShowRecord, Names: names, Items: items}
	case bytecode.TagMap:
		m := v.AsMap()
		items := make([]bytecode.Value, 0, m.Len()*2)
		m.Walk(func(k, v *bytecode.Value) { items = append(items, *k, *v) })
		return vmShowNode{Kind: eval.ShowMap, Items: items}
	case bytecode.TagBytes:
		return vmShowNode{Kind: eval.ShowBytes, Bytes: v.AsBytes().B}
	case bytecode.TagADT:
		a := v.AsADT()
		ctor := a.Ctor()
		if ctor == "" {
			// Every ADT the VM builds carries its name; an unnamed one is a
			// construction-site bug, so show it as such rather than guess.
			return vmShowNode{Text: v.String()}
		}
		return vmShowNode{Kind: eval.ShowCtor, Text: ctor, Items: a.Fields}
	case bytecode.TagClosure:
		return vmShowNode{Text: "<function>"}
	}
	return vmShowNode{Text: fmt.Sprintf("<%s>", v.Tag)}
}

// builtinLen returns the length of a list, tuple, string, or record.
func builtinLen(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_len: expected 1 arg, got %d", len(args))
	}
	v := args[0]
	switch v.Tag {
	case bytecode.TagList:
		return bytecode.NewInt(int64(v.View().Len())), nil
	case bytecode.TagTuple:
		return bytecode.NewInt(int64(len(v.AsTuple()))), nil
	case bytecode.TagString:
		return bytecode.NewInt(int64(len(v.AsString()))), nil
	default:
		return bytecode.Value{}, fmt.Errorf("_len: unsupported tag %s", v.Tag)
	}
}

// builtinListGet returns the element at index i in a list.
func builtinListGet(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 {
		return bytecode.Value{}, fmt.Errorf("_list_get: expected 2 args, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagList {
		return bytecode.Value{}, fmt.Errorf("_list_get: arg 0 must be list, got %s", args[0].Tag)
	}
	if args[1].Tag != bytecode.TagInt {
		return bytecode.Value{}, fmt.Errorf("_list_get: arg 1 must be int, got %s", args[1].Tag)
	}
	elems := args[0].AsList()
	i := int(args[1].Int)
	if i < 0 || i >= len(elems) {
		return bytecode.Value{}, fmt.Errorf("_list_get: index %d out of range [0,%d)", i, len(elems))
	}
	return elems[i], nil
}

// builtinConcatString concatenates two strings. The lower pass intercepts
// stdlib calls to `$builtin.concat_String` and routes them through this
// dispatch entry; see internal/gen/lower/expr.go:lowerApp.
func builtinConcatString(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 {
		return bytecode.Value{}, fmt.Errorf("_concat_String: expected 2 args, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_concat_String: arg 0 must be string, got %s", args[0].Tag)
	}
	if args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_concat_String: arg 1 must be string, got %s", args[1].Tag)
	}
	return bytecode.NewString(args[0].AsString() + args[1].AsString()), nil
}

// builtinListTail returns the suffix of a list starting at index n.
// Used by the lower pass to bind `tail` in `head :: tail` patterns.
func builtinListTail(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 {
		return bytecode.Value{}, fmt.Errorf("_list_tail: expected 2 args, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagList {
		return bytecode.Value{}, fmt.Errorf("_list_tail: arg 0 must be list, got %s", args[0].Tag)
	}
	if args[1].Tag != bytecode.TagInt {
		return bytecode.Value{}, fmt.Errorf("_list_tail: arg 1 must be int, got %s", args[1].Tag)
	}
	n := max(0, min(args[1].Int, int64(args[0].ListLen())))
	// Lists are immutable, so the tail shares the source's backing array: O(1),
	// which keeps `x :: rest` walks linear (#1827).
	return args[0].ListTail(int(n)), nil
}

// builtinNotBool returns the boolean negation of its argument.
func builtinNotBool(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_not_Bool: expected 1 arg, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagBool {
		return bytecode.Value{}, fmt.Errorf("_not_Bool: arg must be bool, got %s", args[0].Tag)
	}
	return bytecode.NewBool(!args[0].Bool), nil
}

// builtinIntToFloat converts an integer to a float.
func builtinIntToFloat(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_intToFloat: expected 1 arg, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagInt {
		return bytecode.Value{}, fmt.Errorf("_intToFloat: arg must be int, got %s", args[0].Tag)
	}
	return bytecode.NewFloat(float64(args[0].Int)), nil
}

// builtinListLength returns the length of a list as an integer.
// This is the stdlib alias `__list_length`; distinct from `_len` which
// also handles tuples and strings.
func builtinListLength(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_list_length: expected 1 arg, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagList {
		return bytecode.Value{}, fmt.Errorf("_list_length: arg must be list, got %s", args[0].Tag)
	}
	return bytecode.NewInt(int64(args[0].View().Len())), nil
}

// builtinConcatList concatenates two lists into a new list.
func builtinConcatList(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 {
		return bytecode.Value{}, fmt.Errorf("_concat_List: expected 2 args, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagList {
		return bytecode.Value{}, fmt.Errorf("_concat_List: arg 0 must be list, got %s", args[0].Tag)
	}
	if args[1].Tag != bytecode.TagList {
		return bytecode.Value{}, fmt.Errorf("_concat_List: arg 1 must be list, got %s", args[1].Tag)
	}
	a := args[0].AsList()
	b := args[1].AsList()
	result := make([]bytecode.Value, len(a)+len(b))
	copy(result, a)
	copy(result[len(a):], b)
	return bytecode.NewList(result), nil
}
