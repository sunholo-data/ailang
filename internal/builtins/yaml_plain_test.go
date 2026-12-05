package builtins

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/sunholo-data/ailang/internal/eval"
)

// encodePlain as std/yaml.ail composes it: encode, then restyle.
func encodePlainForTest(t *testing.T, v eval.Value) string {
	t.Helper()
	canonical, err := EncodeYAML(v)
	require.NoError(t, err)
	result, err := yamlPlainRestyleImpl(nil, []eval.Value{&eval.StringValue{Value: canonical}})
	require.NoError(t, err)
	return expectYAMLOk(t, result)
}

// plainYAMLCorpus is adversarial: every YAML reserved word and case variant,
// numeric and date lookalikes, indicators in every position, whitespace,
// controls, line breaks and unicode.
var plainYAMLCorpus = []string{
	// reserved words (YAML 1.2 core and YAML 1.1 leftovers)
	"true", "True", "TRUE", "false", "False", "FALSE", "null", "Null", "NULL", "~",
	"yes", "Yes", "YES", "no", "No", "NO", "on", "On", "ON", "off", "Off", "OFF", "y", "Y", "n", "N",
	// numeric lookalikes
	"0", "42", "-1", "+1", "-0", "1.0", "-0.0", "1e3", "1E3", "1e+300", ".5", "-.5", "5.", ".inf", "-.Inf", "+.INF",
	".nan", ".NaN", "0x1F", "0o17", "0b101", "012", "08", "1_000", "1:20", "190:20:30", "1e", "1e+", "1 2", "0.1.2", "Infinity", "NaN",
	// dates and timestamps
	"2026-12-03", "2026-12-03T10:00:00+05:00", "2026-12-03T10:00:00Z", "2001-12-14t21:59:43.10-05:00",
	"2001-12-14 21:59:43.10", "2026-13-45", "2026-1-3", "12:30",
	// indicators and structure
	"a: b", "a:b", "a:", ":a", ":", "#x", "a #b", "a#b", "- a", "-", "--", "---", "...", "--- a", "-a",
	"? a", "?", "?a", "&a", "*a", "!a", "!!str", "|", ">", "|-", "'a'", "\"a\"", "a'b", "a\"b", "it's",
	"%YAML", "%", "@a", "`a", "[a]", "{a}", "[", "]", "{", "}", "a,b", "a, b", "a]", "a}", "<<", "=", "a\\b",
	"key: value # c", "http://x.y/z?a=1#frag", "C:\\path\\to", "a - b", "a: ", "a :b", "a ? b",
	// whitespace, controls, line breaks
	"", " ", "  ", " lead", "trail ", "a  b", "a\nb", "\n", "a\tb", "\t", "\r", "a\r\nb", "\x00", "\x7f", "\x1b[0m",
	"\u0085", "\u2028", "\u2029", "\ufeff", "\ufffe", "\uffff", "a\u00a0b", "\u00a0",
	// unicode
	"é", "Fysik A", "日本語", "🎉 party", "Ελληνικά", "مرحبا", "e\u0301",
	// lengths around the 1024-character simple-key limit
	strings.Repeat("x", 1023), strings.Repeat("x", 1024), strings.Repeat("y", 1500),
}

// The contract: decode(encodePlain(j)) == decode(encode(j)) == j, byte for
// byte in the ordered JSON, with every corpus string as a key, a value, a
// sequence item and inside nested collections.
func TestYAMLEncodePlainRoundTripCorpus(t *testing.T) {
	for _, s := range plainYAMLCorpus {
		t.Run(strconv.Quote(s), func(t *testing.T) {
			values := []eval.Value{
				makeJString(s),
				makeJObject([]eval.Value{makeKV(s, makeJString(s))}),
				makeJArray([]eval.Value{makeJString(s), makeJArray([]eval.Value{makeJString(s)})}),
				makeJObject([]eval.Value{
					makeKV("first", makeJString(s)),
					makeKV(s, makeJObject([]eval.Value{makeKV(s, makeJArray([]eval.Value{makeJString(s)}))})),
					makeKV("list", makeJArray([]eval.Value{makeJObject([]eval.Value{makeKV(s, makeJString(s)), makeKV("z", makeJString(s))})})),
				}),
			}
			for _, v := range values {
				canonical, err := EncodeYAML(v)
				require.NoError(t, err)
				plain := encodePlainForTest(t, v)
				want, err := yamlToJSONText(canonical)
				require.NoError(t, err)
				got, err := yamlToJSONText(plain)
				require.NoError(t, err, "plain output must decode:\n%s", plain)
				require.Equal(t, want, got, "plain output:\n%s", plain)
			}
			// And the string itself comes back.
			decoded := expectYAMLOk(t, callYAMLToJSON(t, encodePlainForTest(t, makeJString(s))))
			result, err := jsonDecodeImpl(nil, []eval.Value{&eval.StringValue{Value: decoded}})
			require.NoError(t, err)
			require.Equal(t, s, result.(*eval.TaggedValue).Fields[0].(*eval.TaggedValue).Fields[0].(*eval.StringValue).Value)
		})
	}
}

