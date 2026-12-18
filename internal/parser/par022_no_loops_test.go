package parser

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/lexer"
)

// parseErrors parses input and returns every parser error.
func parseErrors(t *testing.T, input string) []error {
	t.Helper()
	p := New(lexer.New(input, "<test>"))
	_ = p.Parse()
	return p.errors
}

// TestPAR022_ForeignLoopsGetOneNoLoopsDiagnostic: a statement or expression
// that starts like a for / while / loop / do loop yields exactly ONE PAR022
// naming the no-loops rule and its replacements — not the old PAR020 "missing
// ';'" on the loop variable followed by PAR_NO_PREFIX_PARSE on `in` and `}`.
func TestPAR022_ForeignLoopsGetOneNoLoopsDiagnostic(t *testing.T) {
	inBlock := func(stmts string) string {
		return "module t\nexport func main() -> () ! {IO} {\n  let xs = [1, 2, 3]\n" + stmts + "\n  println(\"after\")\n}\n"
	}
	cases := []struct {
		name, input, word string
	}{
		{"for-in inside a block (the tester's repro)", inBlock("  for x in xs {\n    println(x)\n  }"), "for"},
		{"for-in at top level", "module t\nfor x in [1, 2, 3] {\n  println(show(x))\n}\n", "for"},
		{"for-in as an =-body expression", "module t\nexport func main() -> () ! {IO} = for x in [1, 2] { println(show(x)) }\n", "for"},
		{"for (x in xs) inside a block", inBlock("  for (x in xs) {\n    println(show(x))\n  }"), "for"},
		{"for (const x of xs) inside a block", inBlock("  for (const x of xs) {\n    println(show(x))\n  }"), "for"},
		{"Allman-style brace on the next line", inBlock("  for x in xs\n  {\n    println(show(x))\n  }"), "for"},
		{"Python-style for with a colon", inBlock("  for x in xs:\n    println(show(x))"), "for"},
		{"while cond inside a block", inBlock("  while i < 3 {\n    println(show(i))\n  }"), "while"},
		{"while !done inside a block", inBlock("  while !done {\n    println(\"y\")\n  }"), "while"},
		{"while true at top level", "module t\nwhile true {\n  println(\"y\")\n}\n", "while"},
		{"C-style while (cond) inside a block", inBlock("  while (i < 3) {\n    println(show(i))\n  }"), "while"},
		{"Rust loop inside a block", inBlock("  loop {\n    println(\"x\")\n  }"), "loop"},
		{"C do-while inside a block", inBlock("  do {\n    println(\"x\")\n  } while (true)"), "do"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := parseErrors(t, tc.input)
			if len(errs) != 1 {
				for _, e := range errs {
					t.Logf("  error: %v", e)
				}
				t.Fatalf("want exactly one diagnostic (PAR022, no cascade), got %d", len(errs))
			}
			pe, ok := errs[0].(*ParserError)
			if !ok || pe.Code != "PAR022" {
				t.Fatalf("want PAR022, got %v", errs[0])
			}
			if !strings.Contains(pe.Message, "`"+tc.word+"`") {
				t.Errorf("message should name `%s`: %s", tc.word, pe.Message)
			}
			if !strings.Contains(pe.Message, "recursion") {
				t.Errorf("message should name recursion as the replacement: %s", pe.Message)
			}
			if !strings.Contains(strings.Join(pe.Suggestions, "\n"), "forEachE(") {
				t.Errorf("suggestions should show a std/list replacement: %q", pe.Suggestions)
			}
			if pe.HelpURL != "https://ailang.sunholo.com/docs/reference/no-loops" {
				t.Errorf("help URL should be the no-loops reference page, got %q", pe.HelpURL)
			}
		})
	}
}

// TestPAR022_LoopWordsRemainValidNames: for / while / loop / do are not
// keywords. Programs that use them as variable, parameter, function and
// record-field names — including the shapes closest to a loop header (a
// `while(x)` call statement, `match loop {`, `for` ending a line whose NEXT
// line starts with an identifier, a call followed by a block on the next
// line) — must still parse with no error at all.
func TestPAR022_LoopWordsRemainValidNames(t *testing.T) {
	input := `module t
type R = { for: int, while: int }
func for(n: int) -> int = n * 2
func while(n: int) -> () ! {IO} = println(show(n))
export func main() -> () ! {IO} {
  let loop = 2
  let do = \while x. while + x
  let r = match loop {
    2 => for(loop),
    _ => 0
  }
  let rec = { for: r, while: do(1, 2) }
  while(rec.for + rec.while)
  let for2 = for(3)
  let f = for
  println(show(f(for2)))
  for(1)
  {
    println(show(for2))
  }
}
`
	if errs := parseErrors(t, input); len(errs) != 0 {
		for _, e := range errs {
			t.Logf("  error: %v", e)
		}
		t.Fatalf("loop words used as names must parse cleanly, got %d errors", len(errs))
	}
}
