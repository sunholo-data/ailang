package bytecode

import (
	"os"
	"testing"

	"github.com/sunholo-data/ailang/internal/testutil"
)

func TestMain(m *testing.M) {
	testutil.LimitMemory(testutil.MemoryLimit)
	os.Exit(m.Run())
}
