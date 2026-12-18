//go:build !js

package effects

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
)

func makeExecWithOpts(cmd string, args []string, env [][2]string, clearEnv bool, cwd string, timeoutMs int) eval.Value {
	argVals := make([]eval.Value, len(args))
	for i, a := range args {
		argVals[i] = &eval.StringValue{Value: a}
	}
	envVals := make([]eval.Value, len(env))
	for i, kv := range env {
		envVals[i] = &eval.RecordValue{
			Fields: map[string]eval.Value{
				"key":   &eval.StringValue{Value: kv[0]},
				"value": &eval.StringValue{Value: kv[1]},
			},
		}
	}
	return &eval.RecordValue{
		Fields: map[string]eval.Value{
			"cmd":       &eval.StringValue{Value: cmd},
			"args":      &eval.ListValue{Elements: argVals},
			"env":       &eval.ListValue{Elements: envVals},
			"clearEnv":  &eval.BoolValue{Value: clearEnv},
			"cwd":       &eval.StringValue{Value: cwd},
			"timeoutMs": &eval.IntValue{Value: timeoutMs},
		},
	}
}

func TestProcessExecWith_ClearEnvTrue(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix env test")
	}
	t.Setenv("AILANG_EXEC_WITH_PARENT_ONLY", "should_not_leak")
	ctx := newProcessCtx()

	// Empty env with clearEnv=true yields empty child environment.
	opts := makeExecWithOpts("env", nil, nil, true, "", 0)
	result, err := Call(ctx, "Process", "execWith", []eval.Value{opts})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rec := unwrapOk(t, result)
	stdout := string(rec.Fields["stdout"].(*eval.BytesValue).Value)
	if strings.Contains(stdout, "AILANG_EXEC_WITH_PARENT_ONLY") {
		t.Fatalf("parent env leaked despite clearEnv=true: %q", stdout)
	}

	// Explicit env entries with clearEnv=true, later entry overrides earlier.
	opts2 := makeExecWithOpts("env", nil, [][2]string{
		{"FOO", "first"},
		{"BAR", "baz"},
		{"FOO", "second"},
	}, true, "", 0)
	result2, err := Call(ctx, "Process", "execWith", []eval.Value{opts2})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rec2 := unwrapOk(t, result2)
	stdout2 := string(rec2.Fields["stdout"].(*eval.BytesValue).Value)
	if strings.Contains(stdout2, "AILANG_EXEC_WITH_PARENT_ONLY") {
		t.Fatalf("parent env leaked despite clearEnv=true: %q", stdout2)
	}
	if !strings.Contains(stdout2, "FOO=second\n") || strings.Contains(stdout2, "FOO=first\n") {
		t.Fatalf("expected FOO=second override, got %q", stdout2)
	}
	if !strings.Contains(stdout2, "BAR=baz\n") {
		t.Fatalf("expected BAR=baz, got %q", stdout2)
	}
}

func TestProcessExecWith_ClearEnvFalseInheritsAndOverrides(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix env test")
	}
	t.Setenv("AILANG_EXEC_WITH_KEEP", "parent_val")
	t.Setenv("AILANG_EXEC_WITH_OVERRIDE", "old_val")
	ctx := newProcessCtx()

	opts := makeExecWithOpts("env", nil, [][2]string{
		{"AILANG_EXEC_WITH_OVERRIDE", "new_val"},
		{"AILANG_EXEC_WITH_ADDED", "added_val"},
	}, false, "", 0)
	result, err := Call(ctx, "Process", "execWith", []eval.Value{opts})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rec := unwrapOk(t, result)
	stdout := string(rec.Fields["stdout"].(*eval.BytesValue).Value)
	if !strings.Contains(stdout, "AILANG_EXEC_WITH_KEEP=parent_val\n") {
		t.Fatalf("expected inherited parent var, got %q", stdout)
	}
	if !strings.Contains(stdout, "AILANG_EXEC_WITH_OVERRIDE=new_val\n") || strings.Contains(stdout, "AILANG_EXEC_WITH_OVERRIDE=old_val\n") {
		t.Fatalf("expected overridden var, got %q", stdout)
	}
	if !strings.Contains(stdout, "AILANG_EXEC_WITH_ADDED=added_val\n") {
		t.Fatalf("expected added var, got %q", stdout)
	}
}

