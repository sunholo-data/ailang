package parser

import (
	"strings"
	"testing"
)

// TestPAR023_WrongDialectKeywords: case/switch/return/data/enum/struct used as
// keywords produce exactly ONE PAR023 error with an actionable replacement and
// no cascading parse errors (#539).
func TestPAR023_WrongDialectKeywords(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantWord string
		wantHint string
	}{
		{
			name: "case expression (issue #539 repro)",
			input: `module t
type Color = Red | Green | Blue
export func name(c: Color) -> string {
  case c { Red => "red", Green => "green", Blue => "blue" }
}
`,
			wantWord: "case",
			wantHint: "match",
		},
		{
			name: "switch expression",
			input: `module t
type Color = Red | Green | Blue
export func name(c: Color) -> string {
  switch c { Red => "red", Green => "green", Blue => "blue" }
}
`,
			wantWord: "switch",
			wantHint: "match",
		},
		{
			name: "parenthesised case call with block",
			input: `module t
export func name(c: int) -> string {
  case (c) { 1 => "one", _ => "other" }
}
`,
			wantWord: "case",
			wantHint: "match",
		},
		{
			name: "parenthesised switch call with block",
			input: `module t
export func name(c: int) -> string {
  switch (c) { 1 => "one", _ => "other" }
}
`,
			wantWord: "switch",
			wantHint: "match",
		},
		{
			name: "return identifier in block",
			input: `module t
export func f(x: int) -> int {
  let y = x + 1
  return y
}
`,
			wantWord: "return",
			wantHint: "last expression",
		},
		{
			name: "return literal in if branch",
			input: `module t
export func f(x: int) -> int = if x > 0 then return 1 else 0
`,
			wantWord: "return",
			wantHint: "last expression",
		},
		{
			name: "return record literal in block",
			input: `module t
export func f(x: int) -> { a: int } {
  return { a: x }
}
`,
			wantWord: "return",
			wantHint: "last expression",
		},
		{
			name: "top-level data declaration",
			input: `module t
data Color = Red | Green | Blue
export func ok() -> int = 1
`,
			wantWord: "data",
			wantHint: "type Color",
		},
		{
			name: "top-level multi-line data declaration",
			input: `module t
data Color
  = Red
  | Green
  | Blue
export func ok() -> int = 1
`,
			wantWord: "data",
			wantHint: "type Color",
		},
		{
			name: "top-level enum declaration",
			input: `module t
enum Color { Red, Green, Blue }
export func ok() -> int = 1
`,
			wantWord: "enum",
			wantHint: "type Color",
		},
		{
			name: "top-level struct declaration",
			input: `module t
struct Point { x: int, y: int }
export func ok() -> int = 1
`,
			wantWord: "struct",
			wantHint: "type Point",
		},
		{
			name: "exported enum declaration",
			input: `module t
export enum Color { Red, Green }
export func ok() -> int = 1
`,
			wantWord: "enum",
			wantHint: "type Color",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := parseErrors(t, tc.input)
			if len(errs) != 1 {
				for _, e := range errs {
					t.Logf("  error: %v", e)
				}
				t.Fatalf("want exactly 1 diagnostic (PAR023, no cascade), got %d", len(errs))
			}
			pe, ok := errs[0].(*ParserError)
			if !ok || pe.Code != "PAR023" {
				t.Fatalf("want PAR023, got %v", errs[0])
			}
			if !strings.Contains(pe.Message, "`"+tc.wantWord+"`") {
				t.Errorf("message should name `%s`: %s", tc.wantWord, pe.Message)
			}
			combined := pe.Message + "\n" + strings.Join(pe.Suggestions, "\n")
			if !strings.Contains(combined, tc.wantHint) {
				t.Errorf("diagnostic should suggest %q, got:\n%s", tc.wantHint, combined)
			}
		})
	}
}

// TestPAR023_DialectWordsRemainValidNames: case/switch/return/data/enum/struct
// are not reserved keywords. Valid identifier uses must continue to parse with
// zero errors.
func TestPAR023_DialectWordsRemainValidNames(t *testing.T) {
	input := `module t
type R = { data: int, case: int, switch: int, return: int, enum: int, struct: int }
func case(n: int) -> int = n + 1
func data(n: int) -> int = n * 2
func switch(n: int) -> int = n
func return(n: int) -> int = n - 1
export func main() -> int {
  let data = 1
  let case = 2
  let switch = 3
  let return = 4
  let enum = 5
  let struct = 6
  let r = { data: data, case: case, switch: switch, return: return, enum: enum, struct: struct }
  let m = match case {
    2 => data(1),
    _ => switch(0)
  }
  let s = return - 1
  let c = case(1)
  let d = return(2)
  r.data + r.case + r.switch + r.return + r.enum + r.struct + m + s + c + d
}
`
	if errs := parseErrors(t, input); len(errs) != 0 {
		for _, e := range errs {
			t.Logf("  error: %v", e)
		}
		t.Fatalf("dialect words used as names must parse cleanly, got %d errors", len(errs))
	}
}
