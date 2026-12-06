package builtins

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// std/yaml is a thin bridge: it parses a YAML string with gopkg.in/yaml.v3 and
// re-emits it as a JSON string via encoding/json. Callers hand the result to
// std/json.decode to obtain the shared Json ADT. Keeping the bridge in one pure
// builtin (string -> string) means std/yaml.decode is pure AILANG composition
// with zero additional Go surface. The library is pure Go and WASM-portable.

func init() {
	registerYAMLToJSON()
}

func registerYAMLToJSON() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/yaml",
		Name:    "_yaml_to_json",
		NumArgs: 1,
		IsPure:  true,
		Type:    makeYAMLToJSONType,
		Impl:    yamlToJSONImpl,
		Metadata: &BuiltinMetadata{
			Description: "Convert YAML to JSON preserving mapping document order",
			LongDesc: `Parses a YAML document with gopkg.in/yaml.v3 and re-emits it as a JSON string.
Mapping keys retain document order. Merges insert inherited keys at the merge position;
explicit keys override merged keys, and earlier merge sources win conflicts.
The output is intended to be handed to std/json.decode to obtain the Json ADT.
Only the first document of a multi-document stream is read. A scalar mapping key
decodes as the string it was written with, whatever its YAML type: 1: gives "1",
0x1F: gives "0x1F", True: gives "True", ~: gives "~". Two keys with the same text,
or a sequence or mapping used as a key, return Err. NaN/Inf float values return Err.
A timestamp (unquoted 2026-12-03, or an explicit !!timestamp) decodes as the string
exactly as written; it is never reformatted.
Returns Result[string, string] - Ok(jsonString) on success, Err(message) on failure.`,
			Params: []ParamDoc{
				{Name: "input", Description: "YAML string to convert"},
			},
			Returns: "Result[string, string] - Ok(JSON string) on success, Err(error message) on failure",
			Examples: []Example{
				{Code: `_yaml_to_json("a: 1\nb: [x, y]\n")`, Description: `Returns Ok("{\"a\":1,\"b\":[\"x\",\"y\"]}")`},
				{Code: `_yaml_to_json("")`, Description: `Returns Ok("null")`},
				{Code: `_yaml_to_json("1: a\n")`, Description: `Returns Ok("{\"1\":\"a\"}") — a scalar key is its source text`},
			},
			SeeAlso:   []string{"std/yaml.decode", "std/json.decode"},
			Since:     "v0.30.0",
			Stability: StabilityStable,
			Tags:      []string{"yaml", "parsing", "data", "result"},
			Category:  "yaml",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _yaml_to_json: %v", err))
	}
}

func makeYAMLToJSONType() types.Type {
	T := types.NewBuilder()
	// Type signature: string -> Result[string, string]
	resultType := T.App("Result", T.String(), T.String())
	return T.Func(T.String()).Returns(resultType).Build()
}

// GetYAMLToJSONImpl exports the implementation for legacy registry integration.
func GetYAMLToJSONImpl() EffectImpl {
	return yamlToJSONImpl
}

func yamlToJSONImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	sv, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_yaml_to_json: expected string, got %T", args[0])
	}

	b, err := yamlToJSONText(sv.Value)
	if err != nil {
		return wrapErr(err.Error()), nil
	}
	return wrapOk(&eval.StringValue{Value: b}), nil
}

// yamlToJSONText is the whole decode bridge as a plain Go function: the
// builtin above and encodePlain's quoting oracle (yaml_plain.go) share it, so
// "decodes back to the same string" means exactly what std/yaml.decode does.
func yamlToJSONText(src string) (string, error) {
	// Parse only the first document, retaining mapping pairs in source order.
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(src), &node); err != nil {
		return "", yamlError(err)
	}
	// A timestamp decodes as the text it was written with (see keepTimestampText).
	if err := keepTimestampText(&node); err != nil {
		return "", yamlError(err)
	}
	// A scalar mapping key decodes as the text it was written with (see scalarKeysAsText).
	if err := scalarKeysAsText(&node); err != nil {
		return "", yamlError(err)
	}
	// Keep yaml.v3's validation, including duplicate keys, cyclic aliases and its
	// excessive-alias expansion guard. This value is never used for emission.
	var validated interface{}
	if err := node.Decode(&validated); err != nil {
		return "", yamlError(err)
	}
	if _, err := json.Marshal(validated); err != nil {
		return "", fmt.Errorf("yaml: cannot represent as JSON: %s", err)
	}
	b, err := orderedYAMLJSON(&node)
	if err != nil {
		return "", yamlError(err)
	}
	return string(b), nil
}

// yamlError prefixes a decode error with "yaml: " exactly once. yaml.v3's own
// errors already start with "yaml: "; wrapping them again printed
// "yaml: yaml: line 1: ..." (#2146 item 3).
func yamlError(err error) error {
	return fmt.Errorf("yaml: %s", strings.TrimPrefix(err.Error(), "yaml: "))
}

// keepTimestampText retags every !!timestamp scalar as !!str so it decodes as
// the text it was written with. yaml.v3 resolves an unquoted 2026-12-03 to
// !!timestamp and decodes it as time.Time, which json.Marshal prints as
// "2026-12-03T00:00:00Z": a value change the quoted "2026-12-03" never had.
// JSON has no date type, so the source text is the value: date-only stays
// date-only and an offset stays as written. Implicit and explicit tags are
// treated alike, keys included. An explicit !!timestamp that does not parse
// as one stays an error. Aliases share their anchor's node, so they follow.
func keepTimestampText(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode && n.ShortTag() == "!!timestamp" {
		var check interface{}
		if err := n.Decode(&check); err != nil {
			return err
		}
		n.Tag = "!!str"
	}
	for _, child := range n.Content {
		if err := keepTimestampText(child); err != nil {
			return err
		}
	}
	return nil
}

