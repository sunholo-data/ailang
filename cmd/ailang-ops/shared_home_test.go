package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/opskit/telemetry"
	"github.com/sunholo-data/ailang/internal/ops/opstest"
	"github.com/sunholo-data/ailang/pkg/sqliteopen"
	"github.com/sunholo-data/ailang/pkg/statedir"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// TestTwoBinarySharedHomeContract builds both the language-only `ailang`
// (-tags ailang_lang) and standalone `ailang-ops` into one temp directory and
// verifies the cross-binary runtime contracts (M-PLATFORM-SPLIT Stage 3A):
//  1. Bidirectional delegation works between the two real binaries.
//  2. Both agree on pkg/statedir under a shared HOME and read/write SQLite
//     through pkg/sqliteopen cleanly.
//  3. W3C TRACEPARENT survives process-boundary propagation.
func TestTwoBinarySharedHomeContract(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX binary layout test")
	}

	binDir := t.TempDir()
	sharedHome := t.TempDir()
	langBin := filepath.Join(binDir, "ailang")
	opsBin := filepath.Join(binDir, "ailang-ops")

	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("repo root: %v", err)
	}

	if out, err := exec.Command("go", "build", "-tags", "ailang_lang", "-o", langBin, filepath.Join(repoRoot, "cmd", "ailang")).CombinedOutput(); err != nil {
		t.Fatalf("build ailang (-tags ailang_lang): %v\n%s", err, out)
	}
	if out, err := exec.Command("go", "build", "-o", opsBin, filepath.Join(repoRoot, "cmd", "ailang-ops")).CombinedOutput(); err != nil {
		t.Fatalf("build ailang-ops: %v\n%s", err, out)
	}

	baseEnv := []string{
		"HOME=" + sharedHome,
		"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
	}

	// 1. ailang delegates ops command -> ailang-ops.
	t.Run("ailang delegates messages --help to ailang-ops", func(t *testing.T) {
		cmd := exec.Command(langBin, "messages", "--help")
		cmd.Env = baseEnv
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("ailang messages --help failed: %v\n%s", err, out)
		}
		if !strings.Contains(strings.ToLower(string(out)), "messages") {
			t.Fatalf("unexpected help output:\n%s", out)
		}
	})

	// 2. ailang-ops delegates language command -> ailang.
	t.Run("ailang-ops delegates doctor builtins to ailang", func(t *testing.T) {
		cmd := exec.Command(opsBin, "doctor", "builtins")
		cmd.Env = baseEnv
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("ailang-ops doctor builtins failed: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "builtins are valid") {
			t.Fatalf("unexpected doctor builtins output:\n%s", out)
		}
	})

	// 2b. Companion --version probes must be single-hop (no mutual recursion).
	t.Run("companion version probe is single-hop and fast", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			bin     string
			wantSub string
		}{
			{"ailang --version", langBin, "Ops:"},
			{"ailang-ops --version", opsBin, "Lang:"},
		} {
			start := time.Now()
			cmd := exec.Command(tc.bin, "--version")
			cmd.Env = baseEnv
			out, err := cmd.CombinedOutput()
			elapsed := time.Since(start)
			if err != nil {
				t.Fatalf("%s failed: %v\n%s", tc.name, err, out)
			}
			if !strings.Contains(string(out), tc.wantSub) {
				t.Fatalf("%s output missing %q:\n%s", tc.name, tc.wantSub, out)
			}
			if elapsed > 1500*time.Millisecond {
				t.Fatalf("%s took %v (expected <1.5s; possible version probe recursion)", tc.name, elapsed)
			}
		}
	})

	// 3. Shared HOME: pkg/statedir and pkg/sqliteopen agree on the same DB file.
	t.Run("shared HOME statedir and sqliteopen parity", func(t *testing.T) {
		opstest.SetHomeDir(t, sharedHome)
		t.Setenv("AILANG_STATE_DIR", "")
		dir, err := statedir.Dir()
		if err != nil {
			t.Fatalf("statedir.Dir(): %v", err)
		}
		wantDir := filepath.Join(sharedHome, ".ailang", "state")
		if filepath.ToSlash(dir) != filepath.ToSlash(wantDir) {
			t.Fatalf("statedir.Dir() = %q, want %q", dir, wantDir)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir state dir: %v", err)
		}
		dbPath := filepath.Join(dir, "contract_test.db")
		db, err := sqliteopen.Open(dbPath, sqliteopen.Options{})
		if err != nil {
			t.Fatalf("sqliteopen.Open: %v", err)
		}
		defer db.Close()
		if _, err := db.Exec(`CREATE TABLE kv (k TEXT PRIMARY KEY, v TEXT); INSERT INTO kv VALUES ('split', 'stage3a');`); err != nil {
			t.Fatalf("write sqlite: %v", err)
		}
		db2, err := sqliteopen.Open(dbPath, sqliteopen.Options{})
		if err != nil {
			t.Fatalf("sqliteopen.Open (reader): %v", err)
		}
		defer db2.Close()
		var got string
		if err := db2.QueryRow(`SELECT v FROM kv WHERE k = 'split'`).Scan(&got); err != nil || got != "stage3a" {
			t.Fatalf("readback = (%q, %v), want (stage3a, nil)", got, err)
		}
	})

	// 4. W3C TRACEPARENT survives ExtractTraceContext / InjectTraceContext.
	t.Run("W3C traceparent preservation", func(t *testing.T) {
		prevProp := otel.GetTextMapPropagator()
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
			propagation.TraceContext{},
			propagation.Baggage{},
		))
		t.Cleanup(func() { otel.SetTextMapPropagator(prevProp) })

		const wantTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"
		const wantSpanID = "00f067aa0ba902b7"
		t.Setenv("TRACEPARENT", "00-"+wantTraceID+"-"+wantSpanID+"-01")
		ctx := telemetry.ExtractTraceContext(context.Background())
		sc := trace.SpanContextFromContext(ctx)
		if !sc.IsValid() || sc.TraceID().String() != wantTraceID {
			t.Fatalf("extracted TraceID = %q (valid=%v), want %q", sc.TraceID().String(), sc.IsValid(), wantTraceID)
		}
		injected := telemetry.InjectTraceContext(ctx, nil)
		found := false
		for _, kv := range injected {
			if strings.HasPrefix(kv, "TRACEPARENT=00-"+wantTraceID+"-") {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("InjectTraceContext did not preserve trace ID %s: %v", wantTraceID, injected)
		}
	})
}
