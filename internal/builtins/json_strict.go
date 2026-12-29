package builtins

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

const jsonStrictMaxDepth = 1024

func init() {
	registerJSONDecodeStrict()
}

func registerJSONDecodeStrict() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/json",
		Name:    "_json_decode_strict",
		NumArgs: 1,
		IsPure:  true,
		Effect:  "",
		Type:    makeJSONDecodeType,
		Impl:    jsonDecodeStrictImpl,
		Metadata: &BuiltinMetadata{
			Description: "Strictly parse an RFC 8259 JSON string, rejecting duplicate object keys and trailing data",
			LongDesc: `Parses a JSON string strictly according to RFC 8259 and converts it to AILANG's Json ADT.
Rejects duplicate object keys at any nesting depth (with the offending JSON key path),
trailing non-whitespace bytes (with byte offset), invalid UTF-8, unescaped control bytes,
lone UTF-16 surrogates, invalid number syntax, and trailing commas.
Preserves exact 64-bit integer numbers using JInt(int) (matching std/json.decode).`,
			Params: []ParamDoc{
				{Name: "input", Description: "JSON string to strictly parse"},
			},
			Returns:   "Result[Json, string] - Ok(Json) on success, Err(message) on violation",
			Since:     "v1.7.0",
			Stability: StabilityExperimental,
			Tags:      []string{"json", "strict", "rfc8259", "parsing", "pure"},
			Category:  "json",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _json_decode_strict: %v", err))
	}
}

func jsonDecodeStrictImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	strVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_json_decode_strict: expected string, got %T", args[0])
	}
	v, err := DecodeJSONStrict[eval.Value](strVal.Value, eval.TaggedJSONSink{})
	if err != nil {
		return wrapErr(err.Error()), nil
	}
	return wrapOk(v), nil
}

// DecodeJSONStrict parses input strictly per RFC 8259 into sink's value representation.
// It rejects duplicate object keys (reporting the offending key path), trailing
// non-whitespace data, invalid UTF-8 / control bytes / lone surrogates, invalid
// number syntax, and trailing commas, while preserving exact int64 numbers via
// eval.JSONNumber.
func DecodeJSONStrict[V any](input string, sink eval.JSONSink[V]) (V, error) {
	var zero V
	p := strictJSONParser[V]{
		src:  input,
		sink: sink,
	}
	if !utf8.ValidString(input) {
		return zero, fmt.Errorf("decodeStrict: invalid UTF-8 input")
	}
	p.skipWS()
	if p.pos >= len(p.src) {
		return zero, fmt.Errorf("decodeStrict: no JSON value found")
	}
	v, err := p.parseValue("$", 0)
	if err != nil {
		return zero, err
	}
	p.skipWS()
	if p.pos < len(p.src) {
		return zero, fmt.Errorf("decodeStrict: trailing data at offset %d", p.pos)
	}
	return v, nil
}

type strictJSONParser[V any] struct {
	src  string
	pos  int
	sink eval.JSONSink[V]
}

func (p *strictJSONParser[V]) skipWS() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *strictJSONParser[V]) parseValue(path string, depth int) (V, error) {
	var zero V
	if depth > jsonStrictMaxDepth {
		return zero, fmt.Errorf("decodeStrict: maximum nesting depth (%d) exceeded at %s", jsonStrictMaxDepth, path)
	}
	p.skipWS()
	if p.pos >= len(p.src) {
		return zero, fmt.Errorf("decodeStrict: unexpected end of input at %s", path)
	}
	switch p.src[p.pos] {
	case '{':
		return p.parseObject(path, depth+1)
	case '[':
		return p.parseArray(path, depth+1)
	case '"':
		s, err := p.parseString()
		if err != nil {
			return zero, err
		}
		return p.sink.String(s), nil
	case 't':
		if strings.HasPrefix(p.src[p.pos:], "true") {
			p.pos += 4
			return p.sink.Bool(true), nil
		}
		return zero, fmt.Errorf("decodeStrict: invalid literal at offset %d", p.pos)
	case 'f':
		if strings.HasPrefix(p.src[p.pos:], "false") {
			p.pos += 5
			return p.sink.Bool(false), nil
		}
		return zero, fmt.Errorf("decodeStrict: invalid literal at offset %d", p.pos)
	case 'n':
		if strings.HasPrefix(p.src[p.pos:], "null") {
			p.pos += 4
			return p.sink.Null(), nil
		}
		return zero, fmt.Errorf("decodeStrict: invalid literal at offset %d", p.pos)
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return p.parseNumber()
	default:
		return zero, fmt.Errorf("decodeStrict: unexpected character %q at offset %d", p.src[p.pos], p.pos)
	}
}

