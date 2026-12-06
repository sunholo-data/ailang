package builtins

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/sunholo-data/ailang/internal/eval"
)

// An unquoted date or timestamp decodes as the string exactly as written
// (sunholo/filecrm, v0.64.1): yaml.v3 tags it !!timestamp, and json.Marshal of
// the resulting time.Time printed "2026-12-03T00:00:00Z".
func TestYAMLToJSON_TimestampsKeepSourceText(t *testing.T) {
	cases := []struct {
		name, input, want string
	}{
		{"date only", "date: 2026-12-03\n", `{"date":"2026-12-03"}`},
		{"offset timestamp", "at: 2026-12-03T10:00:00+05:00\n", `{"at":"2026-12-03T10:00:00+05:00"}`},
		{"Z timestamp", "at: 2026-12-03T10:00:00Z\n", `{"at":"2026-12-03T10:00:00Z"}`},
		{"fractional seconds", "at: 2001-12-14t21:59:43.10-05:00\n", `{"at":"2001-12-14t21:59:43.10-05:00"}`},
		{"space separated", "at: 2001-12-14 21:59:43.10\n", `{"at":"2001-12-14 21:59:43.10"}`},
		{"quoted date unchanged", "date: \"2026-12-03\"\n", `{"date":"2026-12-03"}`},
		{"single quoted date unchanged", "date: '2026-12-03'\n", `{"date":"2026-12-03"}`},
		{"explicit tag", "date: !!timestamp 2026-12-03\n", `{"date":"2026-12-03"}`},
		{"explicit tag on quoted text", "date: !!timestamp '2026-12-03T10:00:00+05:00'\n", `{"date":"2026-12-03T10:00:00+05:00"}`},
		{"top level", "2026-12-03\n", `"2026-12-03"`},
		{"in sequence", "- 2026-12-03\n- 2026-12-04T08:00:00Z\n", `["2026-12-03","2026-12-04T08:00:00Z"]`},
		{"in flow mapping", "{a: 2026-12-03, b: x}\n", `{"a":"2026-12-03","b":"x"}`},
		{"filecrm report", "account: Tryg\nevidence:\n  - date: 2026-12-03\n", `{"account":"Tryg","evidence":[{"date":"2026-12-03"}]}`},
		{"key", "2026-12-03: shipped\n", `{"2026-12-03":"shipped"}`},
		{"alias", "a: &d 2026-01-01\nb: *d\n", `{"a":"2026-01-01","b":"2026-01-01"}`},
		{"merge", "base: &b {since: 2026-01-01}\nx: {<<: *b}\n", `{"base":{"since":"2026-01-01"},"x":{"since":"2026-01-01"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, expectYAMLOk(t, callYAMLToJSON(t, tc.input)))
		})
	}
}

func TestYAMLToJSON_InvalidExplicitTimestampIsErr(t *testing.T) {
	msg := expectYAMLErr(t, callYAMLToJSON(t, "d: !!timestamp hello\n"))
	require.Equal(t, "yaml: cannot decode !!str `hello` as a !!timestamp", msg)
}

// decode -> encode keeps the date text (the encode half is std/yaml.encode).
func TestYAMLTimestampDecodeEncodeRoundTrip(t *testing.T) {
	src := "account: Tryg\nevidence:\n  - date: 2026-12-03\n    at: 2026-12-03T10:00:00+05:00\n"
	jsonText := expectYAMLOk(t, callYAMLToJSON(t, src))
	decoded, err := jsonDecodeImpl(nil, []eval.Value{&eval.StringValue{Value: jsonText}})
	require.NoError(t, err)
	value := decoded.(*eval.TaggedValue).Fields[0]
	out := expectYAMLOk(t, callYAMLEncode(t, value))
	require.Equal(t, "\"account\": \"Tryg\"\n\"evidence\":\n  - \"date\": \"2026-12-03\"\n    \"at\": \"2026-12-03T10:00:00+05:00\"\n", out)
	require.NotContains(t, out, "T00:00:00Z")
}

// yaml.v3 errors already start with "yaml: "; the prefix appears once (#2146).
func TestYAMLToJSON_ErrorPrefixOnce(t *testing.T) {
	for _, input := range []string{"ports: [80, 443\n", "a: 1\na: 2\n", "<<: 1\n", "x: .nan\n", "? [a, b]\n: c\n", "a: !!int nope\n", "\tx: 1\n"} {
		t.Run(input, func(t *testing.T) {
			msg := expectYAMLErr(t, callYAMLToJSON(t, input))
			require.True(t, strings.HasPrefix(msg, "yaml: "), msg)
			require.NotContains(t, msg, "yaml: yaml:")
		})
	}
	require.Equal(t, "yaml: line 1: did not find expected ',' or ']'", expectYAMLErr(t, callYAMLToJSON(t, "ports: [80, 443\n")))
}
