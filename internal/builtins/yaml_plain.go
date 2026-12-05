package builtins

// std/yaml.encodePlain: the same block document as encode, but keys and
// strings are written plain (unquoted) wherever std/yaml.decode reads the
// plain text back as the same string. Design:
// design_docs/implemented/v1_0_0/m-std-yaml-plain-encode.md.
//
// encode's dialect (D6 of m-std-yaml-encode) is frozen and untouched. The
// plain dialect is a pure rewrite of encode's output: std/yaml.ail calls
// encode, then hands the canonical text to _yaml_plain_restyle. Taking a
// string keeps this a string -> string builtin, so the VM runs it through the
// generic bridge and evaluator and VM emit the same bytes by construction.

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

func init() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module: "std/yaml", Name: "_yaml_plain_restyle", NumArgs: 1, IsPure: true,
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.String()).Returns(T.App("Result", T.String(), T.String())).Build()
		},
		Impl: yamlPlainRestyleImpl,
		Metadata: &BuiltinMetadata{
			Description: "Rewrite std/yaml.encode output with plain keys and strings where they round-trip",
			LongDesc: `Takes the canonical always-quoted YAML that std/yaml.encode produces and re-emits the
same document with each key and string unquoted exactly when std/yaml.decode reads the plain
text back as the same string in every block position; otherwise it keeps encode's double-quoted
form. Layout, key order, numbers and indentation are encode's. Input that is not encode's dialect
returns Err. Called by std/yaml.encodePlain; not meant to be called directly.`,
			Params:    []ParamDoc{{Name: "canonical", Description: "YAML text produced by std/yaml.encode"}},
			Returns:   "Result[string, string] - Ok(YAML string) or Err(error message)",
			Examples:  []Example{{Code: `_yaml_plain_restyle("\"title\": \"Fysik A\"\n\"on\": \"true\"\n")`, Description: `Returns Ok("title: Fysik A\non: \"true\"\n")`}},
			SeeAlso:   []string{"std/yaml.encodePlain", "std/yaml.encode"},
			Since:     "v1.0.0",
			Stability: StabilityStable,
			Tags:      []string{"yaml", "encoding", "data", "result"},
			Category:  "yaml",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _yaml_plain_restyle: %v", err))
	}
}

func yamlPlainRestyleImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	sv, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_yaml_plain_restyle: expected string, got %T", args[0])
	}
	out, err := restyleYAMLPlain(sv.Value)
	if err != nil {
		return wrapErr(err.Error()), nil
	}
	return wrapOk(&eval.StringValue{Value: out}), nil
}

// restyleYAMLPlain parses encode's canonical output back into the Json value
// it was emitted from (order and duplicate keys intact: yaml.Node keeps both)
// and emits it again through encode's own emitter with the plain writer.
func restyleYAMLPlain(canonical string) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(canonical), &doc); err != nil {
		return "", fmt.Errorf("yaml encodePlain: input is not encode output: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 {
		return "", fmt.Errorf("yaml encodePlain: input is not encode output: expected one document")
	}
	value, err := canonicalYAMLToJSONValue(doc.Content[0])
	if err != nil {
		return "", fmt.Errorf("yaml encodePlain: input is not encode output: %w", err)
	}
	var buf strings.Builder
	if err := emitYAML(value, &buf, 0, newPlainYAMLWriter()); err != nil {
		return "", fmt.Errorf("yaml encodePlain: %w", err)
	}
	buf.WriteByte('\n')
	return buf.String(), nil
}

func jsonADT(ctor string, fields ...eval.Value) *eval.TaggedValue {
	return &eval.TaggedValue{ModulePath: "std/json", TypeName: "Json", CtorName: ctor, Fields: fields}
}

