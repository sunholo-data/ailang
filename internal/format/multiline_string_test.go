package format

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// TestMultilineStringPreserved verifies D2 of m-mcp-files-friction.md (#1618):
// string literals that span multiple lines in source keep their layout verbatim
// across ailang fmt, while one-line \n-escaped literals stay single-line.
func TestMultilineStringPreserved(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "plain multiline HTML body",
			src:  "module repro/page\n\nexport pure func page() -> string = \"<html>\n  <body>\n    <p>hello</p>\n  </body>\n</html>\"\n",
			want: "module repro/page\n\nexport pure func page() -> string = \"<html>\n  <body>\n    <p>hello</p>\n  </body>\n</html>\"\n",
		},
		{
			name: "multiline interpolated string",
			src:  "module repro/page\n\nexport pure func render(name: string) -> string = \"<html>\n  <body>\n    <p>${name}</p>\n  </body>\n</html>\"\n",
			want: "module repro/page\n\nexport pure func render(name: string) -> string = \"<html>\n  <body>\n    <p>${name}</p>\n  </body>\n</html>\"\n",
		},
		{
			name: "multiline string with multiple interpolations",
			src:  "module repro/page\n\nexport pure func card(title: string, body: string) -> string = \"<section>\n  <h1>${title}</h1>\n  <p>${body}</p>\n</section>\"\n",
			want: "module repro/page\n\nexport pure func card(title: string, body: string) -> string = \"<section>\n  <h1>${title}</h1>\n  <p>${body}</p>\n</section>\"\n",
		},
		{
			name: "escaped one-liner stays single-line canonical",
			src:  "module repro/page\n\nexport pure func line() -> string = \"a\\nb\\nc\"\n",
			want: "module repro/page\n\nexport pure func line() -> string = \"a\\nb\\nc\"\n",
		},
		{
			name: "multiline string with comments nearby",
			src:  "-- Embedded page\nmodule repro/page\n\n-- Render page\nexport pure func page() -> string = \"<div>\n  <span>ok</span>\n</div>\"\n",
			want: "-- Embedded page\nmodule repro/page\n\n-- Render page\nexport pure func page() -> string = \"<div>\n  <span>ok</span>\n</div>\"\n",
		},
		{
			name: "multiline string in match pattern",
			src:  "module repro/page\n\nexport pure func isHeader(s: string) -> bool = match s {\n  \"line1\nline2\" => true,\n  _ => false\n}\n",
			want: "module repro/page\n\nexport pure func isHeader(s: string) -> bool = match s {\n  \"line1\nline2\" => true,\n  _ => false\n}\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p1 := parser.New(lexer.New(tc.src, "test.ail"))
			prog1 := p1.Parse()
			if errs := p1.Errors(); len(errs) > 0 {
				t.Fatalf("parse input: %v", errs[0])
			}

			out1, err := SourceWithComments(prog1, []byte(tc.src), Options{})
			if err != nil {
				t.Fatalf("SourceWithComments pass 1: %v", err)
			}
			if string(out1) != tc.want {
				t.Fatalf("pass 1 mismatch:\n--- got ---\n%s\n--- want ---\n%s", string(out1), tc.want)
			}

			// Re-parse and verify structural AST equality + pass-2 idempotence.
			p2 := parser.New(lexer.New(string(out1), "test.ail"))
			prog2 := p2.Parse()
			if errs := p2.Errors(); len(errs) > 0 {
				t.Fatalf("reparse formatted output: %v\noutput:\n%s", errs[0], string(out1))
			}
			if !ASTEqualIgnoringPos(prog1, prog2) {
				t.Fatalf("AST changed after format")
			}
			out2, err := SourceWithComments(prog2, out1, Options{})
			if err != nil {
				t.Fatalf("SourceWithComments pass 2: %v", err)
			}
			if string(out2) != string(out1) {
				t.Fatalf("not idempotent:\n--- pass 1 ---\n%s\n--- pass 2 ---\n%s", string(out1), string(out2))
			}
		})
	}
}

// TestMultilineStringEscapedQuotesRoundTrip verifies that escapes inside a
// multiline literal (e.g. \" and \\) survive verbatim and decode identically.
func TestMultilineStringEscapedQuotesRoundTrip(t *testing.T) {
	src := "module repro/esc\n\nexport pure func html() -> string = \"<a href=\\\"https://example.com\\\">\n  <span>hi</span>\n</a>\"\n"
	p1 := parser.New(lexer.New(src, "test.ail"))
	prog1 := p1.Parse()
	if errs := p1.Errors(); len(errs) > 0 {
		t.Fatalf("parse: %v", errs[0])
	}
	out, err := SourceWithComments(prog1, []byte(src), Options{})
	if err != nil {
		t.Fatalf("SourceWithComments: %v", err)
	}
	if !strings.Contains(string(out), "\n  <span>hi</span>\n") {
		t.Fatalf("multiline layout lost:\n%s", string(out))
	}
	p2 := parser.New(lexer.New(string(out), "test.ail"))
	prog2 := p2.Parse()
	if errs := p2.Errors(); len(errs) > 0 {
		t.Fatalf("reparse: %v", errs[0])
	}
	if !ASTEqualIgnoringPos(prog1, prog2) {
		t.Fatalf("AST mismatch after format")
	}
}
