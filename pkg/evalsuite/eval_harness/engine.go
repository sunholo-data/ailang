package eval_harness

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
)

// runReportingEngine is runGuarded for an `ailang run` child. It asks the child
// which engine ran the program and puts the answer in RunResult.Engine. The
// question travels in an environment variable and not in a flag: an ailang
// binary that predates it ignores a variable but refuses an unknown flag. No
// answer leaves Engine empty, which reads as unmeasured.
func runReportingEngine(cmd *exec.Cmd, timeout time.Duration, timeoutMsg string) *RunResult {
	dir, err := os.MkdirTemp("", "ailang-engine-")
	if err != nil {
		return runGuarded(cmd, timeout, timeoutMsg)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	report := filepath.Join(dir, "engine")
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Env = append(cmd.Env, config.EnvEngineReport+"="+report)
	res := runGuarded(cmd, timeout, timeoutMsg)
	if data, err := os.ReadFile(report); err == nil { // #nosec G304 -- a path made above
		res.Engine = strings.TrimSpace(string(data))
	}
	return res
}
