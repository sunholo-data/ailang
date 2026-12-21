package claude

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/executor"
)

// The 2026-12-03 failure: claude wrote its result, then stayed alive behind background
// shells holding its stdout, and the run was banked as a timeout. The executor must end
// the run on the result event, kill the leftovers, and keep the result.
func TestClaudeRunEndsAtResultEvenIfProcessLingers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake binary uses /bin/sh")
	}
	old := resultExitGrace
	resultExitGrace = 300 * time.Millisecond
	defer func() { resultExitGrace = old }()

	dir := t.TempDir()
	fixture := claudeFixturePath(t, claudeStreamFixture)
	script := filepath.Join(dir, "claude")
	// A background child inherits stdout, as Claude Code's backgrounded Bash commands do,
	// so EOF never arrives while it lives; the foreground then lingers as well.
	body := fmt.Sprintf(`#!/bin/sh
case "$1" in
  --version) echo "2.0.0 (fake)" ; exit 0 ;;
esac
cat %q
sleep 300 &
sleep 300
`, fixture)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	res := runFakeClaude(t, script, t.TempDir(), &executor.NoOpEventHandler{}, 0)
	if took := time.Since(start); took > 20*time.Second {
		t.Fatalf("run took %v: it waited on the lingering process instead of ending at the result", took)
	}
	if res.FinishReason == executor.FinishTimeout {
		t.Fatalf("banked as timeout (Error %q); the result event was discarded", res.Error)
	}
	if !res.Success {
		t.Errorf("Success = false (Error %q); the fixture's result is a success", res.Error)
	}
}
