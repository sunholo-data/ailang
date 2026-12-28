package pkg

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/stdlibhistory"
)

func TestCollectStdlibImportsFromSource(t *testing.T) {
	t.Run("selective import and symbol alias", func(t *testing.T) {
		src := `module demo/core
import std/list (nthOr as pick, length)
import std/option (Some, None)
import pkg/sunholo/other/mod (foo)
import ./local (bar)

export func run(xs: [int]) -> int = pick(xs, 0, 0)
`
		refs := CollectStdlibImportsFromSource("core.ail", []byte(src))
		want := map[string]bool{
			"std/list.nthOr":  true,
			"std/list.length": true,
			"std/option.Some": true,
			"std/option.None": true,
		}
		if len(refs) != len(want) {
			t.Fatalf("got %d refs %+v, want %d", len(refs), refs, len(want))
		}
		for _, r := range refs {
			key := r.Module + "." + r.Name
			if !want[key] {
				t.Errorf("unexpected ref %s", key)
			}
		}
	})

	t.Run("module alias member access in body, contract, and test", func(t *testing.T) {
		src := `module demo/alias
import std/list as L

export func f(xs: [int]) -> int
  ensures { L.headOr(xs, 0) >= 0 }
{
  L.nthOr(xs, 1, 0)
}

test "uses alias" {
  let _ = L.lastOr([1, 2], 0);
  true
}
`
		refs := CollectStdlibImportsFromSource("alias.ail", []byte(src))
		got := map[string]bool{}
		for _, r := range refs {
			got[r.Module+"."+r.Name] = true
		}
		for _, k := range []string{"std/list.nthOr", "std/list.headOr", "std/list.lastOr"} {
			if !got[k] {
				t.Errorf("missing expected alias member ref %s; got %+v", k, refs)
			}
		}
	})

	t.Run("shadowed alias is NOT reported", func(t *testing.T) {
		src := `module demo/shadow
import std/list as L

export func shadowedParam(L: { nthOr: int }) -> int = L.nthOr

export func shadowedLet() -> int {
  let L = { headOr: 42 };
  L.headOr
}
`
		refs := CollectStdlibImportsFromSource("shadow.ail", []byte(src))
		if len(refs) != 0 {
			t.Fatalf("expected shadowed alias accesses to be ignored, got %+v", refs)
		}
	})
}

