package pipeline

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/types"
)

func TestEffectModeSubsumptionFinalMatrix(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		wantErr bool
		want    string
	}{
		{"blocker", `module blocker
import std/rand (randInt)
export func seeded_roll() -> int ! {Rand[mode=seeded]} = randInt(1, 6)`, false, ""},
		{"c1", `module c1
import std/rand (randInt)
export func f() -> int ! {Rand[mode=os]} = randInt(1, 6)`, false, ""},
		{"c2", `module c2
import std/rand (randInt)
export func f() -> int ! {Rand[mode=crypto]} = randInt(1, 6)`, false, ""},
		{"c3", `module c3
export func g() -> int ! {Rand[mode=seeded]} = 42
export func f() -> int ! {Rand} = g(())`, true, "Effect mode mismatch: Rand requires mode=seeded; declaration provides mode=os"},
		{"c4", `module c4
export func g() -> int ! {Rand[mode=seeded]} = 42
export func f() -> int = g(())`, true, "Missing effects: Rand"},
		{"c6", `module c6
import std/rand (randInt)
export func g() -> int ! {Rand} = randInt(1, 6)
export func f() -> int ! {Rand[mode=seeded]} = g(())`, false, ""},
		{"c7", `module c7
export func g() -> int ! {Rand[mode=seeded]} = 42
export func f() -> int ! {Rand[mode=os]} = g(())`, true, "Effect mode mismatch: Rand requires mode=seeded; declaration provides mode=os"},
		{"c8", `module c8
export func g() -> int ! {Rand[mode=crypto]} = 42
export func f() -> int ! {Rand} = g(())`, true, "Effect mode mismatch: Rand requires mode=crypto; declaration provides mode=os"},
		{"ai_routeable_calls_std_ai", `module ai_routeable_calls_std_ai
import std/ai (call)
export func summarize_routed(s: string) -> string ! {AI[mode=routeable]} = call(s)`, false, ""},
		{"ai_fixed_cannot_call_routeable", `module ai_fixed_cannot_call_routeable
import std/ai (call)
export func routed(s: string) -> string ! {AI[mode=routeable]} = call(s)
export func fixed_caller(s: string) -> string ! {AI} = routed(s)`, true, "Effect mode mismatch: AI requires mode=routeable; declaration provides mode=fixed"},
		{"clock_pinned_calls_std_clock", `module clock_pinned_calls_std_clock
import std/clock (now)
export func pinned_now() -> int ! {Clock[mode=pinned]} = now()`, false, ""},
		{"clock_wall_cannot_call_pinned", `module clock_wall_cannot_call_pinned
import std/clock (now)
export func pinned_now() -> int ! {Clock[mode=pinned]} = now()
export func wall_caller() -> int ! {Clock} = pinned_now()`, true, "Effect mode mismatch: Clock requires mode=pinned; declaration provides mode=wall"},
		{"fs_fixture_calls_std_fs", `module fs_fixture_calls_std_fs
import std/fs (readFile)
export func load_fixture(p: string) -> string ! {FS[mode=fixture]} = readFile(p)`, false, ""},
		{"fs_real_cannot_call_fixture", `module fs_real_cannot_call_fixture
import std/fs (readFile)
export func load_fixture(p: string) -> string ! {FS[mode=fixture]} = readFile(p)
export func real_caller(p: string) -> string ! {FS} = load_fixture(p)`, true, "Effect mode mismatch: FS requires mode=fixture; declaration provides mode=real"},
		{"net_recorded_calls_std_net", `module net_recorded_calls_std_net
import std/net (httpGet)
export func fetch_rec(u: string) -> string ! {Net[mode=recorded]} = httpGet(u)`, false, ""},
		{"net_live_cannot_call_recorded", `module net_live_cannot_call_recorded
import std/net (httpGet)
export func fetch_rec(u: string) -> string ! {Net[mode=recorded]} = httpGet(u)
export func live_caller(u: string) -> string ! {Net} = fetch_rec(u)`, true, "Effect mode mismatch: Net requires mode=recorded; declaration provides mode=live"},
		{"net_recorded_public_calls_std_net", `module net_recorded_public_calls_std_net
import std/net (httpGet)
export func fetch_rec_pub(u: string) -> string ! {Net[mode=recorded, scope=public]} = httpGet(u)`, false, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := check386(t, tc.name, tc.src)
			if tc.wantErr && err == nil {
				t.Fatal("expected effect validation failure")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected validation failure: %v", err)
			}
			if err != nil && tc.want != "" && !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err, tc.want)
			}
			if err != nil && strings.Contains(err.Error(), "Missing effects:") &&
				!strings.Contains(err.Error(), "Missing effects: Rand") {
				t.Fatalf("rejection printed an empty/unknown missing-effects line: %q", err)
			}
			if err != nil && strings.Contains(err.Error(), "mode mismatch") &&
				strings.Contains(err.Error(), "Suggested fix:") {
				t.Fatalf("mode mismatch must not emit a suggested invalid row: %q", err)
			}
		})
	}
}

