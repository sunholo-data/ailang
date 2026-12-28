package vm

// VM-native handlers for Core-5 builtins:
//   - std/datetime IANA timezone + strftime/strptime (__dt_*)
//   - std/json strict RFC 8259 decoder (__json_decode_strict)
//
// Core-integrator registers these in internal/bytecode/builtin_names.go and
// internal/vm/builtins.go. Every handler delegates to internal/builtins so the
// evaluator and VM share one implementation.

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
)

func builtinDtFormatWith(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 || args[0].Tag != bytecode.TagInt || args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_dt_formatWith: expected (int, string)")
	}
	out, err := builtins.FormatDatetimeWith(args[0].Int, args[1].AsString())
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(bytecode.NewString(out)), nil
}

func builtinDtParseFormat(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 || args[0].Tag != bytecode.TagString || args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_dt_parseFormat: expected (string, string)")
	}
	ts, err := builtins.ParseDatetimeFormat(args[0].AsString(), args[1].AsString())
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(bytecode.NewInt(ts)), nil
}

func builtinDtFormatInTimezone(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 3 || args[0].Tag != bytecode.TagInt || args[1].Tag != bytecode.TagString || args[2].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_dt_formatInTimezone: expected (int, string, string)")
	}
	out, err := builtins.FormatDatetimeInTz(args[0].Int, args[1].AsString(), args[2].AsString())
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(bytecode.NewString(out)), nil
}

func builtinDtTzOffsetMs(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 || args[0].Tag != bytecode.TagInt || args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_dt_tzOffsetMs: expected (int, string)")
	}
	off, err := builtins.DatetimeTzOffsetMs(args[0].Int, args[1].AsString())
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(bytecode.NewInt(int64(off))), nil
}

func builtinDtTzAbbrev(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 || args[0].Tag != bytecode.TagInt || args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_dt_tzAbbrev: expected (int, string)")
	}
	abbrev, err := builtins.DatetimeTzAbbrev(args[0].Int, args[1].AsString())
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(bytecode.NewString(abbrev)), nil
}

func builtinDtLocalComponentsInTz(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 || args[0].Tag != bytecode.TagInt || args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_dt_localComponentsInTz: expected (int, string)")
	}
	c, err := builtins.DatetimeLocalComponentsInTz(args[0].Int, args[1].AsString())
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	// Fields MUST be sorted alphabetically for bytecode.NewRecord.
	rec := bytecode.NewRecord([]bytecode.RecordField{
		{Name: "day", Value: bytecode.NewInt(int64(c.Day))},
		{Name: "hour", Value: bytecode.NewInt(int64(c.Hour))},
		{Name: "minute", Value: bytecode.NewInt(int64(c.Minute))},
		{Name: "month", Value: bytecode.NewInt(int64(c.Month))},
		{Name: "offsetMs", Value: bytecode.NewInt(int64(c.OffsetMs))},
		{Name: "second", Value: bytecode.NewInt(int64(c.Second))},
		{Name: "year", Value: bytecode.NewInt(int64(c.Year))},
	})
	return vmResultOk(rec), nil
}

func builtinDtParseInTimezone(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 3 || args[0].Tag != bytecode.TagString || args[1].Tag != bytecode.TagString || args[2].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_dt_parseInTimezone: expected (string, string, string)")
	}
	ts, err := builtins.ParseDatetimeInTz(args[0].AsString(), args[1].AsString(), args[2].AsString())
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(bytecode.NewInt(ts)), nil
}

func builtinJsonDecodeStrict(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 || args[0].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_json_decode_strict: expected (string)")
	}
	val, err := builtins.DecodeJSONStrict[bytecode.Value](args[0].AsString(), vmJSONSink{})
	if err != nil {
		return vmResultErr(err.Error()), nil
	}
	return vmResultOk(val), nil
}
