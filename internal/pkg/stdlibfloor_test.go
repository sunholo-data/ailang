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

	t.Run("unreleased embedded stdlib symbols require AILANG_DEV_STDLIB=1", func(t *testing.T) {
		dir := t.TempDir()
		src := `module demo/dev
import std/math (lgamma)
import std/array (matmul)

export func g(x: float) -> float = lgamma(x)
`
		if err := os.WriteFile(filepath.Join(dir, "dev.ail"), []byte(src), 0644); err != nil {
			t.Fatal(err)
		}

		// Strict default: unreleased symbols not in the tagged ledger fail PUB027.
		t.Setenv(DevStdlibOverlayEnv, "")
		strictViols, err := AuditStdlibFloor(dir, ">=1.6.1")
		if err != nil {
			t.Fatalf("AuditStdlibFloor strict error: %v", err)
		}
		if len(strictViols) != 2 {
			t.Fatalf("strict mode: expected 2 unknown-symbol violations for lgamma and matmul, got %+v", strictViols)
		}
		for _, v := range strictViols {
			if v.Kind != stdlibhistory.ViolationUnknownSymbol {
				t.Errorf("strict mode: expected ViolationUnknownSymbol, got %+v", v)
			}
		}

		// Dev overlay: symbols present in embedded std/ are allowed cleanly.
		t.Setenv(DevStdlibOverlayEnv, "1")
		devViols, err := AuditStdlibFloor(dir, ">=1.6.1")
		if err != nil {
			t.Fatalf("AuditStdlibFloor dev error: %v", err)
		}
		if len(devViols) != 0 {
			t.Fatalf("dev mode: expected 0 violations for embedded std/ symbols, got %+v", devViols)
		}
	})

	t.Run("AILANG_DEV_STDLIB=1 does not suppress typos or stale floors", func(t *testing.T) {
		dir := t.TempDir()
		src := `module demo/strict_still
import std/math (lgamma, noSuchFunctionXYZ)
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
