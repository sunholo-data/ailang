package testutil

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestLimitMemory(t *testing.T) {
	if os.Getenv("LIMIT_MEMORY_CHILD") != "" {
		LimitMemory(300 << 20)
		var kept [][]byte
		for range 80 { // 800 MB, if nothing stops it
			b := make([]byte, 10<<20)
			for i := range b {
				b[i] = 1
			}
			kept = append(kept, b)
			time.Sleep(20 * time.Millisecond)
		}
		t.Logf("kept %d", len(kept))
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestLimitMemory$", "-test.v")
	cmd.Env = append(os.Environ(), "LIMIT_MEMORY_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "more than its limit of 300 MB") {
		t.Fatalf("the child was not stopped: %v\n%s", err, out)
	}
}

func TestPeakResidentIsInBytes(t *testing.T) {
	got := peakResident()
	if got == 0 {
		t.Skip("not known on this system")
	}
	if got < 1<<20 || got > 64<<30 {
		t.Errorf("peak %d bytes", got)
	}
}
