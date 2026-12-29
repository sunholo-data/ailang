package testing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

func TestWitnessReplayer_ReplayStatusDistinguishesHeldViolatedUndecided(t *testing.T) {
	source := `module test/replay_status

export pure func positive(x: int) -> int
  requires { x >= 0 }
  ensures { result >= 0 }
{
  x + 1
}

export pure func broken(x: int) -> int
  requires { x >= 0 }
  ensures { result > 10 }
{
  x + 1
}
`
	path := filepath.Join(t.TempDir(), "replay_status.ail")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	p := parser.New(lexer.New(source, path))
	file := p.ParseFile()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}

	w := NewWitnessReplayer(path, file, 10*time.Second)
	intLit := func(v int64) ast.Expr { return &ast.Literal{Kind: ast.IntLit, Value: v} }

	t.Run("contract holds", func(t *testing.T) {
		violated, held, detail := w.ReplayStatus("positive", []ReplayArg{{Name: "x", Literal: intLit(3)}})
		if violated || !held {
			t.Fatalf("ReplayStatus(positive, 3) = (violated=%v, held=%v, %q), want (false, true)", violated, held, detail)
		}
		if !strings.Contains(detail, "contracts hold at runtime") {
			t.Fatalf("detail = %q, want contracts hold message", detail)
		}
	})

	t.Run("contract violated", func(t *testing.T) {
		violated, held, detail := w.ReplayStatus("broken", []ReplayArg{{Name: "x", Literal: intLit(3)}})
		if !violated || held {
			t.Fatalf("ReplayStatus(broken, 3) = (violated=%v, held=%v, %q), want (true, false)", violated, held, detail)
		}
	})

	t.Run("requires not met is undecided", func(t *testing.T) {
		violated, held, detail := w.ReplayStatus("positive", []ReplayArg{{Name: "x", Literal: intLit(-1)}})
		if violated || held {
			t.Fatalf("ReplayStatus(positive, -1) = (violated=%v, held=%v, %q), want (false, false)", violated, held, detail)
		}
	})
}