// canonicalYAMLToJSONValue reads encode's dialect only: double-quoted keys and
// strings, plain null/true/false and numbers, block collections, [] and {}.
// Anything else is an error, never a guess.
func canonicalYAMLToJSONValue(n *yaml.Node) (eval.Value, error) {
	if (n.Kind == yaml.SequenceNode || n.Kind == yaml.MappingNode) && len(n.Content) > 0 && n.Style&yaml.FlowStyle != 0 {
		return nil, fmt.Errorf("line %d: non-empty flow collection", n.Line)
	}
	switch n.Kind {
	case yaml.SequenceNode:
		items := make([]eval.Value, len(n.Content))
		for i, child := range n.Content {
			v, err := canonicalYAMLToJSONValue(child)
			if err != nil {
				return nil, err
			}
			items[i] = v
		}
		return jsonADT("JArray", &eval.ListValue{Elements: items}), nil
	case yaml.MappingNode:
		pairs := make([]eval.Value, 0, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode || k.Style != yaml.DoubleQuotedStyle {
				return nil, fmt.Errorf("line %d: key is not a double-quoted string", k.Line)
			}
			v, err := canonicalYAMLToJSONValue(n.Content[i+1])
			if err != nil {
				return nil, err
			}
			pairs = append(pairs, &eval.RecordValue{Fields: map[string]eval.Value{
				"key": &eval.StringValue{Value: k.Value}, "value": v,
			}})
		}
		return jsonADT("JObject", &eval.ListValue{Elements: pairs}), nil
	case yaml.ScalarNode:
		if n.Style == yaml.DoubleQuotedStyle {
			return jsonADT("JString", &eval.StringValue{Value: n.Value}), nil
		}
		if n.Style != 0 {
			return nil, fmt.Errorf("line %d: unexpected scalar style", n.Line)
		}
		switch n.ShortTag() {
		case "!!null":
			return jsonADT("JNull"), nil
		case "!!bool":
			return jsonADT("JBool", &eval.BoolValue{Value: n.Value == "true"}), nil
		case "!!int":
			// encode writes JInt (and an integer JNumber payload) as decimal
			// digits; only text that re-emits identically is accepted.
			i, err := strconv.ParseInt(n.Value, 10, 64)
			if err != nil || strconv.FormatInt(i, 10) != n.Value {
				return nil, fmt.Errorf("line %d: integer %q is not encode's form", n.Line, n.Value)
			}
			return jsonADT("JInt", &eval.IntValue{Value: int(i)}), nil
		case "!!float":
			// encode writes FormatFloatSyntax; only text that re-emits
			// identically is accepted.
			f, err := strconv.ParseFloat(n.Value, 64)
			if err != nil || eval.FormatFloatSyntax(f) != n.Value {
				return nil, fmt.Errorf("line %d: number %q is not encode's form", n.Line, n.Value)
			}
			return jsonADT("JNumber", &eval.FloatValue{Value: f}), nil
		}
		return nil, fmt.Errorf("line %d: unexpected plain scalar %q", n.Line, n.Value)
	}
	return nil, fmt.Errorf("line %d: unexpected node kind %d", n.Line, n.Kind)
}

// newPlainYAMLWriter writes s plain when yamlPlainSafe(s), else as encode
// would (double-quoted). Answers are memoised for the one document.
func newPlainYAMLWriter() yamlStringWriter {
	seen := make(map[string]bool)
	return func(s string, buf *strings.Builder) {
		safe, ok := seen[s]
		if !ok {
			safe = yamlPlainSafe(s)
			seen[s] = safe
		}
		if safe {
			buf.WriteString(s)
			return
		}
		writeYAMLString(s, buf)
	}
}

// plainYAMLContexts are every block position encode's layout can put a key
// or string in. Each pairs a YAML document holding the plain text at "%s"
// with the JSON std/yaml.decode must produce, where "%s" is the text's JSON
// string. The first-in-document rows are the strictest form of each
// position (document markers and directives only matter at column 0).
var plainYAMLContexts = []struct{ yaml, json string }{
	{"%s", "%s"},                    // whole document
	{"k: %s", `{"k":%s}`},           // mapping value
	{"%s: 0", `{%s:0}`},             // mapping key
	{"- %s", `[%s]`},                // sequence item
	{"- - %s", `[[%s]]`},            // nested sequence item
	{"- %s: 0", `[{%s:0}]`},         // first key of a mapping in a sequence
	{"k:\n  %s: 0", `{"k":{%s:0}}`}, // nested mapping key
}

// yamlPlainSafe is the quoting rule, a pure function of the text: s is
// written plain exactly when it is a non-empty single line of printable
// characters (nothing encode would escape) and std/yaml.decode reads the
// plain text back as the same string in every position above. Everything the
// resolver reads as another type (true, null, ~, 42, 1e3, .inf, 0x1F),
// indicators (- , ? , : , # , & * ! | > ' " % @ `), surrounding spaces,
// merge keys and document markers fail the decode check and stay quoted.
// Dates pass: std/yaml decodes a timestamp as its text.
func yamlPlainSafe(s string) bool {
	if s == "" || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		// Controls, tab and line breaks, C1 (incl. NEL), U+2028/9, BOM and
		// the noncharacters writeYAMLString escapes.
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) || r == 0x2028 || r == 0x2029 || r == 0xfeff || r == 0xfffe || r == 0xffff {
			return false
		}
	}
	quoted, err := json.Marshal(s)
	if err != nil {
		return false
	}
	for _, c := range plainYAMLContexts {
		got, err := yamlToJSONText(fmt.Sprintf(c.yaml, s))
		if err != nil || got != fmt.Sprintf(c.json, quoted) {
			return false
		}
	}
	return true
}
