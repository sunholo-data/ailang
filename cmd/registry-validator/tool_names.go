// M-EXT-AUTHOR-DX M3 (v0.20.1): provider-safe tool name validation.
//
// Anthropic Bedrock + Google Vertex AI accept only `[A-Za-z0-9_]{1,128}` at
// the tools[].custom.name validator. Dotted aliases like "ctx.execute" pass
// Anthropic direct + OpenAI + AI-Studio + OpenRouter but fail loudly on
// Bedrock and Vertex — the v0.18.1 incident class this gate closes.
//
// validateToolNames is called from handlePublish; describeBadName + the two
// suggestSafeName modes are referenced in the rejection error so the
// AI-correction loop has a precise signal to act on.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// safeToolNamePattern matches strings that Anthropic Bedrock + Vertex AI
// accept at the tools[].custom.name validator. Dots, dashes, colons, and
// anything else outside [A-Za-z0-9_] are rejected. Non-empty + ≤128 chars.
var safeToolNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,128}$`)

// providedToolsStartPattern locates the opening `[` of a `provided_tools` list.
var providedToolsStartPattern = regexp.MustCompile(`\bprovided_tools\s*[:=]\s*\[`)

// onDescribeToolsStartPattern locates an `on_describe_tools:` field in ExtensionHooks.
var onDescribeToolsStartPattern = regexp.MustCompile(`\bon_describe_tools\s*:`)

// describeToolsFuncPattern locates a function whose return type is `[ToolSchema]` or `[ToolSpec]`.
var describeToolsFuncPattern = regexp.MustCompile(`->\s*\[\s*Tool(?:Schema|Spec)\s*\][^{]*\{`)

// validateToolNames walks every .ail file in dir and extracts advertised
// tool names from:
//
//   - `provided_tools: ["A", "B"]` literals (the [string] field of ExtensionHooks)
//   - ToolSchema / ToolSpec record literals carrying `name: "X"` alongside a
//     schema sibling (`parameters`, `input_schema`, or `inputSchema`)
//   - Record literals with `name: "X"` inside `on_describe_tools` expressions
//     or functions returning `[ToolSchema]` / `[ToolSpec]`
//
// Arbitrary record literals with a `name:` field (zip entries, ODF styles,
// spreadsheet sheets, HTTP headers, test fixtures, Authority titles) are NOT
// scanned as tool names.
//
// Returns (allNames, firstBadName, reason). If firstBadName == "" the
// package is provider-safe; otherwise the bad name + a human-readable
// reason are returned for the error message.
func validateToolNames(dir string) (allNames []string, firstBadName string, reason string) {
	seen := make(map[string]bool)
	addName := func(name string) {
		if name == "" || strings.Contains(name, "${") || seen[name] {
			return
		}
		seen[name] = true
		allNames = append(allNames, name)
	}

	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".ail") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		src := stripLineComments(string(data))

		// Pass 1: provided_tools: [ "A", "B", ... ]
		for _, loc := range providedToolsStartPattern.FindAllStringIndex(src, -1) {
			openIdx := loc[1] - 1 // points at '['
			closeIdx := findMatchingDelimiter(src, openIdx, '[', ']')
			if closeIdx < 0 {
				continue
			}
			for _, s := range extractStringLiterals(src[openIdx+1 : closeIdx]) {
				addName(s)
			}
		}

		// Pass 2: ToolSchema / ToolSpec record literals anywhere in the file.
		// A record literal is a tool schema when it has a plain string `name`
		// field AND a schema sibling (`parameters`, `input_schema`, or `inputSchema`).
		scanRecordLiterals(src, func(fields map[string]recordField) {
			nameField, ok := fields["name"]
			if !ok || !nameField.hasStr {
				return
			}
			if _, ok := fields["parameters"]; ok {
				addName(nameField.strVal)
				return
			}
			if _, ok := fields["input_schema"]; ok {
				addName(nameField.strVal)
				return
			}
			if _, ok := fields["inputSchema"]; ok {
				addName(nameField.strVal)
				return
			}
		})

		// Pass 3a: record literals inside `on_describe_tools: <expr>` values.
		for _, loc := range onDescribeToolsStartPattern.FindAllStringIndex(src, -1) {
			expr := extractFieldValueExpr(src, loc[1])
			scanRecordLiterals(expr, func(fields map[string]recordField) {
				if _, isKV := fields["value"]; isKV {
					return
				}
				if nameField, ok := fields["name"]; ok && nameField.hasStr {
					addName(nameField.strVal)
				}
			})
		}

		// Pass 3b: record literals inside functions returning `[ToolSchema]` / `[ToolSpec]`.
		for _, loc := range describeToolsFuncPattern.FindAllStringIndex(src, -1) {
			openIdx := loc[1] - 1 // points at '{'
			closeIdx := findMatchingDelimiter(src, openIdx, '{', '}')
			if closeIdx < 0 {
				continue
			}
			scanRecordLiterals(src[openIdx+1:closeIdx], func(fields map[string]recordField) {
				if _, isKV := fields["value"]; isKV {
					return
				}
				if nameField, ok := fields["name"]; ok && nameField.hasStr {
					addName(nameField.strVal)
				}
			})
		}

		return nil
	})

	for _, name := range allNames {
		if !safeToolNamePattern.MatchString(name) {
			return allNames, name, describeBadName(name)
		}
	}
	return allNames, "", ""
}

type recordField struct {
	hasStr bool
	strVal string
}

// stripLineComments replaces `-- ...` line comments outside string literals
// with spaces, preserving newlines.
func stripLineComments(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	inStr := false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inStr {
			b.WriteByte(ch)
			if ch == '\\' && i+1 < len(src) {
				i++
				b.WriteByte(src[i])
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		if ch == '"' {
			inStr = true
			b.WriteByte(ch)
			continue
		}
		if ch == '-' && i+1 < len(src) && src[i+1] == '-' {
			for i < len(src) && src[i] != '\n' {
				b.WriteByte(' ')
				i++
			}
			if i < len(src) {
				b.WriteByte('\n')
			}
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

// findMatchingDelimiter returns the index of closeCh matching openCh at openIdx,
// ignoring delimiters inside double-quoted string literals. Returns -1 if unmatched.
func findMatchingDelimiter(src string, openIdx int, openCh, closeCh byte) int {
	if openIdx < 0 || openIdx >= len(src) || src[openIdx] != openCh {
		return -1
	}
	depth := 0
	inStr := false
	for i := openIdx; i < len(src); i++ {
		ch := src[i]
		if inStr {
			if ch == '\\' && i+1 < len(src) {
				i++
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		if ch == '"' {
			inStr = true
			continue
		}
		if ch == openCh {
			depth++
		} else if ch == closeCh {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// extractFieldValueExpr returns the expression starting at startIdx up to the
// next `,` or `}` at delimiter depth 0 (outside strings).
func extractFieldValueExpr(src string, startIdx int) string {
	brace, bracket, paren := 0, 0, 0
	inStr := false
	for i := startIdx; i < len(src); i++ {
		ch := src[i]
		if inStr {
			if ch == '\\' && i+1 < len(src) {
				i++
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case '{':
			brace++
		case '}':
			if brace == 0 && bracket == 0 && paren == 0 {
				return src[startIdx:i]
			}
			if brace > 0 {
				brace--
			}
		case '[':
			bracket++
		case ']':
			if bracket > 0 {
				bracket--
			}
		case '(':
			paren++
		case ')':
			if paren > 0 {
				paren--
			}
		case ',':
			if brace == 0 && bracket == 0 && paren == 0 {
				return src[startIdx:i]
			}
		}
	}
	return src[startIdx:]
}

// extractStringLiterals returns all double-quoted string literals in src
// (with basic escape decoding for `\"` and `\\`).
func extractStringLiterals(src string) []string {
	var out []string
	for i := 0; i < len(src); i++ {
		if src[i] != '"' {
			continue
		}
		val, nextIdx, ok := readStringLiteral(src, i)
		if !ok {
			break
		}
		out = append(out, val)
		i = nextIdx - 1
	}
	return out
}

// readStringLiteral reads a double-quoted string starting at src[start] == '"'.
// Returns the decoded contents, the index immediately after the closing '"', and ok.
func readStringLiteral(src string, start int) (string, int, bool) {
	if start >= len(src) || src[start] != '"' {
		return "", start, false
	}
	var b strings.Builder
	for i := start + 1; i < len(src); i++ {
		ch := src[i]
		if ch == '\\' && i+1 < len(src) {
			i++
			b.WriteByte(src[i])
			continue
		}
		if ch == '"' {
			return b.String(), i + 1, true
		}
		b.WriteByte(ch)
	}
	return "", len(src), false
}

// scanRecordLiterals walks every `{ ... }` block in src (outside strings) and
// invokes fn with the block's top-level `ident: value` fields.
func scanRecordLiterals(src string, fn func(fields map[string]recordField)) {
	inStr := false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inStr {
			if ch == '\\' && i+1 < len(src) {
				i++
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		if ch == '"' {
			inStr = true
			continue
		}
		if ch == '{' {
			closeIdx := findMatchingDelimiter(src, i, '{', '}')
			if closeIdx < 0 {
				continue
			}
			if fields := parseTopLevelRecordFields(src[i+1 : closeIdx]); len(fields) > 0 {
				fn(fields)
			}
		}
	}
}

func isIdentStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isIdentPart(ch byte) bool {
	return isIdentStart(ch) || (ch >= '0' && ch <= '9')
}

// parseTopLevelRecordFields extracts `key: value` pairs at delimiter depth 0
// inside a `{ ... }` body. If a key's value begins with a double-quoted string
// literal (directly followed by `,`, whitespace, or end of body), its decoded
// value is stored in recordField.strVal.
func parseTopLevelRecordFields(body string) map[string]recordField {
	var fields map[string]recordField
	brace, bracket, paren := 0, 0, 0
	inStr := false

	for i := 0; i < len(body); i++ {
		ch := body[i]
		if inStr {
			if ch == '\\' && i+1 < len(body) {
				i++
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
			continue
		case '{':
			brace++
			continue
		case '}':
			if brace > 0 {
				brace--
			}
			continue
		case '[':
			bracket++
			continue
		case ']':
			if bracket > 0 {
				bracket--
			}
			continue
		case '(':
			paren++
			continue
		case ')':
			if paren > 0 {
				paren--
			}
			continue
		}
		if brace != 0 || bracket != 0 || paren != 0 {
			continue
		}
		if !isIdentStart(ch) {
			continue
		}
		// Ensure identifier is not preceded by an identifier char or '.'
		if i > 0 && (isIdentPart(body[i-1]) || body[i-1] == '.') {
			continue
		}
		start := i
		for i < len(body) && isIdentPart(body[i]) {
			i++
		}
		key := body[start:i]
		j := i
		for j < len(body) && (body[j] == ' ' || body[j] == '\t' || body[j] == '\r' || body[j] == '\n') {
			j++
		}
		if j >= len(body) || body[j] != ':' || (j+1 < len(body) && body[j+1] == ':') {
			i--
			continue
		}
		// Found `key:` at top level of this `{ ... }` block.
		if fields == nil {
			fields = make(map[string]recordField)
		}
		j++ // skip ':'
		for j < len(body) && (body[j] == ' ' || body[j] == '\t' || body[j] == '\r' || body[j] == '\n') {
			j++
		}
		rf := recordField{}
		if j < len(body) && body[j] == '"' {
			if val, nextIdx, ok := readStringLiteral(body, j); ok {
				rf.hasStr = true
				rf.strVal = val
				j = nextIdx
			}
		}
		if _, exists := fields[key]; !exists || rf.hasStr {
			fields[key] = rf
		}
		i = j - 1
	}
	return fields
}

// describeBadName returns a human-readable reason a tool name was rejected.
func describeBadName(name string) string {
	if name == "" {
		return "empty string"
	}
	if len(name) > 128 {
		return fmt.Sprintf("length %d exceeds 128-char limit", len(name))
	}
	for _, r := range name {
		switch {
		case r == '.':
			return "contains '.'"
		case r == '-':
			return "contains '-'"
		case r == ':':
			return "contains ':'"
		case r == ' ':
			return "contains whitespace"
		case (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_':
			return fmt.Sprintf("contains invalid character %q", r)
		}
	}
	return "fails [A-Za-z0-9_]{1,128} pattern"
}

// suggestSafeName converts an unsafe tool name to a suggestion. With
// separator="_" → snake-ish (replace bad chars with _). With separator=""
// → PascalCase-ish (drop bad chars + camel-case at word boundaries).
func suggestSafeName(name, separator string) string {
	var b strings.Builder
	upper := false
	for _, r := range name {
		switch {
		case (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_':
			if upper && r >= 'a' && r <= 'z' {
				b.WriteRune(r - 32)
				upper = false
			} else {
				b.WriteRune(r)
			}
		default:
			if separator != "" {
				b.WriteString(separator)
			} else {
				upper = true
			}
		}
	}
	out := b.String()
	if out == "" {
		out = "tool"
	}
	return out
}