func TestProcessExecWith_InvalidEnvRejected(t *testing.T) {
	ctx := newProcessCtx()
	cases := []struct {
		name string
		env  [][2]string
	}{
		{"empty key", [][2]string{{"", "val"}}},
		{"equals in key", [][2]string{{"A=B", "val"}}},
		{"nul in key", [][2]string{{"A\x00B", "val"}}},
		{"nul in value", [][2]string{{"A", "val\x00ue"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := makeExecWithOpts("echo", []string{"hi"}, tc.env, false, "", 0)
			result, err := Call(ctx, "Process", "execWith", []eval.Value{opts})
			if err != nil {
				t.Fatalf("unexpected go error: %v", err)
			}
			ctor, _ := unwrapErr(t, result)
			if ctor != "SpawnFailed" {
				t.Fatalf("expected SpawnFailed, got %s", ctor)
			}
		})
	}
}

func TestProcessExecWith_CwdAndSandbox(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix pwd test")
	}
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	subReal, err := filepath.EvalSymlinks(sub)
	if err != nil {
		t.Fatal(err)
	}

	// Unsandboxed cwd
	ctx := newProcessCtx()
	opts := makeExecWithOpts("pwd", nil, nil, false, sub, 0)
	result, err := Call(ctx, "Process", "execWith", []eval.Value{opts})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rec := unwrapOk(t, result)
	gotPwd := strings.TrimSpace(string(rec.Fields["stdout"].(*eval.BytesValue).Value))
	gotPwdReal, err := filepath.EvalSymlinks(gotPwd)
	if err != nil {
		t.Fatal(err)
	}
	if gotPwdReal != subReal {
		t.Fatalf("pwd = %q (real %q), want %q", gotPwd, gotPwdReal, subReal)
	}

	// Sandboxed relative subdir allowed
	ctx.Env.Sandbox = root
	optsRel := makeExecWithOpts("pwd", nil, nil, false, "sub", 0)
	resultRel, err := Call(ctx, "Process", "execWith", []eval.Value{optsRel})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	recRel := unwrapOk(t, resultRel)
	gotRelPwd := strings.TrimSpace(string(recRel.Fields["stdout"].(*eval.BytesValue).Value))
	gotRelPwdReal, err := filepath.EvalSymlinks(gotRelPwd)
	if err != nil {
		t.Fatal(err)
	}
	if gotRelPwdReal != subReal {
		t.Fatalf("sandbox relative pwd = %q (real %q), want %q", gotRelPwd, gotRelPwdReal, subReal)
	}

	// Sandboxed relative escape rejected
	optsEsc := makeExecWithOpts("pwd", nil, nil, false, "..", 0)
	resultEsc, err := Call(ctx, "Process", "execWith", []eval.Value{optsEsc})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ctor, fields := unwrapErr(t, resultEsc)
	if ctor != "NotAllowed" {
		t.Fatalf("expected NotAllowed for ../ escape, got %s", ctor)
	}
	if !strings.Contains(fields[0].(*eval.StringValue).Value, "escapes sandbox") {
		t.Fatalf("unexpected detail: %v", fields[0])
	}

	// Sandboxed absolute escape rejected
	outside := t.TempDir()
	optsAbsEsc := makeExecWithOpts("pwd", nil, nil, false, outside, 0)
	resultAbsEsc, err := Call(ctx, "Process", "execWith", []eval.Value{optsAbsEsc})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ctor, _ = unwrapErr(t, resultAbsEsc)
	if ctor != "NotAllowed" {
		t.Fatalf("expected NotAllowed for absolute escape, got %s", ctor)
	}

	// Sandboxed symlink escape rejected
	link := filepath.Join(root, "escape_link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	optsSymEsc := makeExecWithOpts("pwd", nil, nil, false, "escape_link", 0)
	resultSymEsc, err := Call(ctx, "Process", "execWith", []eval.Value{optsSymEsc})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ctor, _ = unwrapErr(t, resultSymEsc)
	if ctor != "NotAllowed" {
		t.Fatalf("expected NotAllowed for symlink escape, got %s", ctor)
	}
}

func TestProcessExecWith_TimeoutMs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix sleep test")
	}
	ctx := newProcessCtx()
	ctx.Process.Timeout = 5 * time.Second

	// Negative timeout rejected
	optsNeg := makeExecWithOpts("echo", []string{"hi"}, nil, false, "", -1)
	resNeg, err := Call(ctx, "Process", "execWith", []eval.Value{optsNeg})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ctor, _ := unwrapErr(t, resNeg)
	if ctor != "SpawnFailed" {
		t.Fatalf("expected SpawnFailed for negative timeoutMs, got %s", ctor)
	}

	// Shorter per-call timeout overrides pc.Timeout (5s -> 150ms)
	optsShort := makeExecWithOpts("sleep", []string{"2"}, nil, false, "", 150)
	start := time.Now()
	resShort, err := Call(ctx, "Process", "execWith", []eval.Value{optsShort})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ctor, _ = unwrapErr(t, resShort)
	if ctor != "Timeout" {
		t.Fatalf("expected Timeout, got %s", ctor)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("per-call timeout took too long: %v", elapsed)
	}

	// Longer per-call timeout overrides short pc.Timeout (50ms -> 2000ms)
	ctx.Process.Timeout = 50 * time.Millisecond
	optsLong := makeExecWithOpts("sleep", []string{"0.15"}, nil, false, "", 2000)
	resLong, err := Call(ctx, "Process", "execWith", []eval.Value{optsLong})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rec := unwrapOk(t, resLong)
	if rec.Fields["exitCode"].(*eval.IntValue).Value != 0 {
		t.Fatalf("expected exit 0, got %v", rec.Fields["exitCode"])
	}

	// timeoutMs == 0 inherits pc.Timeout (50ms)
	optsInherit := makeExecWithOpts("sleep", []string{"2"}, nil, false, "", 0)
	resInherit, err := Call(ctx, "Process", "execWith", []eval.Value{optsInherit})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ctor, _ = unwrapErr(t, resInherit)
	if ctor != "Timeout" {
		t.Fatalf("expected Timeout when inheriting pc.Timeout, got %s", ctor)
	}
}

