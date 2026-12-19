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
}
