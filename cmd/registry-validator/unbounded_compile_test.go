package main

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestNoUnboundedExecCommandOrHTTPGetInValidator enforces that no production
// file in cmd/registry-validator spawns an unbounded subprocess with
// exec.Command or performs an unbounded http.Get with http.DefaultClient.
// Every external subprocess must go through bounded.go (exec.CommandContext
// with wall-clock and RSS caps), and HTTP calls must use a bounded client
// with request context (m-registry-validator-unbounded-compile).
func TestNoUnboundedExecCommandOrHTTPGetInValidator(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	fset := token.NewFileSet()
	var violations []string

	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(".", name), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkgIdent, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			pos := fset.Position(call.Pos())
			if pkgIdent.Name == "exec" && sel.Sel.Name == "Command" {
				violations = append(violations, pos.String()+": unbounded exec.Command (use bounded.go / exec.CommandContext)")
			}
			if pkgIdent.Name == "exec" && sel.Sel.Name == "CommandContext" && name != "bounded.go" {
				violations = append(violations, pos.String()+": direct exec.CommandContext outside bounded.go (route through runBounded*)")
			}
			if pkgIdent.Name == "http" && sel.Sel.Name == "Get" {
				violations = append(violations, pos.String()+": unbounded http.Get (use bounded http.Client with NewRequestWithContext)")
			}
			return true
		})
	}

	if len(violations) > 0 {
		t.Fatalf("unbounded external calls found in cmd/registry-validator:\n  %s", strings.Join(violations, "\n  "))
	}
}

func installHangingAilangOnPath(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell stub")
	}
	binDir := t.TempDir()
	script := filepath.Join(binDir, "ailang")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec sleep 20\n"), 0755); err != nil {
		t.Fatalf("write fake ailang: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestRunBoundedSplitCtx_SeparatesStdoutAndStderr(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX sh")
	}
	stdout, stderr, err := runBoundedSplitCtx(context.Background(), t.TempDir(), 1<<30, 5*time.Second, fixedRSS(1<<20),
		"/bin/sh", "-c", "printf '{\"ok\":true}'; printf 'warn-on-stderr' >&2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(stdout) != `{"ok":true}` {
		t.Fatalf("stdout = %q, want %q", string(stdout), `{"ok":true}`)
	}
	if string(stderr) != "warn-on-stderr" {
		t.Fatalf("stderr = %q, want %q", string(stderr), "warn-on-stderr")
	}
}

func TestRunBoundedCombinedCtx_HonorsParentCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX sleep")
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(80 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	_, err := runBoundedCombinedCtx(ctx, t.TempDir(), 1<<30, 10*time.Second, fixedRSS(1<<20), "sleep", "20")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if _, ok := asBudgetError(err); ok {
		t.Fatalf("parent cancellation misreported as budgetError: %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("child was not killed promptly on cancellation (%v)", time.Since(start))
	}
}

func TestRunAilangCheckCtx_FallbackKillsHangingChild(t *testing.T) {
	installHangingAilangOnPath(t)
	orig := checkFallbackWallCap
	checkFallbackWallCap = 200 * time.Millisecond
	t.Cleanup(func() { checkFallbackWallCap = orig })

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.ail"), []byte("module a\n"), 0644); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	ok, _, err := runAilangCheckCtx(context.Background(), dir)
	if ok {
		t.Fatal("expected ok=false when fallback check hangs")
	}
	be, isBudget := asBudgetError(err)
	if !isBudget || be.resource != "time" {
		t.Fatalf("want time budgetError, got %v", err)
	}
	if !strings.Contains(err.Error(), "`ailang check`") {
		t.Fatalf("budgetError should name `ailang check`, got: %s", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("hanging fallback check was not killed promptly (%v)", time.Since(start))
	}
}

func TestRunAilangCheckCtx_FallbackHonorsContextCancel(t *testing.T) {
	installHangingAilangOnPath(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.ail"), []byte("module a\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(80 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	ok, _, err := runAilangCheckCtx(ctx, dir)
	if ok {
		t.Fatal("expected ok=false on cancelled fallback check")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("cancelled fallback check did not exit promptly (%v)", time.Since(start))
	}
}

func TestRunAilangVerifyCtx_KillsHangingChild(t *testing.T) {
	installHangingAilangOnPath(t)
	orig := verifyProcessWallCap
	verifyProcessWallCap = 200 * time.Millisecond
	t.Cleanup(func() { verifyProcessWallCap = orig })

	start := time.Now()
	report, err := runAilangVerifyCtx(context.Background(), t.TempDir())
	if report != nil {
		t.Fatalf("expected nil report on timed-out verify, got %+v", report)
	}
	be, isBudget := asBudgetError(err)
	if !isBudget || be.resource != "time" {
		t.Fatalf("want time budgetError, got %v", err)
	}
	if !strings.Contains(err.Error(), "`ailang verify --package .`") {
		t.Fatalf("budgetError should name `ailang verify --package .`, got: %s", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("hanging verify was not killed promptly (%v)", time.Since(start))
	}
}

func TestRunAilangVerifyCtx_HonorsContextCancel(t *testing.T) {
	installHangingAilangOnPath(t)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(80 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	_, err := runAilangVerifyCtx(ctx, t.TempDir())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("cancelled verify did not exit promptly (%v)", time.Since(start))
	}
}

func TestRunAilangStrictBytecodeCtx_KillsHangingChild(t *testing.T) {
	installHangingAilangOnPath(t)
	orig := strictBytecodeWallCap
	strictBytecodeWallCap = 200 * time.Millisecond
	t.Cleanup(func() { strictBytecodeWallCap = orig })

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mod.ail"), []byte("module mod\n"), 0644); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	res := runAilangStrictBytecodeCtx(context.Background(), dir)
	if res.OK {
		t.Fatal("expected res.OK=false when strict-bytecode child hangs")
	}
	if !strings.Contains(res.Error, "time budget") {
		t.Fatalf("expected time budget in res.Error, got: %q", res.Error)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("hanging strict-bytecode child was not killed promptly (%v)", time.Since(start))
	}
}

func TestRunAilangStrictBytecodeCtx_HonorsContextCancel(t *testing.T) {
	installHangingAilangOnPath(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mod.ail"), []byte("module mod\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(80 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	res := runAilangStrictBytecodeCtx(ctx, dir)
	if res.OK {
		t.Fatal("expected res.OK=false on cancelled strict-bytecode check")
	}
	if !strings.Contains(res.Error, "context canceled") {
		t.Fatalf("expected context canceled in res.Error, got: %q", res.Error)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("cancelled strict-bytecode check did not exit promptly (%v)", time.Since(start))
	}
}

func TestGetAilangVersionCtx_BoundsHangingChild(t *testing.T) {
	installHangingAilangOnPath(t)
	orig := versionWallCap
	versionWallCap = 200 * time.Millisecond
	t.Cleanup(func() { versionWallCap = orig })

	start := time.Now()
	got := getAilangVersionCtx(context.Background())
	if got != "unknown" {
		t.Fatalf("got %q, want %q on timed-out version check", got, "unknown")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("hanging --version child was not killed promptly (%v)", time.Since(start))
	}
}

func TestLookupLatestVersion_HonorsCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	got := lookupLatestVersion(ctx, "sunholo/example")
	if got != "" {
		t.Fatalf("got %q, want empty string for cancelled context", got)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("lookupLatestVersion did not return immediately on cancelled ctx (%v)", time.Since(start))
	}
}
