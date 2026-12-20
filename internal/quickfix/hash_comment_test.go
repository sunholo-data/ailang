package quickfix

import (
	"fmt"
	"strings"
	"testing"
)

func TestBatchHashCommentEdits(t *testing.T) {
	t.Run("fixes_many_whole_line_comments_preserving_indentation_and_prose", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("module m\n")
		for i := 1; i <= 12; i++ {
			if i%2 == 0 {
				fmt.Fprintf(&b, "  # Don't touch apostrophe or \"quote %d\n", i)
			} else {
				fmt.Fprintf(&b, "# comment %d\n", i)
			}
		}
		b.WriteString("export pure func f() -> int = 1\n")
		src := b.String()

		edits := BatchHashCommentEdits("m.ail", src)
		if len(edits) != 12 {
			t.Fatalf("got %d edits, want 12", len(edits))
		}
		got, applied := ApplyEdits(src, edits)
		if applied != 12 {
			t.Fatalf("applied=%d, want 12", applied)
		}
		if strings.Contains(got, "# comment") || strings.Contains(got, "# Don't") {
			t.Fatalf("unfixed hash comment remained:\n%s", got)
		}
		if !strings.Contains(got, "  -- Don't touch apostrophe or \"quote 12\n") {
			t.Fatalf("expected preserved indentation and prose:\n%s", got)
		}
	})

	t.Run("preserves_hash_in_strings_chars_arrays_and_existing_comments", func(t *testing.T) {
		src := strings.Join([]string{
			"module m",
			"import std/io (println)",
			"# real comment 1",
			`-- # inside dash comment`,
			`// # inside slash comment`,
			"export func main() -> () ! {IO} {",
			`  let s = "# not a comment";`,
			`  let multi = "line 1`,
			`# inside multiline string`,
			`line 3";`,
			`  let interp = "val=${"inner # text"}";`,
			`  let c = '#';`,
			`  let q = '"';`,
			`  let arr = #[1, 2, 3];`,
			`  let trailing = 1; # inline stays for parser diagnostic`,
			"  # real indented comment 2",
			"  println(s)",
			"}",
			"",
		}, "\n")

		edits := BatchHashCommentEdits("m.ail", src)
		if len(edits) != 2 {
			t.Fatalf("got %d edits, want 2: %+v", len(edits), edits)
		}
		got, applied := ApplyEdits(src, edits)
		if applied != 2 {
			t.Fatalf("applied=%d, want 2", applied)
		}
		for _, want := range []string{
			"-- real comment 1",
			"  -- real indented comment 2",
			"-- # inside dash comment",
			"// # inside slash comment",
			`let s = "# not a comment";`,
			"\n# inside multiline string\n",
			`let interp = "val=${"inner # text"}";`,
			`let c = '#';`,
			`let q = '"';`,
			`let arr = #[1, 2, 3];`,
			`let trailing = 1; # inline stays for parser diagnostic`,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("missing expected text %q in:\n%s", want, got)
			}
		}
	})

	t.Run("stops_safely_on_unterminated_string", func(t *testing.T) {
		src := strings.Join([]string{
			"module m",
			"# before unclosed",
			`let broken = "unclosed`,
			"# ambiguous line after unclosed string",
			"",
		}, "\n")

		edits := BatchHashCommentEdits("m.ail", src)
		if len(edits) != 1 {
			t.Fatalf("got %d edits, want 1 (only line before unclosed string): %+v", len(edits), edits)
		}
		if edits[0].StartLine != 2 {
			t.Fatalf("got edit on line %d, want line 2", edits[0].StartLine)
		}
	})

	t.Run("preserves_array_literal_at_start_of_line", func(t *testing.T) {
		src := "module m\n#[1, 2, 3]\n# real comment\n"
		edits := BatchHashCommentEdits("m.ail", src)
		if len(edits) != 1 || edits[0].StartLine != 3 {
			t.Fatalf("got edits %+v, want only line 3", edits)
		}
	})

	t.Run("preserves_crlf_line_endings", func(t *testing.T) {
		src := "module m\r\n# c1\r\n# c2\r\nexport pure func f() -> int = 1\r\n"
		edits := BatchHashCommentEdits("m.ail", src)
		got, applied := ApplyEdits(src, edits)
		want := "module m\r\n-- c1\r\n-- c2\r\nexport pure func f() -> int = 1\r\n"
		if applied != 2 || got != want {
			t.Fatalf("applied=%d\ngot=%q\nwant=%q", applied, got, want)
		}
	})

	t.Run("single_line_interpolation_with_nested_braces_and_comments", func(t *testing.T) {
		src := strings.Join([]string{
			"module m",
			`export pure func f() -> string = "a ${`,
			"  -- }",
			`  # not a comment inside interp`,
			"  \"}\"",
			`}"`,
			"# real comment after",
			"",
		}, "\n")
		edits := BatchHashCommentEdits("m.ail", src)
		if len(edits) != 1 || edits[0].StartLine != 7 {
			t.Fatalf("got edits %+v, want only line 7", edits)
		}
	})
}
