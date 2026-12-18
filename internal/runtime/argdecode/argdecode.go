// Package argdecode converts JSON arguments to AILANG eval.Value types
package argdecode

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// DecodeError represents an argument decoding error
type DecodeError struct {
	Expected string // Expected type (pretty-printed)
	Got      string // JSON value received
	Reason   string // Human-readable reason
}

func (e *DecodeError) Error() string {
	return fmt.Sprintf("ARG_DECODE_MISMATCH: expected %s, got %s\n  %s", e.Expected, e.Got, e.Reason)
}

// DecodeJSON converts a JSON string to an eval.Value based on the expected type
// Supports: null→(), number→int, string, bool, array→list, object→record
// Constraint: Only handles simple, non-polymorphic types for v0.1.0
func DecodeJSON(jsonStr string, expectedType types.Type) (eval.Value, error) {
	return DecodeJSONWithAliases(jsonStr, expectedType, nil)
}

// AliasLookup expands a named type (`type Args = {…}`) to its definition.
// The entry module's interface provides it (iface.GetTypeAlias).
//
// It is handed the TCon, not a bare name: the alias a name expands to is the
// one its defining module declares (M-V1-NOMINAL-TYPE-IDENTITY).
type AliasLookup func(con *types.TCon) (types.Type, bool)

// DecodeJSONWithAliases is DecodeJSON for a parameter type that may name type
// aliases, at the top level or nested in records and lists. Without the
// lookup, `func main(a: Args)` failed with "unsupported type constructor: Args"
// while the same record written inline decoded (stapledons_godot, 2026-10-01).
func DecodeJSONWithAliases(jsonStr string, expectedType types.Type, aliases AliasLookup) (eval.Value, error) {
	d := decoder{aliases: aliases}
	if con, ok := d.expand(expectedType).(*types.TCon); ok && isStdJsonCon(con) {
		val, err := eval.DecodeJSON[eval.Value](jsonStr, eval.TaggedJSONSink{})
		if err != nil {
			return nil, fmt.Errorf("invalid JSON: %w", err)
		}
		return val, nil
	}
	raw, err := unmarshalWithNumbers(jsonStr)
	if err != nil {
		return nil, err
	}
	return d.value(raw, expectedType)
}

// isStdJsonCon reports whether con names std/json.Json (or an unqualified
// "Json" in unit tests), rejecting user-defined `type Json = ...` in other
// modules (nominal identity).
func isStdJsonCon(con *types.TCon) bool {
	return con.Name == "Json" && (con.Module == "" || con.Module == "std/json")
}

func unmarshalWithNumbers(jsonStr string) (interface{}, error) {
	dec := json.NewDecoder(strings.NewReader(jsonStr))
	dec.UseNumber()
	var raw interface{}
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	var extra interface{}
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("invalid JSON: trailing data after JSON value")
	}
	return raw, nil
}

type decoder struct {
	aliases AliasLookup
}

// maxAliasHops bounds alias chains (`type A = B; type B = …`) so a cyclic
// declaration fails instead of looping.
const maxAliasHops = 32

// expand follows alias names to a non-alias type.
func (d decoder) expand(t types.Type) types.Type {
	for hops := 0; hops < maxAliasHops; hops++ {
		con, ok := t.(*types.TCon)
		if !ok || d.aliases == nil {
			return t
		}
		target, ok := d.aliases(con)
		if !ok {
			return t
		}
		t = target
	}
	return t
}

