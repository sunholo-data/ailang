package builtins

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/sunholo-data/ailang/internal/effects/testctx"
	"github.com/sunholo-data/ailang/internal/eval"
)

func TestJsonStrictRegisteredAndPure(t *testing.T) {
	spec, ok := GetSpec("_json_decode_strict")
	require.True(t, ok, "_json_decode_strict not registered")
	assert.True(t, spec.IsPure)
	assert.Equal(t, "", spec.Effect)
	assert.Equal(t, "std/json", spec.Module)
	require.NotNil(t, spec.Metadata)
	assert.Equal(t, "v1.7.0", spec.Metadata.Since)
	assert.Equal(t, StabilityExperimental, spec.Metadata.Stability)
}

func TestJsonStrictDuplicateKeysWithPath(t *testing.T) {
	spec, _ := GetSpec("_json_decode_strict")
	ctx := testctx.NewMockEffContext()

	tests := []struct {
		name     string
		input    string
		wantSub  string
		wantPath string
	}{
		{
			name:     "top-level duplicate",
			input:    `{"a": 1, "b": 2, "a": 3}`,
			wantSub:  `duplicate object key "a"`,
			wantPath: `$.a`,
		},
		{
			name:     "nested object inside array",
			input:    `{"items": [{"x": 1}, {"a": 1, "a": 2}]}`,
			wantSub:  `duplicate object key "a"`,
			wantPath: `$.items[1].a`,
		},
		{
			name:     "escaped key collides with literal key",
			input:    `{"a": 1, "\u0061": 2}`,
			wantSub:  `duplicate object key "a"`,
			wantPath: `$.a`,
		},
		{
			name:     "empty string duplicate key",
			input:    `{"": 1, "": 2}`,
			wantSub:  `duplicate object key ""`,
			wantPath: `$[""]`,
		},
		{
			name:     "key with special chars quoted in path",
			input:    `{"a b": 1, "a b": 2}`,
			wantSub:  `duplicate object key "a b"`,
			wantPath: `$["a b"]`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := spec.Impl(ctx.EffContext, []eval.Value{&eval.StringValue{Value: tc.input}})
			require.NoError(t, err)
			msg := unwrapResultErr(t, res)
			assert.Contains(t, msg, tc.wantSub)
			assert.Contains(t, msg, tc.wantPath)
		})
	}

	// Same key name in distinct sibling objects must be allowed.
	res, err := spec.Impl(ctx.EffContext, []eval.Value{&eval.StringValue{Value: `[{"a":1},{"a":2}]`}})
	require.NoError(t, err)
	assert.Equal(t, "JArray", unwrapResultOk(t, res).(*eval.TaggedValue).CtorName)
}

func TestJsonStrictExactInt64AndNumbers(t *testing.T) {
	spec, _ := GetSpec("_json_decode_strict")
	ctx := testctx.NewMockEffContext()

	// Exact MaxInt64 and MinInt64 stay JInt without float64 rounding.
	for _, tc := range []struct {
		raw  string
		want int
	}{
		{"0", 0},
		{"42", 42},
		{"9223372036854775807", math.MaxInt64},
		{"-9223372036854775808", math.MinInt64},
		{"9007199254740993", 9007199254740993}, // 2^53 + 1 (not exactly representable in float64)
	} {
		res, err := spec.Impl(ctx.EffContext, []eval.Value{&eval.StringValue{Value: tc.raw}})
		require.NoError(t, err)
		tv := unwrapResultOk(t, res).(*eval.TaggedValue)
		assert.Equal(t, "JInt", tv.CtorName, "raw=%s", tc.raw)
		assert.Equal(t, tc.want, tv.Fields[0].(*eval.IntValue).Value, "raw=%s", tc.raw)
	}

	// Float syntax, exponents, -0, and overflow beyond int64 become JNumber.
	for _, raw := range []string{"1.0", "1e3", "-0", "10000000000000000000"} {
		res, err := spec.Impl(ctx.EffContext, []eval.Value{&eval.StringValue{Value: raw}})
		require.NoError(t, err)
		tv := unwrapResultOk(t, res).(*eval.TaggedValue)
		assert.Equal(t, "JNumber", tv.CtorName, "raw=%s", raw)
	}

	// Out-of-range float64 returns Err, never Inf.
	res, err := spec.Impl(ctx.EffContext, []eval.Value{&eval.StringValue{Value: "1e400"}})
	require.NoError(t, err)
	assert.Contains(t, unwrapResultErr(t, res), "out of float64 range")
}

func TestJsonStrictRFC8259Violations(t *testing.T) {
	spec, _ := GetSpec("_json_decode_strict")
	ctx := testctx.NewMockEffContext()

	invalid := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "", "no JSON value"},
		{"whitespace only", "  \t\r\n ", "no JSON value"},
		{"trailing garbage", "1 2", "trailing data at offset 2"},
		{"trailing brace", `{"a":1}}`, "trailing data at offset 7"},
		{"trailing comma array", `[1,2,]`, "unexpected character"},
		{"trailing comma object", `{"a":1,}`, "expected object key"},
		{"leading zero", `01`, "leading zero"},
		{"negative leading zero", `-01`, "leading zero"},
		{"leading plus", `+1`, "unexpected character"},
		{"trailing dot", `1.`, "invalid fraction"},
		{"bad exponent", `1e`, "invalid exponent"},
		{"unescaped control byte", "\"a\x00b\"", "unescaped control character"},
		{"invalid escape", `"\x41"`, "invalid escape"},
		{"lone high surrogate", `"\uD800"`, "lone high UTF-16 surrogate"},
		{"lone low surrogate", `"\uDC00"`, "lone low UTF-16 surrogate"},
		{"invalid utf8", "\"\xff\"", "invalid UTF-8"},
		{"unquoted key", `{a:1}`, "expected object key"},
		{"comment", `/*hi*/ 1`, "unexpected character"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			res, err := spec.Impl(ctx.EffContext, []eval.Value{&eval.StringValue{Value: tc.input}})
			require.NoError(t, err)
			assert.Contains(t, unwrapResultErr(t, res), tc.want)
		})
	}

	// Valid UTF-16 surrogate pair decodes cleanly.
	res, err := spec.Impl(ctx.EffContext, []eval.Value{&eval.StringValue{Value: `"\uD83D\uDE00"`}})
	require.NoError(t, err)
	assert.Equal(t, "😀", unwrapResultOk(t, res).(*eval.TaggedValue).Fields[0].(*eval.StringValue).Value)
}
