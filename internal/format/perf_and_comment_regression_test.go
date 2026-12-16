package format

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// TestAttach_CommentWithUnicodeEscapeBraces reproduces inbox_1797325197575_00ff599b:
// a comment containing `\u{FEFF}` (or any `{` / `[`) before the first statement of
// a block must not be mistaken for the block's opening delimiter.
func TestAttach_CommentWithUnicodeEscapeBraces(t *testing.T) {
	src := `module fq3

export pure func f(x: int) -> int {
  -- finds \u{FEFF} and misses it.
  let y = x + 1;
  y
}
`
	out := fmtWithComments(t, src)
	assertMarkerPreserved(t, src, out)
	assertIdempotent(t, out)
}

// TestAttach_CommentWithBracketsAndDelimiters verifies that brackets, braces,
// equals signs, and modifier keywords inside comments are skipped by all envelope
// and attachment byte scanners (openBraceBefore, enclosingLetWall, matchBracket,
// WidenLeft).
func TestAttach_CommentWithBracketsAndDelimiters(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{
			name: "unmatched open brace in block header comment",
			src: `module m

export pure func f(x: int) -> int {
  -- unmatched { here
  let y = x + 1
  y
}
`,
		},
		{
			name: "unmatched close brace in block comment",
			src: `module m

export pure func f(x: int) -> int {
  -- closing } in comment
  let y = x + 1
  -- another } before tail
  y
}
`,
		},
		{
			name: "open bracket in block header comment",
			src: `module m

export pure func f(x: int) -> int {
  -- array syntax [0]
  let y = x + 1
  y
}
`,
		},
		{
			name: "equals and brace in comment before let-in chain",
			src: `module m

export pure func f(x: int) -> int =
  -- note: a = {b}
  let y = x + 1 in
  let z = y * 2 in
  z
`,
		},
		{
			name: "comment ending with modifier keyword before decl",
			src: `module m

-- this function is pure
export pure func f(x: int) -> int = x + 1
`,
		},
		{
			name: "comment with braces inside match",
			src: `module m

export pure func f(x: int) -> int = match x {
  -- handles {0}
  0 => 1,
  -- handles }
  _ => x
}
`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := fmtWithComments(t, tc.src)
			assertMarkerPreserved(t, tc.src, out)
			assertIdempotent(t, out)
		})
	}
}

// TestEnvelope_CommentWithCloseBraceInInterpolationStillRejected ensures the
// fail-closed interpolation-comment carve-out still fires even when the comment
// inside `${...}` contains a `}` character.
func TestEnvelope_CommentWithCloseBraceInInterpolationStillRejected(t *testing.T) {
	src := "module m\n\nexport pure func f(x: int) -> string = \"${x -- }\n}\"\n"
	_, err := NewEnvelope([]byte(src))
	if err == nil {
		t.Fatalf("expected fail-closed EnvelopeError for comment inside ${...}, got nil")
	}
	envErr, ok := err.(*EnvelopeError)
	if !ok || envErr.Kind != "interp-comment" {
		t.Fatalf("expected EnvelopeError{Kind: interp-comment}, got %T: %v", err, err)
	}
}

func generate200FuncModule(n int) string {
	var b strings.Builder
	b.WriteString("module perf_repro\n\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "-- helper %d\npure func f%d(x: int) -> int {\n  let y = x + %d\n  if y > 10 then y - 1 else y + 1\n}\n\n", i, i, i)
	}
	return b.String()
}

func generateRichModule(n int) string {
	var b strings.Builder
	b.WriteString("module rich_repro\n\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, `-- handler %d with {braces}
pure func h%d(x: int, name: string) -> string {
  -- step 1
  let msg = "item ${name} = ${show(x + %d)}"
  match x {
    -- zero case
    0 => "zero: ${msg}",
    _ => msg
  }
}

`, i, i, i)
	}
	return b.String()
}

// TestFormat_Performance200Functions reproduces inbox_1797325196576_901cd35f and
// inbox_1797203867450_986a5e3c: formatting a 200-function (~1,200-line) module
// must finish well under 1 second (was ~23s before the fix).
func TestFormat_Performance200Functions(t *testing.T) {
	src := generate200FuncModule(200)
	p := parser.New(lexer.New(src, "perf_repro.ail"))
	prog := p.Parse()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("parse failed: %v", errs[0])
	}

	start := time.Now()
	out, err := SourceWithComments(prog, []byte(src), Options{})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("SourceWithComments failed: %v", err)
	}
	t.Logf("200-function module (%d bytes): formatted in %v", len(src), elapsed)
	if elapsed > time.Second {
		t.Fatalf("SourceWithComments took %v on 200-function module, want < 1s", elapsed)
	}
	if len(out) == 0 {
		t.Fatalf("empty output")
	}
}

// TestFormat_PerformanceRichModule verifies that a module with many string
// interpolations, matches, blocks, and comments also formats in < 1s.
func TestFormat_PerformanceRichModule(t *testing.T) {
	src := generateRichModule(150)
	p := parser.New(lexer.New(src, "rich_repro.ail"))
	prog := p.Parse()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("parse failed: %v", errs[0])
	}

	start := time.Now()
	out, err := SourceWithComments(prog, []byte(src), Options{})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("SourceWithComments failed: %v", err)
	}
	t.Logf("150-function rich module (%d bytes): formatted in %v", len(src), elapsed)
	if elapsed > time.Second {
		t.Fatalf("SourceWithComments took %v on rich module, want < 1s", elapsed)
	}
	if len(out) == 0 {
		t.Fatalf("empty output")
	}
}

func BenchmarkSourceWithComments_200Functions(b *testing.B) {
	src := generate200FuncModule(200)
	srcBytes := []byte(src)
	p := parser.New(lexer.New(src, "perf_repro.ail"))
	prog := p.Parse()
	if errs := p.Errors(); len(errs) > 0 {
		b.Fatalf("parse failed: %v", errs[0])
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := SourceWithComments(prog, srcBytes, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}