// scalarKeysAsText makes every scalar mapping key a !!str with its source
// text, so `1:`, `0x1F:`, `True:` and `~:` decode as "1", "0x1F", "True" and
// "~" (m-std-yaml-scalar-keys). The source text agrees with yaml.v3's own key
// identity: its duplicate check compares key text, so `1:` beside `"1":`
// stays an error and `1:` beside `01:` stays two keys. A sequence or mapping
// key is an error. Merge keys (`<<`) are left alone.
//
// Unlike keepTimestampText this never mutates a key node: it replaces the
// slot with a copy. An anchored key can be aliased as a value (`&k 1: a` then
// `b: *k`), and that value must stay the number 1.
func scalarKeysAsText(n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		for i := 0; i < len(n.Content); i += 2 {
			key, err := scalarKeyAsText(n.Content[i])
			if err != nil {
				return err
			}
			n.Content[i] = key
		}
	}
	// Alias nodes carry no Content: their targets are visited where defined.
	for _, child := range n.Content {
		if err := scalarKeysAsText(child); err != nil {
			return err
		}
	}
	return nil
}

func scalarKeyAsText(k *yaml.Node) (*yaml.Node, error) {
	target := k
	for target.Kind == yaml.AliasNode && target.Alias != nil {
		target = target.Alias
	}
	switch target.Kind {
	case yaml.ScalarNode:
		if k.Kind == yaml.ScalarNode && (k.Tag == "!!merge" || k.ShortTag() == "!!str") {
			return k, nil
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: target.Value, Line: k.Line, Column: k.Column}, nil
	case yaml.SequenceNode:
		return nil, fmt.Errorf("line %d: a mapping key must be a scalar, not a sequence", k.Line)
	case yaml.MappingNode:
		return nil, fmt.Errorf("line %d: a mapping key must be a scalar, not a mapping", k.Line)
	}
	return k, nil
}

// orderedYAMLJSON uses maps only for membership; output follows Node.Content.
// yaml.v3 validation above bounds alias expansion before this traversal.
func orderedYAMLJSON(n *yaml.Node) ([]byte, error) {
	var out bytes.Buffer
	if err := writeOrderedYAMLJSON(&out, n); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func writeOrderedYAMLJSON(out *bytes.Buffer, n *yaml.Node) error {
	switch n.Kind {
	case 0:
		out.WriteString("null")
	case yaml.DocumentNode:
		return writeOrderedYAMLJSON(out, n.Content[0])
	case yaml.AliasNode:
		return writeOrderedYAMLJSON(out, n.Alias)
	case yaml.MappingNode:
		pairs, err := orderedYAMLPairs(n)
		if err != nil {
			return err
		}
		out.WriteByte('{')
		for i, pair := range pairs {
			if i > 0 {
				out.WriteByte(',')
			}
			key, _ := json.Marshal(pair.key)
			out.Write(key)
			out.WriteByte(':')
			if err := writeOrderedYAMLJSON(out, pair.value); err != nil {
				return err
			}
		}
		out.WriteByte('}')
	case yaml.SequenceNode:
		out.WriteByte('[')
		for i, child := range n.Content {
			if i > 0 {
				out.WriteByte(',')
			}
			if err := writeOrderedYAMLJSON(out, child); err != nil {
				return err
			}
		}
		out.WriteByte(']')
	default:
		var value interface{}
		if err := n.Decode(&value); err != nil {
			return err
		}
		// A YAML float (resolved !!float: "1.0", "1e3", "!!float 3") keeps
		// float syntax, so std/json reads JNumber; json.Marshal would print
		// a whole float as "1" and it would come back as JInt. YAML's own
		// !!int stays digits (JInt when it fits int64).
		if f, ok := value.(float64); ok {
			out.WriteString(eval.FormatFloatSyntax(f))
			return nil
		}
		scalar, err := json.Marshal(value)
		if err != nil {
			return err
		}
		out.Write(scalar)
	}
	return nil
}

type yamlJSONPair struct {
	key   string
	value *yaml.Node
}

func orderedYAMLPairs(n *yaml.Node) ([]yamlJSONPair, error) {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if n.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("map merge requires map or sequence of maps as the value")
	}
	explicit := make(map[string]bool)
	for i := 0; i < len(n.Content); i += 2 {
		k := n.Content[i]
		if k.Tag == "!!merge" {
			continue
		}
		var key interface{}
		if err := k.Decode(&key); err != nil {
			return nil, err
		}
		text, ok := key.(string)
		if !ok {
			return nil, fmt.Errorf("cannot represent as JSON: non-string mapping key")
		}
		if explicit[text] {
			return nil, fmt.Errorf("mapping key %q already defined", text)
		}
		explicit[text] = true
	}
	var pairs []yamlJSONPair
	seen := make(map[string]bool)
	for i := 0; i < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Tag != "!!merge" {
			var key string
			if err := k.Decode(&key); err != nil {
				return nil, err
			}
			pairs = append(pairs, yamlJSONPair{key, v})
			continue
		}
		for v.Kind == yaml.AliasNode {
			v = v.Alias
		}
		sources := []*yaml.Node{v}
		if v.Kind == yaml.SequenceNode {
			sources = v.Content
		}
		for _, source := range sources {
			merged, err := orderedYAMLPairs(source)
			if err != nil {
				return nil, err
			}
			for _, pair := range merged {
				if !explicit[pair.key] && !seen[pair.key] {
					pairs = append(pairs, pair)
					seen[pair.key] = true
				}
			}
		}
	}
	return pairs, nil
}