func TestProcessExecWith_ConfinedRefusal(t *testing.T) {
	ctx := newProcessCtx()
	ctx.Process.Confined = true

	opts := makeExecWithOpts("echo", []string{"hello"}, nil, false, "", 0)
	result, err := Call(ctx, "Process", "execWith", []eval.Value{opts})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ctor, fields := unwrapErr(t, result)
	if ctor != "NotAllowed" {
		t.Fatalf("expected NotAllowed under confined mode, got %s", ctor)
	}
	if !strings.Contains(fields[0].(*eval.StringValue).Value, "confined Process") {
		t.Fatalf("unexpected detail: %v", fields[0])
	}
}

func TestProcessExecWith_AllowlistAndSubcommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix echo test")
	}
	ctx := newProcessCtx()
	if err := ctx.Process.ResolveAllowlist("echo:allowed"); err != nil {
		t.Fatal(err)
	}

	// Disallowed command
	resDisallowed, err := Call(ctx, "Process", "execWith", []eval.Value{
		makeExecWithOpts("pwd", nil, nil, false, "", 0),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ctor, _ := unwrapErr(t, resDisallowed)
	if ctor != "NotAllowed" {
		t.Fatalf("expected NotAllowed for unlisted command, got %s", ctor)
	}

	// Disallowed subcommand
	resBadSub, err := Call(ctx, "Process", "execWith", []eval.Value{
		makeExecWithOpts("echo", []string{"denied"}, nil, false, "", 0),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	ctor, _ = unwrapErr(t, resBadSub)
	if ctor != "NotAllowed" {
		t.Fatalf("expected NotAllowed for wrong subcommand, got %s", ctor)
	}

	// Allowed subcommand
	resOk, err := Call(ctx, "Process", "execWith", []eval.Value{
		makeExecWithOpts("echo", []string{"allowed", "world"}, nil, false, "", 0),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rec := unwrapOk(t, resOk)
	if got := string(rec.Fields["stdout"].(*eval.BytesValue).Value); got != "allowed world\n" {
		t.Fatalf("stdout = %q, want %q", got, "allowed world\n")
	}
}
