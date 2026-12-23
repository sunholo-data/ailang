package eval_harness

import (
	"encoding/json"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TST-VMDEF-05: the engine the child reports lands on the row, and a child that
// reports nothing leaves it out.
func TestEngineReachesTheRow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh as the child")
	}
	for script, want := range map[string]string{
		`printf vm > "$AILANG_ENGINE_REPORT"`: "vm",
		`true`:                                "",
	} {
		res := runReportingEngine(exec.Command("/bin/sh", "-c", script), 10*time.Second, "timed out")
		if res.ExitCode != 0 || res.Engine != want {
			t.Fatalf("%s: exit %d engine %q, want %q; %s", script, res.ExitCode, res.Engine, want, res.Stderr)
		}
		row := &RunMetrics{}
		(&RepairRunner{spec: &BenchmarkSpec{}}).populateMetrics(row, &attemptResult{RunResult: res})
		data, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		if row.Engine != want || strings.Contains(string(data), `"engine"`) != (want != "") {
			t.Errorf("%s: row engine %q, want %q", script, row.Engine, want)
		}
	}
}
