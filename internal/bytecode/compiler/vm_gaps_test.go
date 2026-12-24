package compiler

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/builtins"
)

const vmGapsFile = "testdata/vm_gaps.txt"

// testdata/vm_gaps.txt lists every registered built-in the VM cannot run
// (M-VM-FULL-COVERAGE). A new built-in must run on the VM or be added there
// with intent, and one that gains VM support must be removed.
func TestVMGapsAreListed(t *testing.T) {
	var missing []string
	for name := range builtins.AllSpecs() {
		lowered := "_" + name
		_, native := builtinIndex[lowered]
		_, hof := hofBuiltinIndex[lowered]
		_, effect := effectBuiltinIndex[lowered]
		if !native && !hof && !effect && name != "::" { // `::` is the CONS instruction
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	data, err := os.ReadFile(vmGapsFile)
	if err != nil {
		t.Fatal(err)
	}
	listed := strings.Fields(string(data))
	for _, name := range missing {
		if !slices.Contains(listed, name) {
			t.Errorf("%s does not run on the VM and is not in %s", name, vmGapsFile)
		}
	}
	for _, name := range listed {
		if !slices.Contains(missing, name) {
			t.Errorf("%s runs on the VM (or is gone): remove it from %s", name, vmGapsFile)
		}
	}
}
