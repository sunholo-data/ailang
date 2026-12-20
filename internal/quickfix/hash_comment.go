package quickfix

import "unicode/utf8"

// BatchHashCommentEdits scans src for whole-line Python-style `#` comments
// (lines with only horizontal whitespace before `#`, where `#` is not followed
// by `[` so array literals `#[...]` are preserved) outside of string literals,
// character literals, and existing `--` / `//` line comments.
//
// Each matched line yields a single TextEdit replacing `#` with `--`. The
// remainder of each matched `#` line is skipped to EOL so apostrophes or
// unmatched quotes inside comment prose cannot corrupt state for later lines.
func BatchHashCommentEdits(file, src string) []TextEdit {
	var edits []TextEdit
	n := len(src)
	line := 1
	col := 1
	onlyWSOnLine := true

	for i := 0; i < n; {
		c := src[i]
		switch c {
		case '\n':
			line++
			col = 1
			onlyWSOnLine = true
			i++

		case ' ', '\t', '\r':
			col++
			i++

		case '-':
			if i+1 < n && src[i+1] == '-' {
				i = skipToEOL(src, i+2)
				onlyWSOnLine = false
				continue
			}
			onlyWSOnLine = false
			col++
			i++

		case '/':
			if i+1 < n && src[i+1] == '/' {
				i = skipToEOL(src, i+2)
				onlyWSOnLine = false
				continue
			}
			onlyWSOnLine = false
			col++
			i++

		case '#':
			if onlyWSOnLine && !(i+1 < n && src[i+1] == '[') {
				edits = append(edits, TextEdit{
					File:      file,
					StartLine: line,
					StartCol:  col,
					EndLine:   line,
					EndCol:    col + 1,
					NewText:   "--",
					Title:     "Replace '#' with AILANG comment '--'",
				})
				i = skipToEOL(src, i+1)
				onlyWSOnLine = false
				continue
			}
			onlyWSOnLine = false
			col++
			i++

		case '"':
			next, closed := advanceAILANGString(src, i)
			if !closed {
				// Unterminated string literal: stop scanning rather than
				// rewriting lines whose lexical context is ambiguous.
				return edits
			}
			advanceLineCol(src, i, next, &line, &col)
			i = next
			onlyWSOnLine = false

		case '\'':
			if next, ok := advanceAILANGChar(src, i); ok {
				col += next - i
				i = next
				onlyWSOnLine = false
				continue
			}
			onlyWSOnLine = false
			col++
			i++

		default:
			onlyWSOnLine = false
			col++
			i++
		}
	}

	return edits
}

func skipToEOL(src string, i int) int {
	for i < len(src) && src[i] != '\n' {
		i++
	}
	return i
}

func advanceLineCol(src string, from, to int, line, col *int) {
	for i := from; i < to; i++ {
		if src[i] == '\n' {
			*line++
			*col = 1
		} else {
			*col++
		}
	}
}

// advanceAILANGString advances past a double-quoted string literal starting at
// start, handling backslash escapes, multiline strings, and `${...}`
// interpolation blocks.
func advanceAILANGString(src string, start int) (int, bool) {
	n := len(src)
	if start >= n || src[start] != '"' {
		return start, false
	}
	for i := start + 1; i < n; {
		c := src[i]
		if c == '\\' {
			if i+1 < n {
				i += 2
				continue
			}
			return n, false
		}
		if c == '$' && i+1 < n && src[i+1] == '{' {
			next, closed := advanceAILANGInterp(src, i+2)
			if !closed {
				return n, false
			}
			i = next
			continue
		}
		if c == '"' {
			return i + 1, true
		}
		i++
	}
	return n, false
}

// advanceAILANGInterp advances past the body of a `${...}` interpolation
// starting right after `{`, stopping immediately after the matching `}`.
func advanceAILANGInterp(src string, start int) (int, bool) {
	n := len(src)
	depth := 1
	for i := start; i < n; {
		c := src[i]
		switch c {
		case '"':
			next, closed := advanceAILANGString(src, i)
			if !closed {
				return n, false
			}
			i = next
		case '\'':
			if next, ok := advanceAILANGChar(src, i); ok {
				i = next
			} else {
				i++
			}
		case '-':
			if i+1 < n && src[i+1] == '-' {
				i = skipToEOL(src, i+2)
			} else {
				i++
			}
		case '/':
			if i+1 < n && src[i+1] == '/' {
				i = skipToEOL(src, i+2)
			} else {
				i++
			}
		case '{':
			depth++
			i++
		case '}':
			depth--
			i++
			if depth == 0 {
				return i, true
			}
		default:
			i++
		}
	}
	return n, false
}

// advanceAILANGChar consumes a single-line character literal starting at start
// (e.g. 'a', '#', '"', '\n', '\x1b', '\u{41}') so characters like '"' or '#'
// inside char literals are not misread as opening strings or comments.
func advanceAILANGChar(src string, start int) (int, bool) {
	n := len(src)
	if start >= n || src[start] != '\'' || start+1 >= n {
		return start, false
	}
	i := start + 1
	if src[i] == '\n' || src[i] == '\r' || src[i] == '\'' {
		return start, false
	}
	if src[i] == '\\' {
		i++
		if i >= n || src[i] == '\n' || src[i] == '\r' {
			return start, false
		}
		if src[i] == 'u' && i+1 < n && src[i+1] == '{' {
			j := i + 2
			for j < n && j-i <= 10 && src[j] != '}' && src[j] != '\n' {
				j++
			}
			if j < n && src[j] == '}' && j+1 < n && src[j+1] == '\'' {
				return j + 2, true
			}
			return start, false
		}
		if src[i] == 'x' {
			if i+3 < n && src[i+3] == '\'' {
				return i + 4, true
			}
			return start, false
		}
		if i+1 < n && src[i+1] == '\'' {
			return i + 2, true
		}
		return start, false
	}
	_, size := utf8.DecodeRuneInString(src[i:])
	if size <= 0 || i+size >= n || src[i+size] != '\'' {
		return start, false
	}
	return i + size + 1, true
}