func TestConflictingLocalModesAreOrderIndependent(t *testing.T) {
	for _, declaredMode := range []string{"os", "seeded"} {
		for _, order := range []string{"seeded_first", "os_first"} {
			t.Run(declaredMode+"/"+order, func(t *testing.T) {
				first, second := "seeded(())", "osRand(())"
				if order == "os_first" {
					first, second = second, first
				}
				src := `module conflict_local
export func seeded() -> int ! {Rand[mode=seeded]} = 1
export func osRand() -> int ! {Rand[mode=os]} = 2
export func caller() -> int ! {Rand[mode=` + declaredMode + `]} {
  let ignored = ` + first + `;
  ` + second + `
}`
				err := check386(t, "conflict_local", src)
				if declaredMode == "seeded" && err != nil {
					t.Fatalf("seeded must cover seeded+os requirements: %v", err)
				}
				if declaredMode == "os" && (err == nil ||
					!strings.Contains(err.Error(), "Rand requires mode=os|seeded; declaration provides mode=os")) {
					t.Fatalf("os conflict must name effect and modes: %v", err)
				}
			})
		}
	}
}

func TestConflictingImportedAndLocalModesAreOrderIndependent(t *testing.T) {
	for _, declaredMode := range []string{"os", "seeded"} {
		for _, order := range []string{"local_first", "imported_first"} {
			t.Run(declaredMode+"/"+order, func(t *testing.T) {
				first, second := "seeded(())", "randInt(1, 6)"
				if order == "imported_first" {
					first, second = second, first
				}
				src := `module conflict_imported
import std/rand (randInt)
export func seeded() -> int ! {Rand[mode=seeded]} = 1
export func caller() -> int ! {Rand[mode=` + declaredMode + `]} {
  let ignored = ` + first + `;
  ` + second + `
}`
				err := check386(t, "conflict_imported", src)
				if declaredMode == "seeded" && err != nil {
					t.Fatalf("seeded must cover seeded+os requirements: %v", err)
				}
				if declaredMode == "os" && (err == nil ||
					!strings.Contains(err.Error(), "Rand requires mode=os|seeded; declaration provides mode=os")) {
					t.Fatalf("os conflict must name effect and modes: %v", err)
				}
			})
		}
	}
}

func TestRequirementUnionPreservesConflictingModesDeterministically(t *testing.T) {
	osRow := effectModeRow("os")
	seededRow := effectModeRow("seeded")
	for _, merged := range []*types.Row{
		unionRequiredEffectRows(osRow, seededRow),
		unionRequiredEffectRows(seededRow, osRow),
	} {
		if got := merged.Params["Rand"]["mode"]; got != "os|seeded" {
			t.Fatalf("conflicting modes collapsed; got %q, want os|seeded", got)
		}
	}
}

func TestLambdaModeMismatchUsesStructuredDiagnostic(t *testing.T) {
	err := formatLambdaEffectError("fixture:1:1", effectModeRow("seeded"), effectModeRow("os"))
	want := "Effect mode mismatch: Rand requires mode=seeded; declaration provides mode=os"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("lambda diagnostic %q does not contain %q", err, want)
	}
	if strings.Contains(err.Error(), "Missing effects:") {
		t.Fatalf("lambda mode mismatch printed Missing effects: %q", err)
	}
}

func TestDeclaredRowsRemainImmutableDuringCollection(t *testing.T) {
	limit, minimum := 7, 2
	declared, err := types.ElaborateEffectRowWithBudgets([]ast.EffectAnnotation{{
		Name:   "Rand",
		Budget: &limit,
		Min:    &minimum,
		Params: []ast.EffectParam{{Key: "mode", Value: "seeded"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	before := types.FormatEffectRow(declared)
	_ = unionRequiredEffectRows(cloneEffectRow(declared), effectModeRow("os"))
	_ = unionRequiredEffectRows(cloneEffectRow(declared), effectModeRow("crypto"))
	if after := types.FormatEffectRow(declared); after != before {
		t.Fatalf("stored declaration mutated: before %q, after %q", before, after)
	}
	if *declared.Budgets["Rand"] != limit || *declared.MinBudgets["Rand"] != minimum {
		t.Fatalf("stored budgets mutated: %#v %#v", declared.Budgets, declared.MinBudgets)
	}
	if got := declared.Params["Rand"]["mode"]; got != "seeded" {
		t.Fatalf("stored params mutated: got mode=%q", got)
	}
}

func TestEffectRowVariableImportsStillValidate(t *testing.T) {
	src := `module row_tail_guard
import std/io (println)
import std/list (mapE)

export func main() -> [int] ! {IO} =
  mapE(func(x: int) -> int ! {IO} { println(show(x)); x }, [1, 2])`
	if err := check386(t, "row_tail_guard", src); err != nil {
		t.Fatalf("std/list mapE row-variable declaration regressed: %v", err)
	}
}

func effectModeRow(mode string) *types.Row {
	return &types.Row{
		Kind:   types.EffectRow,
		Labels: map[string]types.Type{"Rand": types.Unit()},
		Params: map[string]map[string]string{"Rand": {"mode": mode}},
	}
}