// value recursively converts JSON values to eval.Value
func (d decoder) value(raw interface{}, expectedType types.Type) (eval.Value, error) {
	switch typ := d.expand(expectedType).(type) {
	case *types.TCon:
		// Check for unit type
		if typ.Name == "Unit" || typ.Name == "unit" || typ.Name == "()" {
			if raw == nil {
				return &eval.UnitValue{}, nil
			}
			return nil, &DecodeError{
				Expected: "()",
				Got:      fmt.Sprintf("%v", raw),
				Reason:   "expected null for unit type",
			}
		}
		if isStdJsonCon(typ) {
			return decodeRawToJsonADT(raw)
		}
		// Handle other TCon cases
		switch typ.Name {
		case "Int", "int":
			return decodeInt(raw)
		case "Float", "float":
			return decodeFloat(raw)
		case "String", "string":
			return decodeString(raw)
		case "Bool", "bool":
			return decodeBool(raw)
		default:
			return nil, fmt.Errorf("unsupported type constructor: %s (supported: scalars, Json, list[T], records and record type aliases — consider declaring a record type alias)", typ.Name)
		}

	case *types.TList:
		return d.list(raw, typ.Element)

	case *types.TApp:
		// The checker writes `list[T]` as TApp{list, [T]} (DX-17), so this is
		// the case every real list parameter takes; TList above is the legacy
		// spelling. Any other constructor stays unsupported — no guessing.
		if elem, ok := types.AsList(typ); ok {
			return d.list(raw, elem)
		}
		return nil, fmt.Errorf("unsupported type for argument decoding: %s (only list[T], records and scalars decode from JSON)", typ)

	case *types.TRecord:
		return d.record(raw, typ.Fields)

	case *types.TRecord2:
		if typ.Row == nil {
			return d.record(raw, nil)
		}
		if typ.Row.Tail != nil {
			return nil, fmt.Errorf("unsupported type for argument decoding: open record %s", typ)
		}
		return d.record(raw, typ.Row.Labels)

	case *types.TVar2:
		// Type variable - try to infer from JSON structure
		// For v0.1.0, we'll do simple inference
		switch v := raw.(type) {
		case nil:
			return &eval.UnitValue{}, nil
		case json.Number:
			if n, ok := parseExactJSONInt(v); ok {
				return &eval.IntValue{Value: n}, nil
			}
			return decodeFloat(v)
		case float64:
			if n, ok := parseExactFloatInt(v); ok {
				return &eval.IntValue{Value: n}, nil
			}
			return &eval.FloatValue{Value: v}, nil
		case string:
			return &eval.StringValue{Value: v}, nil
		case bool:
			return &eval.BoolValue{Value: v}, nil
		case []interface{}:
			// Default to [int] for now
			return d.list(raw, &types.TCon{Name: "int"})
		case map[string]interface{}:
			// Can't infer record type from type variable alone
			return nil, fmt.Errorf("cannot infer record type from JSON object with polymorphic type")
		default:
			return nil, fmt.Errorf("cannot infer type from JSON value: %v", raw)
		}

	default:
		return nil, fmt.Errorf("unsupported type for argument decoding: %T", expectedType)
	}
}

func parseExactJSONInt(n json.Number) (int, bool) {
	s := string(n)
	if idx, err := strconv.Atoi(s); err == nil {
		return idx, true
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || !r.IsInt() || !r.Num().IsInt64() {
		return 0, false
	}
	if idx, err := strconv.Atoi(r.Num().String()); err == nil {
		return idx, true
	}
	return 0, false
}

func parseExactFloatInt(f float64) (int, bool) {
	limit := math.Ldexp(1, strconv.IntSize-1)
	if math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f || f < -limit || f >= limit {
		return 0, false
	}
	return int(f), true
}

func decodeInt(raw interface{}) (eval.Value, error) {
	switch v := raw.(type) {
	case json.Number:
		n, ok := parseExactJSONInt(v)
		if !ok {
			return nil, &DecodeError{
				Expected: "int",
				Got:      string(v),
				Reason:   "expected exact integer within int range (got fractional or out-of-range JSON number)",
			}
		}
		return &eval.IntValue{Value: n}, nil
	case float64:
		n, ok := parseExactFloatInt(v)
		if !ok {
			return nil, &DecodeError{
				Expected: "int",
				Got:      fmt.Sprintf("%v", v),
				Reason:   "expected exact integer within int range (got fractional, non-finite, or out-of-range float)",
			}
		}
		return &eval.IntValue{Value: n}, nil
	default:
		return nil, &DecodeError{
			Expected: "int",
			Got:      fmt.Sprintf("%v (%T)", raw, raw),
			Reason:   "expected JSON number for int type",
		}
	}
}

func decodeFloat(raw interface{}) (eval.Value, error) {
	switch v := raw.(type) {
	case json.Number:
		f, err := v.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, &DecodeError{
				Expected: "float",
				Got:      string(v),
				Reason:   "JSON number out of float64 range",
			}
		}
		return &eval.FloatValue{Value: f}, nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, &DecodeError{
				Expected: "float",
				Got:      fmt.Sprintf("%v", v),
				Reason:   "expected finite JSON number for float type",
			}
		}
		return &eval.FloatValue{Value: v}, nil
	default:
		return nil, &DecodeError{
			Expected: "float",
			Got:      fmt.Sprintf("%v (%T)", raw, raw),
			Reason:   "expected JSON number for float type",
		}
	}
}

