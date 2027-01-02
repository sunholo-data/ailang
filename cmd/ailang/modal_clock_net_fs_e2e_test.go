package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/testutil"
)

const fsFixtureProbeSrc = `module fsfixtureprobe
import std/fs (readFile)
import std/io (println)

func readFixture(p: string) -> string ! {FS[mode=fixture]} = readFile(p)

export func main() -> () ! {FS[mode=fixture], IO} {
  println(readFixture("hello.txt"))
}

export func main_escape() -> () ! {FS[mode=fixture], IO} {
  println(readFixture("../outside.txt"))
}
`

func runAilangWithEnv(t *testing.T, bin string, overrides map[string]string, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := testutil.HangGuardContext(t, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = root
	env := append([]string{}, os.Environ()...)
	env = removeEnv(env, "AILANG_SEED")
	env = removeEnv(env, "AILANG_FS_SANDBOX")
	for k, v := range overrides {
		env = removeEnv(env, k)
		if v != "" {
			env = append(env, k+"="+v)
		}
	}
	cmd.Env = env
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	runErr := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case runErr == nil:
		return out.String(), errb.String(), 0
	case errors.As(runErr, &exitErr):
		return out.String(), errb.String(), exitErr.ExitCode()
	}
	t.Fatalf("run %v: %v", args, runErr)
	return "", "", -1
}

func TestModalClock_BytecodeAndEvaluatorParity(t *testing.T) {
	bin := buildAilang(t)
	example := filepath.Join("examples", "modal_clock.ail")

	for _, engine := range [][]string{{"--evaluator"}, {"--bytecode", "--strict-bytecode"}} {
		// Bare/wall mode runs cleanly without seed.
		args := append(append([]string{"run"}, engine...), "--caps", "Clock,IO", "--entry", "main", "--quiet", example)
		out, errOut, code := runAilangWithEnv(t, bin, nil, args...)
		if code != 0 || !strings.Contains(out, "wall_now >= 0: true") || !strings.Contains(out, "explicit_wall_now >= t1: true") {
			t.Errorf("%v wall main failed (exit %d)\nstdout:\n%s\nstderr:\n%s", engine, code, out, errOut)
		}

		// Pinned mode without seed fails loudly with CLOCK_PINNED_NO_SEED.
		pinnedArgs := append(append([]string{"run"}, engine...), "--caps", "Clock,IO", "--entry", "main_pinned", "--quiet", example)
		out, errOut, code = runAilangWithEnv(t, bin, nil, pinnedArgs...)
		if code == 0 || !strings.Contains(errOut, "CLOCK_PINNED_NO_SEED") {
			t.Errorf("%v pinned without seed: want CLOCK_PINNED_NO_SEED, got exit %d\nstdout:\n%s\nstderr:\n%s", engine, code, out, errOut)
		}

		// Pinned mode with AILANG_SEED returns deterministic virtual time and emits trace contract.
		traceArgs := append(append([]string{"run"}, engine...), "--caps", "Clock,IO", "--entry", "main_pinned", "--quiet", "--emit-trace", "jsonl", example)
		out, errOut, code = runAilangWithEnv(t, bin, map[string]string{"AILANG_SEED": "42"}, traceArgs...)
		if code != 0 {
			t.Errorf("%v pinned with seed failed (exit %d)\nstdout:\n%s\nstderr:\n%s", engine, code, out, errOut)
		}
		all := out + errOut
		if !strings.Contains(all, "pinned elapsed ms: 250") {
			t.Errorf("%v pinned output missing 'pinned elapsed ms: 250':\n%s", engine, all)
		}
		if !strings.Contains(all, `"mode":"pinned","contract":"deterministic"`) {
			t.Errorf("%v pinned trace missing mode=pinned/contract=deterministic:\n%s", engine, all)
		}
	}
}

