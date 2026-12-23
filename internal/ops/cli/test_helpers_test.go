package cli

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	testutil "github.com/sunholo-data/ailang/internal/ops/opstest"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w
	done := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		done <- buf.String()
	}()
	fn()
	_ = w.Close()
	os.Stdout = orig
	return <-done
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stderr = w
	done := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		done <- buf.String()
	}()
	fn()
	_ = w.Close()
	os.Stderr = orig
	return <-done
}

func noCloudIdentity(t *testing.T) {
	t.Helper()
	testutil.SetHomeDir(t, t.TempDir())
	for _, v := range []string{"AILANG_CLOUD_PROJECT", "GOOGLE_CLOUD_PROJECT", "AILANG_CLOUD_REGION",
		"GOOGLE_CLOUD_REGION", "AILANG_MESSAGES_PROJECT", "AILANG_COORDINATOR_SERVICE", "AILANG_CONFIG",
		"AILANG_STRICT_CONFIG"} {
		t.Setenv(v, "")
	}
	t.Setenv("AILANG_NO_METADATA", "1")
}

func sendLikeFlagSet() *flag.FlagSet {
	fs := flag.NewFlagSet("send", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.String("title", "", "")
	fs.String("from", "", "")
	fs.String("type", "", "")
	fs.Bool("force", false, "")
	fs.Bool("github", false, "")
	return fs
}

var (
	opsAilangBinOnce   sync.Once
	opsAilangBinPath   string
	opsAilangBinOutput string
	opsAilangBinErr    error
)

func buildAilang(t *testing.T) string {
	t.Helper()
	opsAilangBinOnce.Do(func() {
		projectRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
		if err != nil {
			opsAilangBinErr = err
			return
		}
		binName := "ailang"
		if runtime.GOOS == "windows" {
			binName = "ailang.exe"
		}
		dir, err := os.MkdirTemp("", "ailang-ops-test-bin")
		if err != nil {
			opsAilangBinErr = err
			return
		}
		opsAilangBinPath = filepath.Join(dir, binName)
		stdout, stderr, exitCode := testutil.RunBounded(t, projectRoot, 120*time.Second, "go", "build", "-o", opsAilangBinPath, "./cmd/ailang")
		opsAilangBinOutput = stdout + stderr
		if exitCode != 0 {
			opsAilangBinErr = fmt.Errorf("go build exited with code %d", exitCode)
		}
	})
	if opsAilangBinErr != nil {
		t.Fatalf("failed to build ailang binary: %v\n%s", opsAilangBinErr, opsAilangBinOutput)
	}
	return opsAilangBinPath
}

func runAilangBin(t *testing.T, binPath string, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	projectRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("failed to get project root: %v", err)
	}
	return testutil.RunBounded(t, projectRoot, 60*time.Second, binPath, args...)
}
