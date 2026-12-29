package runner

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/kernel"
)

func TestKernelCompileTrace_Format(t *testing.T) {
	var buf bytes.Buffer
	m := &kernel.Module{
		Funcs: map[string]*kernel.Func{
			"bench/m.hotLoop": nil,
		},
		Refused: map[string]string{
			"bench/m.hofFunc":   "uses closure",
			"bench/m.adtSwitch": "unsupported opcode",
		},
	}
	writeKernelTrace(&buf, m, nil)
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	want := []string{
		"compile-trace: bench/m.adtSwitch: refused: unsupported opcode",
		"compile-trace: bench/m.hofFunc: refused: uses closure",
		"compile-trace: bench/m.hotLoop: compiled",
	}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines:\n%s", len(lines), buf.String())
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, lines[i], want[i])
		}
	}
}

func TestKernelCompileTrace_EnvGate(t *testing.T) {
	e := kernelProgram(t, "trace_gate", `
export pure func sumN(n: int, acc: int) -> int =
  if n <= 0 then acc else sumN(n - 1, acc + n)

export pure func runSum(n: int) -> int = sumN(n, 0)

export pure func greet(s: string) -> string = s
`)

	t.Run("unset_emits_nothing", func(t *testing.T) {
		t.Setenv(envCompileTrace, "")
		out := stderrOf(t, func() {
			if _, err := kernelCall(t, e, &kernel.Options{}, t.Context(), "runSum", bytecode.NewInt(10)); err != nil {
				t.Fatal(err)
			}
		})
		if out != "" {
			t.Fatalf("expected zero stderr output when %s is unset, got:\n%s", envCompileTrace, out)
		}
	})

	t.Run("enabled_logs_compiled_and_refused", func(t *testing.T) {
		t.Setenv(envCompileTrace, "1")
		out := stderrOf(t, func() {
			if _, err := kernelCall(t, e, &kernel.Options{}, t.Context(), "runSum", bytecode.NewInt(10)); err != nil {
				t.Fatal(err)
			}
		})
		if !strings.Contains(out, "compile-trace: ") {
			t.Fatalf("expected compile-trace lines when %s=1, got:\n%s", envCompileTrace, out)
		}
		if !strings.Contains(out, "sumN: compiled") {
			t.Fatalf("expected sumN to be logged as compiled, got:\n%s", out)
		}
	})

	t.Run("each_function_once", func(t *testing.T) {
		t.Setenv(envCompileTrace, "1")
		out := stderrOf(t, func() { hotRun(t, kernelProgram(t, "hot", kernelHot), "callsOften", 3000) })
		lines := strings.Split(strings.TrimSpace(out), "\n")
		seen := map[string]bool{}
		for _, line := range lines {
			if name := strings.Split(line, ": ")[1]; seen[name] && strings.Contains(line, "refused") {
				t.Errorf("twice: %s", line)
			} else {
				seen[name] = true
			}
		}
		if !seen["bench/hot.callsOften"] || !seen["bench/hot.outer"] {
			t.Errorf("a busy function is missing:\n%s", out)
		}
	})
}

// stderrOf is what fn writes to stderr.
func stderrOf(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	defer func() { os.Stderr = orig }()
	fn()
	_ = w.Close()
	out, _ := io.ReadAll(r)
	_ = r.Close()
	return string(out)
}
