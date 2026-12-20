package format

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

func TestAttach_AlgebraicTypeCommentsWithDeriving(t *testing.T) {
	src := `module m

-- Error type
export type EnvError =
  | NotFound(string)    -- Variable doesn't exist
  | NotAllowed(string) deriving (Eq)  -- Variable not in allowlist
`
	out := fmtWithComments(t, src)
	assertMarkerPreserved(t, src, out)
	assertIdempotent(t, out)
	if !strings.Contains(out, "deriving (Eq)  -- Variable not in allowlist") {
		t.Errorf("deriving clause swallowed or separated from trailing comment:\n%s", out)
	}
	assertRoundTripAST(t, src, out)
}

func TestAttach_AlgebraicTypeLeadingAndFloatingComments(t *testing.T) {
	src := `module m

export type E =
  -- first group
  | A(int)  -- note A

  -- second group
  | B(string)  -- note B
`
	out := fmtWithComments(t, src)
	assertMarkerPreserved(t, src, out)
	assertIdempotent(t, out)
	assertRoundTripAST(t, src, out)
}

func TestAttach_RecordTypeComments(t *testing.T) {
	src := `module m

export type Frame = {
  -- Identity fields
  id: string,  -- Unique identifier
  ver: int,    -- Version number

  -- Content fields
  body: string -- Payload
}
`
	out := fmtWithComments(t, src)
	assertMarkerPreserved(t, src, out)
	assertIdempotent(t, out)
	assertRoundTripAST(t, src, out)
}

func TestAttach_FileFooterComments(t *testing.T) {
	src := `module m

export func f(x: int) -> int = x + 1

-- Usage examples:
--   ailang run m.ail
`
	out := fmtWithComments(t, src)
	assertMarkerPreserved(t, src, out)
	assertIdempotent(t, out)
	assertRoundTripAST(t, src, out)
}

func TestAttach_LetValueTrailingCommentDoesNotSwallowIn(t *testing.T) {
	src := `let point = {x: 3, y: 4} in
let distance = \p.
  let dx = p.x * p.x in
  let dy = p.y * p.y in
  dx + dy  -- Would be sqrt(dx + dy)
in
distance(point)
-- Output: 25
`
	out := fmtWithComments(t, src)
	assertMarkerPreserved(t, src, out)
	assertIdempotent(t, out)
	assertRoundTripAST(t, src, out)
}

func TestAttach_AllStdFilesFormatWithoutUnattachedComments(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("repo root: %v", err)
	}
	var checked int
	err = filepath.WalkDir(filepath.Join(root, "std"), func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".ail") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		p := parser.New(lexer.New(string(data), rel))
		prog := p.Parse()
		if len(p.Errors()) > 0 || prog == nil || prog.File == nil {
			return nil
		}
		checked++
		out, ferr := SourceWithComments(prog, data, Options{})
		if ferr != nil {
			t.Errorf("%s: SourceWithComments failed: %v", rel, ferr)
			return nil
		}
		inC, _ := lexer.CollectComments(data)
		outC, _ := lexer.CollectComments(out)
		if len(outC) != len(inC) {
			t.Errorf("%s: comment count changed %d -> %d", rel, len(inC), len(outC))
		}
		rp := parser.New(lexer.New(string(out), rel))
		reprog := rp.Parse()
		if len(rp.Errors()) > 0 || reprog == nil || reprog.File == nil {
			t.Errorf("%s: formatted output failed to reparse: %v", rel, rp.Errors())
			return nil
		}
		if diff := cmp.Diff(prog.File, reprog.File, ignorePosSpan); diff != "" {
			t.Errorf("%s: AST changed after formatting", rel)
		}
		out2, ferr2 := SourceWithComments(reprog, out, Options{})
		if ferr2 != nil {
			t.Errorf("%s: second format failed: %v", rel, ferr2)
		} else if string(out2) != string(out) {
			t.Errorf("%s: formatting is not idempotent", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk std/: %v", err)
	}
	if checked == 0 {
		t.Fatal("no std/*.ail files checked")
	}
	t.Logf("verified %d std/**/*.ail files: 0 unattached, comment count preserved, AST round-trip, idempotent", checked)
}

func assertRoundTripAST(t *testing.T, src, out string) {
	t.Helper()
	p1 := parser.New(lexer.New(src, "test"))
	prog1 := p1.Parse()
	p2 := parser.New(lexer.New(out, "test"))
	prog2 := p2.Parse()
	if len(p2.Errors()) > 0 || prog2 == nil || prog2.File == nil {
		t.Fatalf("reparse failed: %v\noutput:\n%s", p2.Errors(), out)
	}
	if diff := cmp.Diff(prog1.File, prog2.File, ignorePosSpan); diff != "" {
		t.Errorf("AST changed after formatting:\n%s\noutput:\n%s", diff, out)
	}
}
