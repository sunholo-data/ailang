package messaging

import (
	"testing"

	"github.com/sunholo-data/ailang/pkg/pkgmeta"
)

// The marker is defined twice so internal/ops/messaging need not import iface.
// The check uses pkg/pkgmeta.ContractsMarker so internal/ops stays free of
// direct internal/* imports (M-PLATFORM-SPLIT Stage 3A).
func TestContractsMarker_MatchesIface(t *testing.T) {
	if pkgmeta.ContractsMarker != SignatureContractsMarker {
		t.Fatalf("pkgmeta %q != messaging %q", pkgmeta.ContractsMarker, SignatureContractsMarker)
	}
}