func decodeString(raw interface{}) (eval.Value, error) {
	switch v := raw.(type) {
	case string:
		return &eval.StringValue{Value: v}, nil
	default:
		return nil, &DecodeError{
			Expected: "string",
			Got:      fmt.Sprintf("%v (%T)", raw, raw),
			Reason:   "expected JSON string",
		}
	}
}

func decodeBool(raw interface{}) (eval.Value, error) {
	switch v := raw.(type) {
	case bool:
		return &eval.BoolValue{Value: v}, nil
	default:
		return nil, &DecodeError{
			Expected: "bool",
			Got:      fmt.Sprintf("%v (%T)", raw, raw),
			Reason:   "expected JSON boolean",
		}
	}
}

// decodeRawToJsonADT converts an already-unmarshaled JSON value (from
// unmarshalWithNumbers) into a std/json.Json ADT using eval.TaggedJSONSink and
// eval.JSONNumber. Object keys are sorted lexicographically for deterministic
// evaluation.
func decodeRawToJsonADT(raw interface{}) (eval.Value, error) {
	sink := eval.TaggedJSONSink{}
	switch v := raw.(type) {
	case nil:
		return sink.Null(), nil
	case bool:
		return sink.Bool(v), nil
	case json.Number:
		isInt, i, f, err := eval.JSONNumber(v)
		if err != nil {
			return nil, fmt.Errorf("invalid JSON: %w", err)
		}
		if isInt {
			return sink.Int(i), nil
		}
		return sink.Float(f), nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("invalid JSON: non-finite number %v", v)
		}
		return sink.Float(v), nil
	case string:
		return sink.String(v), nil
	case []interface{}:
		elems := make([]eval.Value, len(v))
		for i, elem := range v {
			ev, err := decodeRawToJsonADT(elem)
			if err != nil {
				return nil, err
			}
			elems[i] = ev
		}
		return sink.Array(elems), nil
	case map[string]interface{}:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		vals := make([]eval.Value, len(keys))
		for i, k := range keys {
			ev, err := decodeRawToJsonADT(v[k])
			if err != nil {
				return nil, err
			}
			vals[i] = ev
		}
		return sink.Object(keys, vals), nil
	default:
		return nil, fmt.Errorf("unsupported JSON value of type %T", raw)
	}
}

func (d decoder) list(raw interface{}, elemType types.Type) (eval.Value, error) {
	arr, ok := raw.([]interface{})
	if !ok {
		return nil, &DecodeError{
			Expected: fmt.Sprintf("[%s]", elemType),
			Got:      fmt.Sprintf("%v (%T)", raw, raw),
			Reason:   "expected JSON array for list type",
		}
	}

	elements := make([]eval.Value, len(arr))
	for i, elem := range arr {
		val, err := d.value(elem, elemType)
		if err != nil {
			return nil, fmt.Errorf("list element %d: %w", i, err)
		}
		elements[i] = val
	}

	return &eval.ListValue{Elements: elements}, nil
}

