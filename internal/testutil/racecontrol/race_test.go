//go:build racecontrol

package racecontrol

import "testing"

// TestDeliberateDataRace writes n from two goroutines with no synchronisation.
// Under -race it must fail; without -race it passes.
func TestDeliberateDataRace(t *testing.T) {
	n := 0
	done := make(chan struct{})
	go func() {
		n++
		close(done)
	}()
	n++
	<-done
	if n == 0 {
		t.Fatal("unreachable")
	}
}
