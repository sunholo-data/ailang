package pkgmeta_test

import (
	"testing"

	"github.com/sunholo-data/ailang/pkg/pkgmeta"
)

func TestPkgmetaExports(t *testing.T) {
	if pkgmeta.ContractsMarker == "" {
		t.Fatal("ContractsMarker must be non-empty")
	}
	if pkgmeta.VersionHistorySchema == "" {
		t.Fatal("VersionHistorySchema must be non-empty")
	}
	v, err := pkgmeta.BumpSemver("1.2.3", "minor")
	if err != nil || v != "1.3.0" {
		t.Fatalf("BumpSemver(1.2.3, minor) = (%q, %v), want (1.3.0, nil)", v, err)
	}
}
