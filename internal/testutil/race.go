package testutil

import "testing"

// SkipUnderRace skips a test that asserts a time or allocation budget when
// the binary is built with -race. The race detector slows code 2-20x and
// inflates allocation, so such a budget measures the detector, not the code
// (the nightly race job, 2026-12-09: a 20 s check timeout, a 256 MB and a
// 32 MB allocation budget, a 250 ms latency budget). The test still runs in
// every non-race build — CI's test job — where its budget means something.
// reason names the budget, so the skip line in -v output explains itself.
func SkipUnderRace(t *testing.T, reason string) {
	t.Helper()
	if RaceEnabled {
		t.Skipf("-race build: %s", reason)
	}
}
