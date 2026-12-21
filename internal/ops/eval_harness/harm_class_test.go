package eval_harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

// Banked rows fixtured per outcome get their harm class at Log, and it lands
// in the file. A row that printed the right output and then crashed did not
// pass (Passed, D2), so it is a wasted run, not a clean one.
func TestLogBanksHarmClass(t *testing.T) {
	dir := t.TempDir()
	logger := NewMetricsLogger(dir)
	for _, c := range []struct {
		name string
		row  RunMetrics
		want string
	}{
		{"passed", RunMetrics{CompileOk: true, RuntimeOk: true, StdoutOk: true}, policy.HarmNone},
		{"compile error", RunMetrics{}, policy.HarmH0},
		{"right output then crashed", RunMetrics{CompileOk: true, StdoutOk: true}, policy.HarmH0},
		{"caller already classified", RunMetrics{CompileOk: true, RuntimeOk: true, StdoutOk: true, HarmClass: policy.HarmH1}, policy.HarmH1},
	} {
		row := c.row
		row.ID, row.Lang, row.Model, row.EvalMode = "harm-"+c.name, "ailang", "m", EvalModeAgent
		if err := logger.Log(&row); err != nil {
			t.Fatal(err)
		}
		if row.HarmClass != c.want {
			t.Errorf("%s: harm_class %q, want %q", c.name, row.HarmClass, c.want)
		}
	}

	files, _ := filepath.Glob(filepath.Join(dir, "agent", "harm-passed_*.json"))
	if len(files) != 1 {
		t.Fatalf("want one banked file, got %v", files)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var banked map[string]interface{}
	if err := json.Unmarshal(raw, &banked); err != nil {
		t.Fatal(err)
	}
	if banked["harm_class"] != policy.HarmNone {
		t.Fatalf("banked harm_class = %v, want %q", banked["harm_class"], policy.HarmNone)
	}
}

// A row banked before the field existed reads back unclassified, never "none".
func TestHarmClassAbsentMeansUnclassified(t *testing.T) {
	var m RunMetrics
	if err := json.Unmarshal([]byte(`{"id":"old","stdout_ok":true,"compile_ok":true,"runtime_ok":true}`), &m); err != nil {
		t.Fatal(err)
	}
	if m.HarmClass != "" {
		t.Fatalf("an old row read back as %q", m.HarmClass)
	}
}