func TestModalFSFixture_BytecodeAndEvaluatorParity(t *testing.T) {
	bin := buildAilang(t)
	probe := writeProbe(t, "fsfixtureprobe.ail", fsFixtureProbeSrc)

	sandbox := t.TempDir()
	if err := os.WriteFile(filepath.Join(sandbox, "hello.txt"), []byte("fixture payload"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, engine := range [][]string{{"--evaluator"}, {"--bytecode", "--strict-bytecode"}} {
		// Without sandbox: must fail loudly with FS_FIXTURE_NO_SANDBOX.
		args := append(append([]string{"run"}, engine...), "--caps", "FS,IO", "--entry", "main", "--quiet", probe)
		out, errOut, code := runAilangWithEnv(t, bin, nil, args...)
		if code == 0 || !strings.Contains(errOut, "FS_FIXTURE_NO_SANDBOX") {
			t.Errorf("%v FS[mode=fixture] without sandbox: want FS_FIXTURE_NO_SANDBOX, got exit %d\nstdout:\n%s\nstderr:\n%s", engine, code, out, errOut)
		}

		// With sandbox: reads fixture file and records mode=fixture, contract=deterministic.
		traceArgs := append(append([]string{"run"}, engine...), "--caps", "FS,IO", "--entry", "main", "--quiet", "--emit-trace", "jsonl", probe)
		out, errOut, code = runAilangWithEnv(t, bin, map[string]string{"AILANG_FS_SANDBOX": sandbox}, traceArgs...)
		if code != 0 {
			t.Errorf("%v FS[mode=fixture] with sandbox failed (exit %d)\nstdout:\n%s\nstderr:\n%s", engine, code, out, errOut)
		}
		all := out + errOut
		if !strings.Contains(all, "fixture payload") {
			t.Errorf("%v FS[mode=fixture] missing payload:\n%s", engine, all)
		}
		if !strings.Contains(all, `"mode":"fixture","contract":"deterministic"`) {
			t.Errorf("%v FS[mode=fixture] trace missing mode=fixture/contract=deterministic:\n%s", engine, all)
		}

		// Escape attempt fails loudly inside sandbox.
		escArgs := append(append([]string{"run"}, engine...), "--caps", "FS,IO", "--entry", "main_escape", "--quiet", probe)
		_, _, code = runAilangWithEnv(t, bin, map[string]string{"AILANG_FS_SANDBOX": sandbox}, escArgs...)
		if code == 0 {
			t.Errorf("%v FS[mode=fixture] escape attempt exited 0, want failure", engine)
		}
	}
}

func TestModalNetRecorded_BytecodeAndEvaluatorParity(t *testing.T) {
	bin := buildAilang(t)
	example := filepath.Join("examples", "modal_net.ail")

	for _, engine := range [][]string{{"--evaluator"}, {"--bytecode", "--strict-bytecode"}} {
		// Safe main runs cleanly.
		mainArgs := append(append([]string{"run"}, engine...), "--caps", "IO", "--entry", "main", "--quiet", example)
		out, errOut, code := runAilangWithEnv(t, bin, nil, mainArgs...)
		if code != 0 || !strings.Contains(out, "Net modes verified") {
			t.Errorf("%v modal_net main failed (exit %d)\nstdout:\n%s\nstderr:\n%s", engine, code, out, errOut)
		}

		// Net[mode=recorded] fails loudly with NET_RECORDED_UNSUPPORTED without making live HTTP calls.
		recArgs := append(append([]string{"run"}, engine...), "--caps", "Net,IO", "--entry", "main_recorded", "--quiet", example)
		out, errOut, code = runAilangWithEnv(t, bin, nil, recArgs...)
		if code == 0 || !strings.Contains(errOut, "NET_RECORDED_UNSUPPORTED") {
			t.Errorf("%v Net[mode=recorded]: want NET_RECORDED_UNSUPPORTED, got exit %d\nstdout:\n%s\nstderr:\n%s", engine, code, out, errOut)
		}
	}
}