// Which strings go plain is pinned for the cases a reader cares about.
func TestYAMLEncodePlainQuotingRule(t *testing.T) {
	plain := []string{"Fysik A", "a:b", "a#b", "-a", "it's", "a, b", "é", "日本語", "🎉 party", "a\\b",
		"http://x.y/z?a=1#frag", "2026-12-03", "2026-12-03T10:00:00+05:00", "yes", "on", "1:20", "Infinity", "NaN", "e\u0301"}
	quoted := []string{"", " ", " lead", "trail ", "true", "True", "FALSE", "null", "NULL", "~", "42", "-1", "1.0",
		"1e3", ".inf", ".nan", "0x1F", "0o17", "012", "1_000", "a: b", "#x", "a #b", "- a", "-", "---", "...", "? a",
		"&a", "*a", "!a", "|", ">", "'a'", "\"a\"", "%YAML", "@a", "`a", "[a]", "{a}", "<<", "a:", ":", "a\nb", "a\tb",
		"\u0085", "\u2028", "\ufeff", strings.Repeat("x", 1500)}
	for _, s := range plain {
		require.True(t, yamlPlainSafe(s), "%q should be plain", s)
		require.Equal(t, s+"\n", encodePlainForTest(t, makeJString(s)), "%q", s)
	}
	for _, s := range quoted {
		require.False(t, yamlPlainSafe(s), "%q should be quoted", s)
		want, err := EncodeYAML(makeJString(s))
		require.NoError(t, err)
		require.Equal(t, want, encodePlainForTest(t, makeJString(s)), "%q keeps encode's quoted form", s)
	}
}

func TestYAMLEncodePlainFixtures(t *testing.T) {
	cases := []struct {
		name  string
		value eval.Value
		want  string
	}{
		{"scalars", makeJArray([]eval.Value{makeJNull(), makeJBool(true), jsonADT("JInt", &eval.IntValue{Value: 7}), makeJNumberFloat(1), makeJNumberFloat(math.Copysign(0, -1)), makeJNumberFloat(1e300), makeJString("x")}),
			"- null\n- true\n- 7\n- 1.0\n- -0.0\n- 1e+300\n- x\n"},
		{"empty collections", makeJObject([]eval.Value{makeKV("a", makeJArray(nil)), makeKV("b", makeJObject(nil))}), "a: []\nb: {}\n"},
		{"key order and duplicates", makeJObject([]eval.Value{makeKV("z", makeJNull()), makeKV("a", makeJString("1")), makeKV("z", makeJBool(false))}),
			"z: null\na: \"1\"\nz: false\n"},
		{"filecrm", makeJObject([]eval.Value{
			makeKV("account", makeJString("Tryg")),
			makeKV("evidence", makeJArray([]eval.Value{makeJObject([]eval.Value{makeKV("date", makeJString("2026-12-03")), makeKV("note", makeJString("Renewal: signed"))})})),
		}), "account: Tryg\nevidence:\n  - date: 2026-12-03\n    note: \"Renewal: signed\"\n"},
		{"nested", makeJObject([]eval.Value{makeKV("items", makeJArray([]eval.Value{
			makeJObject([]eval.Value{makeKV("x", makeJNumberFloat(1)), makeKV("y", makeJArray([]eval.Value{makeJArray([]eval.Value{makeJString("v")}), makeJObject(nil)}))}),
			makeJArray([]eval.Value{makeJBool(false), makeJNull()}),
		}))}), "items:\n  - x: 1.0\n    y:\n      - - v\n      - {}\n  - - false\n    - null\n"},
		{"long key stays explicit and quoted", makeJObject([]eval.Value{makeKV(strings.Repeat("k", 1100), makeJString("v"))}),
			"? \"" + strings.Repeat("k", 1100) + "\"\n: v\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := encodePlainForTest(t, tc.value)
			require.Equal(t, tc.want, got)
			for i := 0; i < 10; i++ {
				require.Equal(t, got, encodePlainForTest(t, tc.value))
			}
		})
	}
}

