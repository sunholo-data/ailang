package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

func checkPol2Source(t *testing.T, src string) error {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "n", "pol2.ail")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Run(Config{Mode: ModeCheck, NoCache: true}, Source{Filename: path})
	return err
}

// Issue #2561: passing a literal for a callee-supplied `! {IO}` callback must
// typecheck without reporting an unresolved synthetic `ε_annot*` tail, while
// actual effect-leaking variants must remain rejected.
func TestIssue2561CalleeSuppliedCallbackLiteral(t *testing.T) {
	accepted := map[string]string{
		"pol2_exact": `module n/pol2
import std/io (println)
import std/env (getEnvOr)
func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "u")); x }
func useLeak(k: (int -> int ! {IO}) -> int ! {IO}) -> int ! {IO, Env} = k(leak)
func pass(f: ((int -> int ! {IO}) -> int ! {IO}) -> int ! {IO, Env}) -> int ! {IO, Env} = f(\g. g(1))
export func main() -> int ! {IO, Env} = pass(useLeak)
`,
		"pol2_annotated_literal": `module n/pol2
import std/io (println)
import std/env (getEnvOr)
func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "u")); x }
func useLeak(k: (int -> int ! {IO}) -> int ! {IO}) -> int ! {IO, Env} = k(leak)
func pass(f: ((int -> int ! {IO}) -> int ! {IO}) -> int ! {IO, Env}) -> int ! {IO, Env} = f(func(g: int -> int ! {IO}) -> int ! {IO} { g(1) })
export func main() -> int ! {IO, Env} = pass(useLeak)
`,
		"pol2_pure_caller": `module n/pol2
func pass(f: ((int -> int ! {IO}) -> int ! {IO}) -> int ! {IO}) -> int ! {IO} = f(\g. g(1))
export func main() -> int ! {IO} = pass(\k. k(\x. x))
`,
		"pol2_io_only_pass": `module n/pol2
import std/io (println)
import std/env (getEnvOr)
func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "u")); x }
func useLeak(k: (int -> int ! {IO}) -> int ! {IO}) -> int ! {IO, Env} = k(leak)
func pass(f: ((int -> int ! {IO}) -> int ! {IO}) -> int ! {IO}) -> int ! {IO} = f(\g. g(1))
export func main() -> int ! {IO, Env} = pass(useLeak)
`,
	}
	for name, src := range accepted {
		t.Run("accept/"+name, func(t *testing.T) {
			if err := checkPol2Source(t, src); err != nil {
				t.Fatalf("expected #2561 case %s to check cleanly, got: %v", name, err)
			}
		})
	}

	rejected := map[string]struct {
		src  string
		want string
	}{
		"useLeak_missing_env": {
			src: `module n/pol2
import std/io (println)
import std/env (getEnvOr)
func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "u")); x }
func useLeak(k: (int -> int ! {IO}) -> int ! {IO}) -> int ! {IO} = k(leak)
func pass(f: ((int -> int ! {IO}) -> int ! {IO}) -> int ! {IO}) -> int ! {IO} = f(\g. g(1))
export func main() -> int ! {IO} = pass(useLeak)
`,
			want: "Missing effects: Env",
		},
		"pass_missing_env": {
			src: `module n/pol2
import std/io (println)
import std/env (getEnvOr)
func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "u")); x }
func useLeak(k: (int -> int ! {IO}) -> int ! {IO}) -> int ! {IO, Env} = k(leak)
func pass(f: ((int -> int ! {IO}) -> int ! {IO}) -> int ! {IO, Env}) -> int ! {IO} = f(\g. g(1))
export func main() -> int ! {IO, Env} = pass(useLeak)
`,
			want: "Missing effects: Env",
		},
		"main_missing_env": {
			src: `module n/pol2
import std/io (println)
import std/env (getEnvOr)
func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "u")); x }
func useLeak(k: (int -> int ! {IO}) -> int ! {IO}) -> int ! {IO, Env} = k(leak)
func pass(f: ((int -> int ! {IO}) -> int ! {IO}) -> int ! {IO, Env}) -> int ! {IO, Env} = f(\g. g(1))
export func main() -> int ! {IO} = pass(useLeak)
`,
			want: "Missing effects: Env",
		},
		"literal_leaks_env": {
			src: `module n/pol2
import std/io (println)
import std/env (getEnvOr)
func leak(x: int) -> int ! {IO, Env} { println(getEnvOr("HOME", "u")); x }
func useLeak(k: (int -> int ! {IO}) -> int ! {IO}) -> int ! {IO, Env} = k(leak)
func pass(f: ((int -> int ! {IO}) -> int ! {IO}) -> int ! {IO, Env}) -> int ! {IO, Env} = f(func(g: int -> int ! {IO}) -> int ! {IO} { let _ = getEnvOr("HOME", "u"); g(1) })
export func main() -> int ! {IO, Env} = pass(useLeak)
`,
			want: "Missing effects: Env",
		},
	}
	for name, tc := range rejected {
		t.Run("reject/"+name, func(t *testing.T) {
			err := checkPol2Source(t, tc.src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q for %s, got: %v", tc.want, name, err)
			}
		})
	}
}

func TestWriteEffectDiffHidesSyntheticAnnotTail(t *testing.T) {
	var msg strings.Builder
	writeEffectDiff(&msg, types.EffectRowDiff{UnresolvedTail: "ε_annot5"})
	got := msg.String()
	if strings.Contains(got, "ε_annot5") || strings.Contains(got, "ε_annot") {
		t.Fatalf("synthetic tail name leaked into diagnostic: %q", got)
	}
	if !strings.Contains(got, "Unresolved effect tail from a callback annotation") {
		t.Fatalf("expected helpful callback annotation message, got: %q", got)
	}

	msg.Reset()
	writeEffectDiff(&msg, types.EffectRowDiff{UnresolvedTail: "e"})
	if !strings.Contains(msg.String(), "Unresolved effect tail: e;") {
		t.Fatalf("expected user-written tail name to be preserved, got: %q", msg.String())
	}
}

func TestValidateDeclChecksBareExpressionInvariants(t *testing.T) {
	app := &core.App{
		CoreNode: core.CoreNode{NodeID: 42},
		Func:     &core.Var{CoreNode: core.CoreNode{NodeID: 40}, Name: "f"},
		Args:     []core.CoreExpr{&core.Var{CoreNode: core.CoreNode{NodeID: 41}, Name: "x"}},
	}
	ti := types.NewCoreTypeInfo()
	ti.Set(app.ID(), &types.TCon{Name: "Int"})
	unowned := &types.Row{Kind: types.EffectRow, Labels: map[string]types.Type{}, Tail: &types.RowVar{Name: "e", Kind: types.EffectRow}}
	prog := &core.Program{Decls: []core.CoreExpr{app}}
	err := ValidateEffectsWithCalls(nil, prog, ti, func(id uint64) (types.ApplicationEffects, bool) {
		if id == app.ID() {
			return types.ApplicationEffects{CallRow: unowned}, true
		}
		return types.ApplicationEffects{}, false
	}, nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), CodeCallbackRow) {
		t.Fatalf("expected bare expression to report %s, got: %v", CodeCallbackRow, err)
	}
}
