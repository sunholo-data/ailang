package builtins

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// m-std-yaml-scalar-keys: a scalar mapping key decodes as the string it was
// written with, whatever type the YAML resolver gives it.

// TST-YAMLKEY-01: filecrm's repro decodes, key order kept.
func TestYAMLKeys_FilecrmRepro(t *testing.T) {
	got := expectYAMLOk(t, callYAMLToJSON(t, "lane:\n  1: \"Advance\"\n  2: \"Research\"\n"))
	assert.Equal(t, `{"lane":{"1":"Advance","2":"Research"}}`, got)
}

// yamlKeyCorpus: each scalar kind the resolver knows, block and flow.
var yamlKeyCorpus = []struct{ yaml, want string }{
	{"1: a\n", `{"1":"a"}`},
	{"01: a\n", `{"01":"a"}`},
	{"0x1F: a\n", `{"0x1F":"a"}`},
	{"0o17: a\n", `{"0o17":"a"}`},
	{"-1: a\n", `{"-1":"a"}`},
	{"1.0: a\n", `{"1.0":"a"}`},
	{"1e3: a\n", `{"1e3":"a"}`},
	{".inf: a\n", `{".inf":"a"}`},
	{"-.Inf: a\n", `{"-.Inf":"a"}`},
	{".nan: a\n", `{".nan":"a"}`},
	{"true: a\n", `{"true":"a"}`},
	{"True: a\n", `{"True":"a"}`},
	{"~: a\n", `{"~":"a"}`},
	{"null: a\n", `{"null":"a"}`},
	{"? \n: a\n", `{"":"a"}`},
	{"2026-12-03: a\n", `{"2026-12-03":"a"}`},
	{"!!int 7: a\n", `{"7":"a"}`},
	{"{1: a, true: b, ~: c}\n", `{"1":"a","true":"b","~":"c"}`},
	{"1: a\n01: b\n", `{"1":"a","01":"b"}`},
	{"- 1: a\n- 2: {3: b}\n", `[{"1":"a"},{"2":{"3":"b"}}]`},
}

// TST-YAMLKEY-02: each key is its exact source text.
func TestYAMLKeys_SourceText(t *testing.T) {
	for _, tc := range yamlKeyCorpus {
		t.Run(strconv.Quote(tc.yaml), func(t *testing.T) {
			assert.Equal(t, tc.want, expectYAMLOk(t, callYAMLToJSON(t, tc.yaml)))
		})
	}
}

// TST-YAMLKEY-03: a collision is never resolved silently; merges unchanged.
func TestYAMLKeys_CollisionsStayErr(t *testing.T) {
	for _, src := range []string{
		"1: a\n\"1\": b\n",
		"true: a\n\"true\": b\n",
		"~: a\n\"~\": b\n",
		"null: a\n'null': b\n",
		"x: &k 1\n? *k\n: y\n\"1\": z\n",
	} {
		t.Run(strconv.Quote(src), func(t *testing.T) {
			assert.Contains(t, expectYAMLErr(t, callYAMLToJSON(t, src)), "already defined")
		})
	}
	t.Run("merge: explicit wins", func(t *testing.T) {
		got := expectYAMLOk(t, callYAMLToJSON(t, "<<: {1: x, 2: z}\n1: y\n"))
		assert.Equal(t, `{"2":"z","1":"y"}`, got)
	})
	t.Run("merge via alias", func(t *testing.T) {
		got := expectYAMLOk(t, callYAMLToJSON(t, "base: &b {1: x}\nother:\n  <<: *b\n  2: y\n"))
		assert.Equal(t, `{"base":{"1":"x"},"other":{"1":"x","2":"y"}}`, got)
	})
}

// TST-YAMLKEY-04: anchored and aliased keys follow the rule; the aliased
// value keeps its own type.
func TestYAMLKeys_AnchorsAndAliases(t *testing.T) {
	assert.Equal(t, `{"1":"a","b":1}`, expectYAMLOk(t, callYAMLToJSON(t, "&k 1: a\nb: *k\n")))
	assert.Equal(t, `{"x":1,"1":"y"}`, expectYAMLOk(t, callYAMLToJSON(t, "x: &k 1\n? *k\n: y\n")))
	assert.Equal(t, `{"x":true,"true":"y"}`, expectYAMLOk(t, callYAMLToJSON(t, "x: &k true\n? *k\n: y\n")))
}

// TST-YAMLKEY-05: a collection key fails with a readable message.
func TestYAMLKeys_CollectionKeyIsErr(t *testing.T) {
	cases := []struct{ yaml, kind string }{
		{"? [a, b]\n: c\n", "sequence"},
		{"? {a: 1}\n: c\n", "mapping"},
		{"x: &s [a]\n? *s\n: c\n", "sequence"},
		{"outer:\n  ? [a]\n  : c\n", "sequence"},
	}
	for _, tc := range cases {
		t.Run(strconv.Quote(tc.yaml), func(t *testing.T) {
			msg := expectYAMLErr(t, callYAMLToJSON(t, tc.yaml))
			assert.Contains(t, msg, "mapping key must be a scalar, not a "+tc.kind)
			assert.Contains(t, msg, "line ")
			assert.NotContains(t, msg, "interface")
			assert.Regexp(t, `^yaml: [^y]`, msg, "one yaml: prefix")
		})
	}
}

// TST-YAMLKEY-06: values are untouched.
func TestYAMLKeys_ValuesUnchanged(t *testing.T) {
	assert.Equal(t, `{"x":1}`, expectYAMLOk(t, callYAMLToJSON(t, "x: 1\n")))
	assert.Equal(t, `{"x":true}`, expectYAMLOk(t, callYAMLToJSON(t, "x: true\n")))
	assert.Equal(t, `{"x":null}`, expectYAMLOk(t, callYAMLToJSON(t, "x: ~\n")))
	assert.Equal(t, `{"x":1.0}`, expectYAMLOk(t, callYAMLToJSON(t, "x: 1.0\n")))
	expectYAMLErr(t, callYAMLToJSON(t, "x: .nan\n"))
	expectYAMLErr(t, callYAMLToJSON(t, "1: .inf\n"))
}

// TST-YAMLKEY-09: deterministic (run with -count=20 as well).
func TestYAMLKeys_Deterministic(t *testing.T) {
	for _, tc := range yamlKeyCorpus {
		first := expectYAMLOk(t, callYAMLToJSON(t, tc.yaml))
		for i := 0; i < 20; i++ {
			require.Equal(t, first, expectYAMLOk(t, callYAMLToJSON(t, tc.yaml)), "%q", tc.yaml)
		}
	}
}
