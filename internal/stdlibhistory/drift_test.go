package stdlibhistory_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/importhint"
	"github.com/sunholo-data/ailang/internal/stdlibhistory"
)

// TestLedgerMatchesLiveStdlib regenerates the current release's export set
// from live std/**/*.ail and fails on any drift against the embedded ledger.
// Adding a new stdlib export without regenerating the ledger fails this test
// before the release can ship (M-PKG-VERSION-FLOOR-CONTRACT Phase 1).
func TestLedgerMatchesLiveStdlib(t *testing.T) {
	stdDir := filepath.Join("..", "..", "std")
	if _, err := os.Stat(stdDir); err != nil {
		t.Fatalf("cannot locate std/ at %s: %v", stdDir, err)
	}

	type key struct{ mod, name string }
	live := map[key]stdlibhistory.ScannedExport{}

	err := filepath.WalkDir(stdDir, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if d.Name() != "." && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".ail") {
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		mod, exports := stdlibhistory.ScanSource(data)
		if mod == "" {
			return nil
		}
		for _, exp := range exports {
			live[key{mod: mod, name: exp.Name}] = exp
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk std/: %v", err)
	}

	ledger := stdlibhistory.Default()
	var missing []string
	var wronglyRemoved []string
	for k := range live {
		row, ok := ledger.Lookup(k.mod, k.name)
		if !ok {
			missing = append(missing, k.mod+"."+k.name)
			continue
		}
		if row.Removed != "" {
			wronglyRemoved = append(wronglyRemoved, k.mod+"."+k.name+" (marked removed in "+row.Removed+")")
		}
		if row.Introduced == "" {
			t.Errorf("live export %s.%s has empty introduced version", k.mod, k.name)
		}
	}
	if len(missing) > 0 {
		t.Errorf("live std/ exports missing from embedded ledger (run `go run ./tools/stdlib-history`): %v", missing)
	}
	if len(wronglyRemoved) > 0 {
		t.Errorf("live std/ exports still marked removed in ledger (run `go run ./tools/stdlib-history`): %v", wronglyRemoved)
	}

	var staleLive []string
	for _, row := range ledger.Rows() {
		if row.Removed != "" {
			continue
		}
		if _, ok := live[key{mod: row.Module, name: row.Name}]; !ok {
			staleLive = append(staleLive, row.Module+"."+row.Name)
		}
	}
	if len(staleLive) > 0 {
		t.Errorf("ledger rows marked live but absent from std/ (run `go run ./tools/stdlib-history`): %v", staleLive)
	}
}

// TestLedgerAgreesWithStdlibRenames ensures every pre-1.0 rename in
// importhint.StdlibRenames has a matching removed row + live replacement row
// in the embedded ledger so the runtime IMP010 hints and publish-time PUB027
// checks cannot drift apart.
func TestLedgerAgreesWithStdlibRenames(t *testing.T) {
	ledger := stdlibhistory.Default()
	for _, ren := range importhint.StdlibRenames {
		oldRow, ok := ledger.Lookup(ren.Module, ren.Old)
		if !ok {
			t.Errorf("rename %s.%s -> %s: old name missing from ledger", ren.Module, ren.Old, ren.New)
			continue
		}
		if oldRow.Removed == "" {
			t.Errorf("rename %s.%s -> %s: old name has empty removed release", ren.Module, ren.Old, ren.New)
		}
		if oldRow.Replacement != ren.New {
			t.Errorf("rename %s.%s: ledger replacement = %q, want %q", ren.Module, ren.Old, oldRow.Replacement, ren.New)
		}
		newRow, ok := ledger.Lookup(ren.Module, ren.New)
		if !ok {
			t.Errorf("rename %s.%s -> %s: replacement missing from ledger", ren.Module, ren.Old, ren.New)
			continue
		}
		if newRow.Removed != "" {
			t.Errorf("rename %s.%s -> %s: replacement unexpectedly marked removed in %s", ren.Module, ren.Old, ren.New, newRow.Removed)
		}
	}
}
