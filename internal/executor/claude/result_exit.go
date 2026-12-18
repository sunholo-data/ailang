package claude

import (
	"os/exec"
	"time"

	"github.com/sunholo-data/ailang/internal/proctree"
)

// resultExitGrace is how long claude may linger after its result event before the
// executor ends it. A normal exit takes well under a second.
var resultExitGrace = 10 * time.Second // a var only so tests can shorten it

// waitAfterResult waits for a claude process that has already written its result event.
//
// Why not just cmd.Wait (measured 2026-12-03, claude-haiku-5-5 on cp_60149/python): the
// agent's test command hung, Claude Code's 120 s Bash cap moved it to the BACKGROUND
// rather than killing it, and that happened three times. The agent then fixed its bug and
// wrote a solution that passes 35/35, and claude emitted its result at 7.5 minutes. The
// process did not exit — it stayed up behind its background shells — so the executor kept
// reading until the 10-minute timeout, and the timeout path discarded the result: a solved
// task banked as `timeout`.
//
// The run is over once the result is in. A process still alive after the grace period is
// killed with its group, and that kill is not an error: the caller banks the result it
// already holds. An exit of its own within the grace period reports as before.
func waitAfterResult(cmd *exec.Cmd, grace time.Duration) error {
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		return err
	case <-time.After(grace):
		proctree.Kill(cmd)
		<-exited // WaitDelay (proctree.Configure) bounds this once the group is dead
		return nil
	}
}