func (p *strictJSONParser[V]) parseObject(path string, depth int) (V, error) {
	var zero V
	p.pos++ // skip '{'
	p.skipWS()
	if p.pos >= len(p.src) {
		return zero, fmt.Errorf("decodeStrict: unexpected end of input in object at %s", path)
	}
	if p.src[p.pos] == '}' {
		p.pos++
		return p.sink.Object(nil, nil), nil
	}

	seen := make(map[string]struct{})
	var keys []string
	var vals []V

	for {
		p.skipWS()
		if p.pos >= len(p.src) {
			return zero, fmt.Errorf("decodeStrict: unexpected end of input in object at %s", path)
		}
		if p.src[p.pos] != '"' {
			return zero, fmt.Errorf("decodeStrict: expected object key string at offset %d", p.pos)
		}
		key, err := p.parseString()
		if err != nil {
			return zero, err
		}
		keyPath := appendJSONObjectPath(path, key)
		if _, dup := seen[key]; dup {
			return zero, fmt.Errorf("decodeStrict: duplicate object key %q at %s", key, keyPath)
		}
		seen[key] = struct{}{}

		p.skipWS()
		if p.pos >= len(p.src) || p.src[p.pos] != ':' {
			return zero, fmt.Errorf("decodeStrict: expected ':' after key %q at offset %d", key, p.pos)
		}
		p.pos++ // skip ':'

		val, err := p.parseValue(keyPath, depth)
		if err != nil {
			return zero, err
		}
		keys = append(keys, key)
		vals = append(vals, val)

		p.skipWS()
		if p.pos >= len(p.src) {
			return zero, fmt.Errorf("decodeStrict: unexpected end of input in object at %s", path)
		}
		switch p.src[p.pos] {
		case ',':
			p.pos++
		case '}':
			p.pos++
			return p.sink.Object(keys, vals), nil
		default:
			return zero, fmt.Errorf("decodeStrict: expected ',' or '}' in object at offset %d", p.pos)
		}
	}
}

func (p *strictJSONParser[V]) parseArray(path string, depth int) (V, error) {
	var zero V
	p.pos++ // skip '['
	p.skipWS()
	if p.pos >= len(p.src) {
		return zero, fmt.Errorf("decodeStrict: unexpected end of input in array at %s", path)
	}
	if p.src[p.pos] == ']' {
		p.pos++
		return p.sink.Array(nil), nil
	}

	var elems []V
	for i := 0; ; i++ {
		elemPath := fmt.Sprintf("%s[%d]", path, i)
		val, err := p.parseValue(elemPath, depth)
		if err != nil {
			return zero, err
		}
		elems = append(elems, val)

		p.skipWS()
		if p.pos >= len(p.src) {
			return zero, fmt.Errorf("decodeStrict: unexpected end of input in array at %s", path)
		}
		switch p.src[p.pos] {
		case ',':
			p.pos++
		case ']':
			p.pos++
			return p.sink.Array(elems), nil
		default:
			return zero, fmt.Errorf("decodeStrict: expected ',' or ']' in array at offset %d", p.pos)
		}
	}
}