// A one-field edit is a one-line diff: decode a hand-written file, change
// one value, encodePlain, and only that line differs.
func TestYAMLEncodePlainOneLineDiff(t *testing.T) {
	src := "account: Tryg\nowner: Anna Berg\nevidence:\n  - date: 2026-12-03\n    kind: call\n  - date: 2026-12-04T09:30:00+01:00\n    kind: email\nstatus: open\n"
	decoded, err := jsonDecodeImpl(nil, []eval.Value{&eval.StringValue{Value: expectYAMLOk(t, callYAMLToJSON(t, src))}})
	require.NoError(t, err)
	value := decoded.(*eval.TaggedValue).Fields[0]
	require.Equal(t, src, encodePlainForTest(t, value), "an untouched file re-encodes byte for byte")
	pairs := value.(*eval.TaggedValue).Fields[0].(*eval.ListValue).Elements
	pairs[3].(*eval.RecordValue).Fields["value"] = makeJString("closed")
	require.Equal(t, strings.Replace(src, "status: open", "status: closed", 1), encodePlainForTest(t, value))
}

// The restyler reads encode's dialect only; anything else is Err, not a guess.
func TestYAMLPlainRestyleRejectsNonCanonical(t *testing.T) {
	for _, input := range []string{"a: b\n", "\"a\": 'b'\n", "\"a\": !!str b\n", "\"a\": |\n  b\n", "\"a\": [1]\n", "\"a\": yes\n", "\"a\": 99999999999999999999\n", "[1\n"} {
		result, err := yamlPlainRestyleImpl(nil, []eval.Value{&eval.StringValue{Value: input}})
		require.NoError(t, err)
		require.Contains(t, expectYAMLErr(t, result), "yaml encodePlain: input is not encode output", input)
	}
}

func TestYAMLPlainRestyleRegistration(t *testing.T) {
	spec, ok := GetSpec("_yaml_plain_restyle")
	require.True(t, ok)
	require.True(t, spec.IsPure)
	require.Empty(t, spec.Effect)
	require.Equal(t, "std/yaml", spec.Module)
	require.Equal(t, 1, spec.NumArgs)
	require.Equal(t, "string -> Result[string, string]", spec.Type().String())
}

// With no strings to unquote, encodePlain is encode byte for byte: every
// number form encode writes is accepted and re-emitted unchanged.
func TestYAMLEncodePlainNumbersMatchEncode(t *testing.T) {
	var items []eval.Value
	for _, f := range []float64{0, math.Copysign(0, -1), 42, 42.5, 1e-6, 1e-7, 1e20, 1e21, math.SmallestNonzeroFloat64, math.MaxFloat64, -math.MaxFloat64} {
		items = append(items, makeJNumberFloat(f))
	}
	for _, i := range []int{0, -1, 9007199254740993, math.MaxInt64, math.MinInt64} {
		items = append(items, jsonADT("JInt", &eval.IntValue{Value: i}))
		items = append(items, jsonADT("JNumber", &eval.IntValue{Value: i})) // WASM-bridge payload
	}
	v := makeJArray(items)
	want, err := EncodeYAML(v)
	require.NoError(t, err)
	require.Equal(t, want, encodePlainForTest(t, v))
}

// TST-YAMLKEY-07: scalar-looking keys stay quoted in both encoders (a file
// AILANG writes means the same to readers that see `1:` as an int key), and
// now that decode reads such keys as text, both forms round-trip.
func TestYAMLEncodeScalarLookingKeysStayQuoted(t *testing.T) {
	obj := makeJObject([]eval.Value{makeKV("1", makeJString("a")), makeKV("true", makeJString("b")), makeKV("~", makeJString("c"))})
	canonical, err := EncodeYAML(obj)
	require.NoError(t, err)
	require.Equal(t, "\"1\": \"a\"\n\"true\": \"b\"\n\"~\": \"c\"\n", canonical)
	plain := encodePlainForTest(t, obj)
	require.Equal(t, "\"1\": a\n\"true\": b\n\"~\": c\n", plain)
	for _, src := range []string{canonical, plain, "1: a\ntrue: b\n~: c\n"} {
		require.Equal(t, `{"1":"a","true":"b","~":"c"}`, expectYAMLOk(t, callYAMLToJSON(t, src)))
	}
}