func TestAuditStdlibFloor(t *testing.T) {
	t.Run("stale floor rejects nthOr and names v0.60.3", func(t *testing.T) {
		dir := t.TempDir()
		src := `module demo/core
import std/list (nthOr)

export func pick(xs: [int]) -> int = nthOr(xs, 0, 0)
`
		if err := os.WriteFile(filepath.Join(dir, "core.ail"), []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
		viols, err := AuditStdlibFloor(dir, ">=0.54.18")
		if err != nil {
			t.Fatalf("AuditStdlibFloor error: %v", err)
		}
		if len(viols) != 1 {
			t.Fatalf("expected 1 violation, got %+v", viols)
		}
		if viols[0].Kind != stdlibhistory.ViolationBeforeFloor || viols[0].Introduced != "v0.60.3" {
			t.Errorf("unexpected violation: %+v", viols[0])
		}
	})

	t.Run("removed pre-1.0 name rejected with replacement", func(t *testing.T) {
		dir := t.TempDir()
		src := `module demo/relativity
import std/list (nth_or)

export func pick(xs: [int]) -> int = nth_or(xs, 0, 0)
`
		if err := os.WriteFile(filepath.Join(dir, "relativity.ail"), []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
		viols, err := AuditStdlibFloor(dir, ">=0.45.0")
		if err != nil {
			t.Fatalf("AuditStdlibFloor error: %v", err)
		}
		if len(viols) != 1 {
			t.Fatalf("expected 1 violation, got %+v", viols)
		}
		if viols[0].Kind != stdlibhistory.ViolationRemovedInRange || viols[0].Removed != "v0.64.0" || viols[0].Replacement != "nthOr" {
			t.Errorf("unexpected violation: %+v", viols[0])
		}
	})

	t.Run("consistent floor passes clean", func(t *testing.T) {
		dir := t.TempDir()
		src := `module demo/ok
import std/list (nthOr, headOr)
import std/option (Some, None)

export func pick(xs: [int]) -> int = nthOr(xs, 0, headOr(xs, 0))
`
		if err := os.WriteFile(filepath.Join(dir, "ok.ail"), []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
		viols, err := AuditStdlibFloor(dir, ">=0.60.3")
		if err != nil {
			t.Fatalf("AuditStdlibFloor error: %v", err)
		}
		if len(viols) != 0 {
			t.Fatalf("expected 0 violations, got %+v", viols)
		}
	})

	t.Run("built-in structural type constructors Map and Array are accepted", func(t *testing.T) {
		dir := t.TempDir()
		src := `module demo/types
import std/map (Map, empty)
import std/array (Array)

export func m() -> Map[string, int] = empty()
export func id(xs: Array[int]) -> Array[int] = xs
`
		if err := os.WriteFile(filepath.Join(dir, "types.ail"), []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
		viols, err := AuditStdlibFloor(dir, ">=0.54.18")
		if err != nil {
			t.Fatalf("AuditStdlibFloor error: %v", err)
		}
		if len(viols) != 0 {
			t.Fatalf("expected 0 violations for std/map (Map) and std/array (Array), got %+v", viols)
		}
	})

	t.Run("wrong-module import of Map is still rejected", func(t *testing.T) {
		dir := t.TempDir()
		src := `module demo/wrong
import std/list (Map)

export func f(x: int) -> int = x
`
		if err := os.WriteFile(filepath.Join(dir, "wrong.ail"), []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
		viols, err := AuditStdlibFloor(dir, ">=0.60.3")
		if err != nil {
			t.Fatalf("AuditStdlibFloor error: %v", err)
		}
		if len(viols) != 1 || viols[0].Kind != stdlibhistory.ViolationUnknownSymbol || viols[0].Module != "std/list" || viols[0].Name != "Map" {
			t.Fatalf("expected unknown-symbol violation for std/list.Map, got %+v", viols)
		}
	})

	t.Run("FilterDevStdlibViolations filters embedded unknown and current-head symbols only", func(t *testing.T) {
		currentGen := stdlibhistory.Default().GeneratedFrom()
		in := []stdlibhistory.Violation{
			// Embedded symbol missing from an older ledger.
			{Module: "std/math", Name: "sin", Kind: stdlibhistory.ViolationUnknownSymbol},
			// Embedded symbol newly recorded under the ledger's current head version.
			{Module: "std/math", Name: "lgamma", Kind: stdlibhistory.ViolationBeforeFloor, Introduced: currentGen},
			// Genuine typo (not in embedded std/).
			{Module: "std/math", Name: "noSuchFunctionXYZ", Kind: stdlibhistory.ViolationUnknownSymbol},
			// Stale floor for an already-released symbol (v0.60.3 != currentGen).
			{Module: "std/list", Name: "nthOr", Kind: stdlibhistory.ViolationBeforeFloor, Introduced: "v0.60.3"},
		}
		rem, ov := FilterDevStdlibViolations(in)
		if len(ov) != 2 {
			t.Fatalf("expected 2 overlay entries, got %+v", ov)
		}
		if len(rem) != 2 {
			t.Fatalf("expected 2 remaining violations, got %+v", rem)
		}
		if rem[0].Name != "noSuchFunctionXYZ" || rem[1].Name != "nthOr" {
			t.Fatalf("unexpected remaining violations: %+v", rem)
		}
	})

	t.Run("unreleased embedded stdlib symbols require AILANG_DEV_STDLIB=1", func(t *testing.T) {
		currentGen := stdlibhistory.Default().GeneratedFrom()
		// Find a live embedded symbol introduced in the current head generation.
		var devRow *stdlibhistory.Row
		for _, r := range stdlibhistory.Default().Rows() {
			if r.Introduced == currentGen && r.Removed == "" && (r.Kind == "func" || r.Kind == "pure") && IsInEmbeddedStdlib(r.Module, r.Name) {
				rc := r
				devRow = &rc
				break
			}
		}
		if devRow == nil {
			t.Skipf("no new symbols introduced in current ledger generation %s", currentGen)
		}

		dir := t.TempDir()
		src := "module demo/dev\nimport " + devRow.Module + " (" + devRow.Name + ")\n\nexport func g(x: int) -> int = x\n"
		if err := os.WriteFile(filepath.Join(dir, "dev.ail"), []byte(src), 0644); err != nil {
			t.Fatal(err)
		}

		// Strict default: symbols from the current head fail PUB027 against an older floor.
		t.Setenv(DevStdlibOverlayEnv, "")
		strictViols, err := AuditStdlibFloor(dir, ">=0.54.18")
		if err != nil {
			t.Fatalf("AuditStdlibFloor strict error: %v", err)
		}
		if len(strictViols) != 1 || strictViols[0].Name != devRow.Name {
			t.Fatalf("strict mode: expected 1 violation for %s.%s, got %+v", devRow.Module, devRow.Name, strictViols)
		}

		// Dev overlay: symbols present in embedded std/ at currentGen are allowed cleanly.
		t.Setenv(DevStdlibOverlayEnv, "1")
		devViols, err := AuditStdlibFloor(dir, ">=0.54.18")
		if err != nil {
			t.Fatalf("AuditStdlibFloor dev error: %v", err)
		}
		if len(devViols) != 0 {
			t.Fatalf("dev mode: expected 0 violations for embedded std/ symbol %s.%s, got %+v", devRow.Module, devRow.Name, devViols)
		}
	})

	t.Run("AILANG_DEV_STDLIB=1 does not suppress typos or stale floors", func(t *testing.T) {
		dir := t.TempDir()
		src := `module demo/strict_still
import std/math (noSuchFunctionXYZ)
import std/list (nthOr)

export func f(xs: [int]) -> int = nthOr(xs, 0, 0)
`
		if err := os.WriteFile(filepath.Join(dir, "strict_still.ail"), []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
		t.Setenv(DevStdlibOverlayEnv, "1")
		viols, err := AuditStdlibFloor(dir, ">=0.54.18")
		if err != nil {
			t.Fatalf("AuditStdlibFloor error: %v", err)
		}
		got := map[string]stdlibhistory.ViolationKind{}
		for _, v := range viols {
			got[v.Module+"."+v.Name] = v.Kind
		}
		if len(got) != 2 {
			t.Fatalf("expected 2 violations (typo + stale floor), got %+v", viols)
		}
		if got["std/math.noSuchFunctionXYZ"] != stdlibhistory.ViolationUnknownSymbol {
			t.Errorf("expected typo violation, got %+v", viols)
		}
		if got["std/list.nthOr"] != stdlibhistory.ViolationBeforeFloor {
			t.Errorf("expected stale-floor violation, got %+v", viols)
		}
	})
}