func (p *strictJSONParser[V]) parseString() (string, error) {
	p.pos++ // skip opening '"'
	var b strings.Builder
	start := p.pos

	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if c == '"' {
			if b.Len() == 0 {
				s := p.src[start:p.pos]
				p.pos++
				return s, nil
			}
			b.WriteString(p.src[start:p.pos])
			p.pos++
			return b.String(), nil
		}
		if c < 0x20 {
			return "", fmt.Errorf("decodeStrict: unescaped control character 0x%02x in string at offset %d", c, p.pos)
		}
		if c == '\\' {
			b.WriteString(p.src[start:p.pos])
			p.pos++
			if p.pos >= len(p.src) {
				return "", fmt.Errorf("decodeStrict: unexpected end of input in string escape at offset %d", p.pos)
			}
			esc := p.src[p.pos]
			p.pos++
			switch esc {
			case '"', '\\', '/':
				b.WriteByte(esc)
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'u':
				r, err := p.parseHex4()
				if err != nil {
					return "", err
				}
				if utf16.IsSurrogate(r) {
					if r >= 0xDC00 {
						return "", fmt.Errorf("decodeStrict: lone low UTF-16 surrogate \\u%04x at offset %d", r, p.pos)
					}
					if p.pos+2 > len(p.src) || p.src[p.pos] != '\\' || p.src[p.pos+1] != 'u' {
						return "", fmt.Errorf("decodeStrict: lone high UTF-16 surrogate \\u%04x at offset %d", r, p.pos)
					}
					p.pos += 2
					r2, err := p.parseHex4()
					if err != nil {
						return "", err
					}
					if r2 < 0xDC00 || r2 > 0xDFFF {
						return "", fmt.Errorf("decodeStrict: invalid low UTF-16 surrogate \\u%04x at offset %d", r2, p.pos)
					}
					b.WriteRune(utf16.DecodeRune(r, r2))
				} else {
					b.WriteRune(r)
				}
			default:
				return "", fmt.Errorf("decodeStrict: invalid escape sequence \\%c at offset %d", esc, p.pos-1)
			}
			start = p.pos
			continue
		}
		p.pos++
	}
	return "", fmt.Errorf("decodeStrict: unterminated string")
}

func (p *strictJSONParser[V]) parseHex4() (rune, error) {
	if p.pos+4 > len(p.src) {
		return 0, fmt.Errorf("decodeStrict: truncated \\uXXXX escape at offset %d", p.pos)
	}
	hex := p.src[p.pos : p.pos+4]
	v, err := strconv.ParseUint(hex, 16, 16)
	if err != nil {
		return 0, fmt.Errorf("decodeStrict: invalid \\uXXXX escape %q at offset %d", hex, p.pos)
	}
	p.pos += 4
	return rune(v), nil
}

func (p *strictJSONParser[V]) parseNumber() (V, error) {
	var zero V
	start := p.pos

	// Optional leading minus.
	if p.src[p.pos] == '-' {
		p.pos++
		if p.pos >= len(p.src) {
			return zero, fmt.Errorf("decodeStrict: invalid number at offset %d", start)
		}
	}

	// Integer part: '0' or [1-9][0-9]*.
	if p.src[p.pos] == '0' {
		p.pos++
		if p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			return zero, fmt.Errorf("decodeStrict: leading zero in number at offset %d", start)
		}
	} else if p.src[p.pos] >= '1' && p.src[p.pos] <= '9' {
		p.pos++
		for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			p.pos++
		}
	} else {
		return zero, fmt.Errorf("decodeStrict: invalid number at offset %d", start)
	}

	// Optional fraction part.
	if p.pos < len(p.src) && p.src[p.pos] == '.' {
		p.pos++
		fracStart := p.pos
		for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			p.pos++
		}
		if p.pos == fracStart {
			return zero, fmt.Errorf("decodeStrict: invalid fraction in number at offset %d", start)
		}
	}

	// Optional exponent part.
	if p.pos < len(p.src) && (p.src[p.pos] == 'e' || p.src[p.pos] == 'E') {
		p.pos++
		if p.pos < len(p.src) && (p.src[p.pos] == '+' || p.src[p.pos] == '-') {
			p.pos++
		}
		expStart := p.pos
		for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			p.pos++
		}
		if p.pos == expStart {
			return zero, fmt.Errorf("decodeStrict: invalid exponent in number at offset %d", start)
		}
	}

	raw := p.src[start:p.pos]
	isInt, i, f, err := eval.JSONNumber(json.Number(raw))
	if err != nil {
		return zero, fmt.Errorf("decodeStrict: %s", err.Error())
	}
	if isInt {
		return p.sink.Int(i), nil
	}
	return p.sink.Float(f), nil
}

func appendJSONObjectPath(base, key string) string {
	if isSimpleJSONIdent(key) {
		return base + "." + key
	}
	var b strings.Builder
	b.WriteString(base)
	b.WriteString("[")
	b.WriteString(strconv.Quote(key))
	b.WriteByte(']')
	return b.String()
}

func isSimpleJSONIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isAlpha {
			return false
		}
		if !isAlpha && !isDigit {
			return false
		}
	}
	return true
}