func (d decoder) record(raw interface{}, fieldTypes map[string]types.Type) (eval.Value, error) {
	obj, ok := raw.(map[string]interface{})
	if !ok {
		return nil, &DecodeError{
			Expected: "record {...}",
			Got:      fmt.Sprintf("%v (%T)", raw, raw),
			Reason:   "expected JSON object for record type",
		}
	}

	fields := make(map[string]eval.Value)

	// Check all expected fields are present
	for fieldName, fieldType := range fieldTypes {
		jsonVal, exists := obj[fieldName]
		if !exists {
			return nil, &DecodeError{
				Expected: fmt.Sprintf("record with field '%s'", fieldName),
				Got:      fmt.Sprintf("object missing field '%s'", fieldName),
				Reason:   fmt.Sprintf("required field '%s' not found in JSON", fieldName),
			}
		}

		val, err := d.value(jsonVal, fieldType)
		if err != nil {
			return nil, fmt.Errorf("field '%s': %w", fieldName, err)
		}
		fields[fieldName] = val
	}

	return &eval.RecordValue{Fields: fields}, nil
}

// DecodeJSONUntyped converts a JSON string to an eval.Value structurally,
// WITHOUT a target type: objects become records, arrays become lists,
// integral numbers become ints (else floats), null becomes unit.
//
// Consumers that know the parameter type should prefer DecodeJSON (it
// resolves int-vs-float and unit intent from the type). This variant exists
// for hosts that have values but no type context — first user: the WASM
// bridge (cmd/wasm callExport), whose JS arguments previously supported only
// scalars ("unsupported argument type: object"). AILANG records are
// structural, so runtime application unifies these values directly.
//
// Known limits (same spirit as DecodeJSON v0.1.0): JSON arrays always decode
// to lists (never tuples), and integral floats decode to ints — a float-typed
// parameter receiving 5 (not 5.0) fails at application, matching the existing
// scalar heuristic in the WASM bridge.
func DecodeJSONUntyped(jsonStr string) (eval.Value, error) {
	raw, err := unmarshalWithNumbers(jsonStr)
	if err != nil {
		return nil, err
	}
	return decodeUntyped(raw)
}

func decodeUntyped(raw interface{}) (eval.Value, error) {
	switch v := raw.(type) {
	case nil:
		return &eval.UnitValue{}, nil
	case bool:
		return &eval.BoolValue{Value: v}, nil
	case json.Number:
		s := string(v)
		if !strings.ContainsAny(s, ".eE") {
			if n, ok := parseExactJSONInt(v); ok {
				return &eval.IntValue{Value: n}, nil
			}
		}
		if n, ok := parseExactJSONInt(v); ok {
			return &eval.IntValue{Value: n}, nil
		}
		return decodeFloat(v)
	case float64:
		if n, ok := parseExactFloatInt(v); ok {
			return &eval.IntValue{Value: n}, nil
		}
		return &eval.FloatValue{Value: v}, nil
	case string:
		return &eval.StringValue{Value: v}, nil
	case []interface{}:
		elems := make([]eval.Value, 0, len(v))
		for i, e := range v {
			ev, err := decodeUntyped(e)
			if err != nil {
				return nil, fmt.Errorf("array element %d: %w", i, err)
			}
			elems = append(elems, ev)
		}
		return &eval.ListValue{Elements: elems}, nil
	case map[string]interface{}:
		fields := make(map[string]eval.Value, len(v))
		for k, e := range v {
			ev, err := decodeUntyped(e)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", k, err)
			}
			fields[k] = ev
		}
		return &eval.RecordValue{Fields: fields}, nil
	default:
		return nil, fmt.Errorf("unsupported JSON value of type %T", raw)
	}
}
