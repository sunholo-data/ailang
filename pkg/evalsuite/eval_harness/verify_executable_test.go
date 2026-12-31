package eval_harness

import (
	"errors"
	"os"
	"testing"
)

// D-30: the parent parses counters emitted by its own ai-check subcommand.
// Inspect the path without launching the Go test binary as a verifier.
func TestAICheckExecutable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	want, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	got, err := aiCheckExecutable("", os.Executable)
	if err != nil || got != want {
		t.Fatalf("default verifier = %q, %v, want %q", got, err, want)
	}

	unavailable := errors.New("executable unavailable")
	fail := func() (string, error) { return "", unavailable }
	got, err = aiCheckExecutable("", fail)
	if got != "" || !errors.Is(err, unavailable) {
		t.Fatalf("failed lookup = %q, %v, want no path and original error", got, err)
	}

	got, err = aiCheckExecutable(want, fail)
	if err != nil || got != want {
		t.Fatalf("explicit verifier = %q, %v, want %q", got, err, want)
	}
}
