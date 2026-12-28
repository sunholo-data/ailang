package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// The off tier used to stop span collection only: a run still sent its root
// span, which names the program's file, and waited for the exporter.
func TestTraceOffSendsNoTraces(t *testing.T) {
	bin := buildAilang(t)
	var traces atomic.Int32
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/traces" {
			traces.Add(1)
		}
	}))
	defer collector.Close()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "t.ail"), []byte("module t\nimport std/io (println)\nexport func main() -> () ! {IO} { println(\"hi\") }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var base []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "OTEL_") && !strings.HasPrefix(kv, "OTLP_") && !strings.HasPrefix(kv, "AILANG_TRACE") && !strings.HasPrefix(kv, "AILANG_NO_TRACE=") {
			base = append(base, kv)
		}
	}
	base = append(base, "OTEL_EXPORTER_OTLP_ENDPOINT="+collector.URL, "NO_PROXY=127.0.0.1,localhost")

	for _, tc := range []struct {
		name, env, flag string
		want            bool
	}{
		{"default", "", "", true},
		{"env off", "AILANG_TRACE=off", "", false},
		{"legacy no-trace", "AILANG_NO_TRACE=1", "", false},
		{"flag off", "", "off", false},
		{"flag wins over env", "AILANG_TRACE=off", "standard", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traces.Store(0)
			args := []string{"run", "--quiet", "--caps", "IO", "--entry", "main"}
			if tc.flag != "" {
				args = append(args, "--trace-tier", tc.flag)
			}
			cmd := exec.Command(bin, append(args, "t.ail")...)
			cmd.Dir = dir
			cmd.Env = append([]string{}, base...)
			if tc.env != "" {
				cmd.Env = append(cmd.Env, tc.env)
			}
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), "hi") {
				t.Fatalf("run failed: %v\n%s", err, out)
			}
			if got := traces.Load() > 0; got != tc.want {
				t.Errorf("collector received traces = %v, want %v", got, tc.want)
			}
		})
	}
}
