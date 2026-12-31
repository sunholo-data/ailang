//go:build !js

package effects

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/proctree"
	"github.com/sunholo-data/ailang/internal/runlife"
)

// ResolveAllowlist resolves command names to absolute paths via exec.LookPath.
// This pins paths at startup to prevent TOCTOU attacks.
func (pc *ProcessContext) ResolveAllowlist(allowlistStr string) error {
	if allowlistStr == "" {
		return nil
	}

	pc.HasAllowlist = true
	pc.Allowlist = make(map[string]string)
	pc.Subcommands = make(map[string][][]string)
	bare := make(map[string]bool) // commands granted without a subcommand chain

	for _, entry := range strings.Split(allowlistStr, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		cmd, chain, err := splitSubcommandEntry(entry)
		if err != nil {
			return err
		}
		if chain == nil {
			bare[cmd] = true
			delete(pc.Subcommands, cmd) // bare grant is the broadest; it wins
		} else if !bare[cmd] {
			pc.Subcommands[cmd] = append(pc.Subcommands[cmd], chain)
		}
		if _, seen := pc.Allowlist[cmd]; seen {
			continue
		}

		if strings.HasPrefix(cmd, "/") {
			// Absolute path — use directly
			pc.Allowlist[cmd] = cmd
		} else {
			// Name — resolve via LookPath
			resolved, err := exec.LookPath(cmd)
			if err != nil {
				// Command not found at startup — still add to allowlist
				// but with empty resolved path (will fail at exec time with NotFound)
				pc.Allowlist[cmd] = ""
			} else {
				pc.Allowlist[cmd] = resolved
			}
		}
	}
	return nil
}

// splitSubcommandEntry parses one --process-allowlist entry. `git` → ("git", nil);
// `git:status` → ("git", ["status"]); `gh:pr:list` → ("gh", ["pr","list"]);
// `git:*` → ("git", nil). An empty segment anywhere is an error: a typo must
// not widen the grant.
func splitSubcommandEntry(entry string) (cmd string, chain []string, err error) {
	parts := strings.Split(entry, ":")
	cmd = parts[0]
	if cmd == "" {
		return "", nil, fmt.Errorf("--process-allowlist entry %q has no command before ':'", entry)
	}
	if len(parts) == 1 {
		return cmd, nil, nil
	}
	if len(parts) == 2 && parts[1] == "*" {
		return cmd, nil, nil
	}
	for _, seg := range parts[1:] {
		if seg == "" {
			return "", nil, fmt.Errorf("--process-allowlist entry %q has an empty subcommand segment", entry)
		}
	}
	return cmd, parts[1:], nil
}

func init() {
	RegisterOp("Process", "exec", processExec)
	RegisterOp("Process", "execWith", processExecWith)
}

// processExec implements Process.exec(cmd: String, args: List[String])
//
//	-> Result[ProcessOutput, ProcessError] ! {Process}
//
// Executes an external command synchronously with timeout and output limits.
// No shell expansion — uses os/exec.Command directly.
//
// Completion semantics:
//   - Ok for all completed processes (even non-zero exit)
//   - Err only for infra/spawn failures
func processExec(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("exec: expected 2 arguments (cmd, args), got %d", len(args))
	}

	cmdVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("exec: expected String for cmd, got %T", args[0])
	}
	cmdName := cmdVal.Value

	argsVal, ok := args[1].(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("exec: expected List for args, got %T", args[1])
	}

	cmdArgs := make([]string, len(argsVal.Elements))
	for i, elem := range argsVal.Elements {
		strVal, ok := elem.(*eval.StringValue)
		if !ok {
			return nil, fmt.Errorf("exec: args[%d] expected String, got %T", i, elem)
		}
		cmdArgs[i] = strVal.Value
	}

	// Get process context (may be nil if not configured)
	pc := ctx.Process
	if pc == nil {
		pc = NewProcessContext()
	}

	// Step 1: Allowlist check — the one authorizer shared with spawnProcess and asyncExecProcess
	resolvedPath, denial := pc.Authorize(cmdName, cmdArgs)
	if denial != nil {
		return makeProcessResultErr(denial.Ctor, denial.Detail), nil
	}

	// Step 1b: confinement (restricted mode) — the argv is rebuilt from the
	// subcommand's schema and the environment hardened; a token the schema
	// does not admit is a denial before any process exists.
	childEnv := pc.inheritedEnv()
	if pc.Confined {
		var cdenial *ProcessDenial
		resolvedPath, cmdArgs, childEnv, cdenial = pc.confine(cmdName, cmdArgs, ctx.Env.Sandbox)
		if cdenial != nil {
			return makeProcessResultErr(cdenial.Ctor, cdenial.Detail), nil
		}
	}

	return runExecCommand(ctx, pc, cmdName, resolvedPath, cmdArgs, childEnv, ctx.Env.Sandbox, pc.Timeout)
}

type execEnvEntry struct {
	key   string
	value string
}

// processExecWith implements Process.execWith(opts: ExecOptions)
//
//	-> Result[ProcessOutput, ProcessError] ! {Process}
//
// Executes an external command with per-call environment, working directory,
// and timeout overrides. Fail-closed under confined Process mode.
func processExecWith(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("execWith: expected 1 argument (opts), got %d", len(args))
	}

	optsRec, ok := args[0].(*eval.RecordValue)
	if !ok {
		return nil, fmt.Errorf("execWith: expected Record for opts, got %T", args[0])
	}

	cmdVal, ok := optsRec.Fields["cmd"].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("execWith: expected String for opts.cmd, got %T", optsRec.Fields["cmd"])
	}
	cmdName := cmdVal.Value

	argsVal, ok := optsRec.Fields["args"].(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("execWith: expected List for opts.args, got %T", optsRec.Fields["args"])
	}
	cmdArgs := make([]string, len(argsVal.Elements))
	for i, elem := range argsVal.Elements {
		strVal, ok := elem.(*eval.StringValue)
		if !ok {
			return nil, fmt.Errorf("execWith: opts.args[%d] expected String, got %T", i, elem)
		}
		cmdArgs[i] = strVal.Value
	}

	envVal, ok := optsRec.Fields["env"].(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("execWith: expected List for opts.env, got %T", optsRec.Fields["env"])
	}
	envEntries := make([]execEnvEntry, len(envVal.Elements))
	for i, elem := range envVal.Elements {
		entryRec, ok := elem.(*eval.RecordValue)
		if !ok {
			return nil, fmt.Errorf("execWith: opts.env[%d] expected Record, got %T", i, elem)
		}
		kVal, ok := entryRec.Fields["key"].(*eval.StringValue)
		if !ok {
			return nil, fmt.Errorf("execWith: opts.env[%d].key expected String, got %T", i, entryRec.Fields["key"])
		}
		vVal, ok := entryRec.Fields["value"].(*eval.StringValue)
		if !ok {
			return nil, fmt.Errorf("execWith: opts.env[%d].value expected String, got %T", i, entryRec.Fields["value"])
		}
		envEntries[i] = execEnvEntry{key: kVal.Value, value: vVal.Value}
	}

	clearEnvVal, ok := optsRec.Fields["clearEnv"].(*eval.BoolValue)
	if !ok {
		return nil, fmt.Errorf("execWith: expected Bool for opts.clearEnv, got %T", optsRec.Fields["clearEnv"])
	}

	cwdVal, ok := optsRec.Fields["cwd"].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("execWith: expected String for opts.cwd, got %T", optsRec.Fields["cwd"])
	}

	timeoutMsVal, ok := optsRec.Fields["timeoutMs"].(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("execWith: expected Int for opts.timeoutMs, got %T", optsRec.Fields["timeoutMs"])
	}

	pc := ctx.Process
	if pc == nil {
		pc = NewProcessContext()
	}

	// Fail-closed under confined Process mode (--policy restricted mode)
	if pc.Confined {
		return makeProcessResultErr("NotAllowed", "execWith is not available under confined Process"), nil
	}

	// Validate timeoutMs
	if timeoutMsVal.Value < 0 {
		return makeProcessResultErr("SpawnFailed", "timeoutMs must be >= 0"), nil
	}
	timeout := pc.Timeout
	if timeoutMsVal.Value > 0 {
		timeout = time.Duration(timeoutMsVal.Value) * time.Millisecond
	}

	// Validate and build environment
	cmdEnv, errMsg := pc.buildExecEnv(envEntries, clearEnvVal.Value)
	if errMsg != "" {
		return makeProcessResultErr("SpawnFailed", errMsg), nil
	}

	// Validate and resolve cwd (constrained under AILANG_FS_SANDBOX if set)
	cmdDir, cwdDenial := resolveExecCwd(ctx.Env.Sandbox, cwdVal.Value)
	if cwdDenial != nil {
		return makeProcessResultErr(cwdDenial.Ctor, cwdDenial.Detail), nil
	}

	// Allowlist and subcommand check
	resolvedPath, denial := pc.Authorize(cmdName, cmdArgs)
	if denial != nil {
		return makeProcessResultErr(denial.Ctor, denial.Detail), nil
	}

	return runExecCommand(ctx, pc, cmdName, resolvedPath, cmdArgs, cmdEnv, cmdDir, timeout)
}

// inheritedEnv preserves os/exec's distinction between nil (inherit the
// host environment) and a non-nil empty slice (inherit nothing).
func (pc *ProcessContext) inheritedEnv() []string {
	if pc.AllowEnv == nil {
		return nil
	}
	env := make([]string, 0, len(pc.AllowEnv))
	for _, name := range pc.AllowEnv {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}

// buildExecEnv validates env entries and constructs the child environment slice.
// With no overrides, inherit only the variables allowed by the caller.
// Returns (non-nil empty slice, "") when clearEnv is true and entries are empty.
func (pc *ProcessContext) buildExecEnv(entries []execEnvEntry, clearEnv bool) ([]string, string) {
	for _, e := range entries {
		if e.key == "" || strings.ContainsAny(e.key, "=\x00") {
			return nil, fmt.Sprintf("invalid env var key %q", e.key)
		}
		if strings.ContainsRune(e.value, '\x00') {
			return nil, fmt.Sprintf("invalid env var value for key %q: contains NUL byte", e.key)
		}
	}

	var result []string
	indexByKey := make(map[string]int, len(entries))
	if clearEnv {
		// Non-nil empty slice so os/exec does not fall back to os.Environ().
		result = make([]string, 0, len(entries))
	} else {
		parent := pc.inheritedEnv()
		if len(entries) == 0 {
			return parent, ""
		}
		if parent == nil {
			parent = os.Environ()
		}
		result = make([]string, 0, len(parent)+len(entries))
		for _, kv := range parent {
			if eq := strings.IndexByte(kv, '='); eq > 0 {
				k := kv[:eq]
				if idx, exists := indexByKey[k]; exists {
					result[idx] = kv
				} else {
					indexByKey[k] = len(result)
					result = append(result, kv)
				}
			} else {
				result = append(result, kv)
			}
		}
	}

	for _, e := range entries {
		kv := e.key + "=" + e.value
		if idx, exists := indexByKey[e.key]; exists {
			result[idx] = kv
		} else {
			indexByKey[e.key] = len(result)
			result = append(result, kv)
		}
	}

	return result, ""
}

// resolveExecCwd resolves the working directory for execWith, enforcing
// containment within sandbox when sandbox is non-empty.
func resolveExecCwd(sandbox, cwd string) (string, *ProcessDenial) {
	if cwd == "" {
		return sandbox, nil
	}
	if sandbox == "" {
		return cwd, nil
	}

	sandboxAbs, err := filepath.Abs(sandbox)
	if err != nil {
		return "", &ProcessDenial{Ctor: "NotAllowed", Detail: "cwd escapes sandbox"}
	}
	sandboxReal := evalPathWithExistingAncestor(sandboxAbs)

	var candidate string
	if filepath.IsAbs(cwd) {
		candidate = filepath.Clean(cwd)
	} else {
		candidate = filepath.Join(sandboxAbs, cwd)
	}
	candidateReal := evalPathWithExistingAncestor(candidate)

	rel, err := filepath.Rel(sandboxReal, candidateReal)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", &ProcessDenial{Ctor: "NotAllowed", Detail: "cwd escapes sandbox"}
	}
	return candidateReal, nil
}

// evalPathWithExistingAncestor resolves symlinks on p, or on the deepest
// existing ancestor of p if p itself does not yet exist.
func evalPathWithExistingAncestor(p string) string {
	clean := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return resolved
	}
	var tail []string
	cur := clean
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return clean
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := append([]string{resolved}, tail...)
			return filepath.Join(parts...)
		}
	}
}

// runExecCommand executes an already-authorized command with the given env, dir, and timeout.
func runExecCommand(
	ctx *EffContext,
	pc *ProcessContext,
	cmdName string,
	resolvedPath string,
	cmdArgs []string,
	cmdEnv []string,
	cmdDir string,
	timeout time.Duration,
) (eval.Value, error) {
	// Step 2: Admit the synchronous exec into the execution WorkerOwner so host
	// shutdown (SIGTERM/SIGINT or inherited owner stop) terminates and joins the
	// child instead of orphaning it (#2034).
	admission, err := ctx.BeginWorker()
	if err != nil {
		return makeProcessResultErr("SpawnFailed", err.Error()), nil
	}

	execCtx, cancel := context.WithTimeout(admission.Context(), timeout)
	defer cancel()

	cmd := exec.CommandContext(execCtx, resolvedPath, cmdArgs...)
	if cmdEnv != nil {
		cmd.Env = cmdEnv
	}

	// The command leads its own process group and a timeout kills the whole
	// group, as the streaming and managed process paths already did. Killing
	// only the direct child left its descendants running: on 2026-10-16 a
	// motoko BashExec `cd /tmp/qtest && python3 gen.py && …` timed out, bash
	// died, and python3 — which never wrote, so never got SIGPIPE — was
	// reparented to launchd and grew until three of them held ~18 GB.
	// Under a --policy owner it stays in the owner's group (ConfigureContained).
	proctree.ConfigureContained(cmd)

	// WaitDelay bounds how long cmd.Wait() blocks on the I/O pipes after the process exits or the
	// context fires. Without it, a descendant that escaped the group (setsid, a daemon) keeps the
	// stdout pipe open and cmd.Wait() hangs FOREVER despite the timeout — the 2026-06-22 motoko
	// BashExec 7h hang. After WaitDelay, Go force-closes the pipes.
	// Kept at 5 s rather than proctree's default: motoko reports the bound to the model as
	// "timeout after 35005ms" (30 s process timeout + this).
	cmd.WaitDelay = 5 * time.Second

	// Set working directory if configured
	if cmdDir != "" {
		cmd.Dir = cmdDir
	}

	// Attach inherited runtime lifetime transport for same-binary `ailang run`
	// children (no-op for arbitrary commands). Propagate group containment only
	// when this process itself is inside a supervisor-owned process group.
	lifetime, err := runlife.PrepareContained(cmd, proctree.InOwnerGroup())
	if err != nil {
		admission.Abort()
		return makeProcessResultErr("SpawnFailed", fmt.Sprintf("prepare runtime lifetime: %v", err)), nil
	}

	// Step 3: Capture stdout/stderr with a shared total output budget.
	var stdoutBuf, stderrBuf bytes.Buffer
	budget := &limitedBudget{remaining: pc.MaxOutput}
	stdoutLimited := &limitedWriter{w: &stdoutBuf, max: pc.MaxOutput, budget: budget}
	stderrLimited := &limitedWriter{w: &stderrBuf, max: pc.MaxOutput, budget: budget}

	cmd.Stdout = stdoutLimited
	cmd.Stderr = stderrLimited

	worker := newSyncExecWorker(cmd, cancel, lifetime)
	if lifetime != nil {
		// Same-runtime children stop cooperatively over runlife so they can
		// tear down their own process-group workers and emit a clean receipt
		// before exiting (falling back to forceKill if they stall).
		cmd.Cancel = func() error {
			if execCtx.Err() == context.DeadlineExceeded {
				worker.MarkTimedOut()
			}
			return worker.RequestStop()
		}
	}

	// Step 4: Execute using explicit Start + Wait split so pre-start arms
	// (NotFound, PermissionDenied, SpawnFailed) are classified strictly from
	// Start errors and can never be produced after the target program started.
	//
	// DEBUG_PROCESS=1 emits stderr trace lines so hangs / timeouts in
	// child processes are attributable to the exact (cmd, args) tuple.
	debugProcess := os.Getenv("DEBUG_PROCESS") == "1"
	if debugProcess {
		fmt.Fprintf(os.Stderr, "[process] start cmd=%s args=%v timeout=%s\n",
			resolvedPath, cmdArgs, timeout)
	}
	startTime := time.Now()
	if err := cmd.Start(); err != nil {
		if lifetime != nil {
			lifetime.Abort()
		}
		admission.Abort()
		if debugProcess {
			fmt.Fprintf(os.Stderr, "[process] start-failed cmd=%s err=%v\n", resolvedPath, err)
		}
		if errors.Is(err, exec.ErrNotFound) {
			return makeProcessResultErr("NotFound", cmdName), nil
		}
		if errors.Is(err, fs.ErrPermission) {
			return makeProcessResultErr("PermissionDenied", cmdName), nil
		}
		return makeProcessResultErr("SpawnFailed", err.Error()), nil
	}
	if lifetime != nil {
		lifetime.AfterStart()
	}

	go worker.waitLoop()
	if err := admission.Complete(worker); err != nil {
		if debugProcess {
			fmt.Fprintf(os.Stderr, "[process] admission-failed cmd=%s err=%v\n", resolvedPath, err)
		}
		return makeProcessResultErr("SpawnFailed", err.Error()), nil
	}

	<-worker.Done()
	admission.ReleaseWorker(worker)

	err = worker.WaitErr()
	durationMs := time.Since(startTime).Milliseconds()
	if debugProcess {
		fmt.Fprintf(os.Stderr, "[process] done cmd=%s duration=%dms err=%v stdout=%dB stderr=%dB\n",
			resolvedPath, durationMs, err, stdoutBuf.Len(), stderrBuf.Len())
	}

	stdoutBytes := stdoutBuf.Bytes()
	stderrBytes := stderrBuf.Bytes()
	truncated := budget.isExceeded() || stdoutLimited.exceeded || stderrLimited.exceeded

	// Step 5 & 6: Classify post-start outcomes.
	// Once cmd.Start() succeeded, no path here may return NotFound,
	// PermissionDenied, or SpawnFailed (#1878, #1879, #1880).
	// Check cooperative timeout before err != nil: a same-runtime child stopped
	// via runlife exits 0 after cleaning up its own workers, so cmd.Wait() can
	// return nil even though execCtx's deadline cancelled it (#3094, #3008).
	if worker.TimedOut() {
		return makeProcessResultErrTimeout(durationMs, stdoutBytes, stderrBytes), nil
	}
	if err != nil {
		// Timeout? Preserve captured partial stdout/stderr (#1878).
		if execCtx.Err() == context.DeadlineExceeded {
			return makeProcessResultErrTimeout(durationMs, stdoutBytes, stderrBytes), nil
		}

		// Clean exit whose background descendant held an I/O pipe open past
		// WaitDelay (#1879): Go only returns exec.ErrWaitDelay when the process
		// itself exited cleanly, so report Ok with truncated=true.
		if errors.Is(err, exec.ErrWaitDelay) {
			exitCode := 0
			if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() >= 0 {
				exitCode = cmd.ProcessState.ExitCode()
			}
			return makeProcessResultOk(
				stdoutBytes,
				stderrBytes,
				exitCode,
				true,
				resolvedPath,
			), nil
		}

		// Exit error: signal kill (AbnormalExit with partial output) or
		// non-zero exit code (Ok with honest truncated flag).
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				sig := status.Signal()
				return makeProcessResultErrSignal(int(sig), sig.String(), stdoutBytes, stderrBytes), nil
			}
			return makeProcessResultOk(
				stdoutBytes,
				stderrBytes,
				exitErr.ExitCode(),
				truncated,
				resolvedPath,
			), nil
		}

		// Any other post-start wait failure (e.g. host shutdown cancellation)
		// must stay a post-start arm and preserve partial output.
		return makeProcessResultErrSignal(-1, err.Error(), stdoutBytes, stderrBytes), nil
	}

	// Step 7: Process completed with exit code 0 (truncated=true if output cap hit, #1878).
	return makeProcessResultOk(
		stdoutBytes,
		stderrBytes,
		0,
		truncated,
		resolvedPath,
	), nil
}

// limitedBudget coordinates a shared byte cap across concurrent stdout and
// stderr writers so stdout+stderr never exceeds ProcessContext.MaxOutput.
type limitedBudget struct {
	mu        sync.Mutex
	remaining int64
	exceeded  bool
}

func (b *limitedBudget) isExceeded() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.exceeded
}

// limitedWriter wraps a writer with a byte limit.
// When exceeded, further writes are silently discarded and exceeded is set.
type limitedWriter struct {
	w        io.Writer
	max      int64
	written  int64
	exceeded bool
	budget   *limitedBudget
}

func (lw *limitedWriter) Write(p []byte) (int, error) {
	if lw.budget != nil {
		lw.budget.mu.Lock()
		defer lw.budget.mu.Unlock()
		if lw.budget.exceeded {
			lw.exceeded = true
			return len(p), nil
		}
		if int64(len(p)) > lw.budget.remaining {
			lw.budget.exceeded = true
			lw.exceeded = true
			if lw.budget.remaining > 0 {
				if _, err := lw.w.Write(p[:lw.budget.remaining]); err != nil {
					return 0, err
				}
				lw.written += lw.budget.remaining
				lw.budget.remaining = 0
			}
			return len(p), nil
		}
		n, err := lw.w.Write(p)
		lw.written += int64(n)
		lw.budget.remaining -= int64(n)
		return n, err
	}
	if lw.exceeded {
		return len(p), nil // Discard but don't error
	}
	remaining := lw.max - lw.written
	if int64(len(p)) > remaining {
		lw.exceeded = true
		// Write what we can, then discard the rest
		if remaining > 0 {
			_, err := lw.w.Write(p[:remaining])
			if err != nil {
				return 0, err
			}
			lw.written += remaining
		}
		return len(p), nil
	}
	n, err := lw.w.Write(p)
	lw.written += int64(n)
	return n, err
}

// makeProcessResultOk wraps ProcessOutput in Result's Ok constructor
func makeProcessResultOk(stdout, stderr []byte, exitCode int, truncated bool, resolvedPath string) eval.Value {
	output := &eval.RecordValue{
		Fields: map[string]eval.Value{
			"stdout":       &eval.BytesValue{Value: stdout},
			"stderr":       &eval.BytesValue{Value: stderr},
			"exitCode":     &eval.IntValue{Value: exitCode},
			"truncated":    &eval.BoolValue{Value: truncated},
			"resolvedPath": &eval.StringValue{Value: resolvedPath},
		},
	}
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{output},
	}
}

// makeProcessError constructs a ProcessError ADT value
func makeProcessError(ctorName string, fields []eval.Value) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/process",
		TypeName:   "ProcessError",
		CtorName:   ctorName,
		Fields:     fields,
	}
}

// makeProcessResultErr wraps a ProcessError(string) in Result's Err constructor
func makeProcessResultErr(ctorName, message string) eval.Value {
	procErr := makeProcessError(ctorName, []eval.Value{&eval.StringValue{Value: message}})
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Err",
		Fields:     []eval.Value{procErr},
	}
}

// makeProcessResultErrTimeout wraps Timeout(durationMs, stdout, stderr) in Result's Err constructor
func makeProcessResultErrTimeout(durationMs int64, stdout, stderr []byte) eval.Value {
	procErr := makeProcessError("Timeout", []eval.Value{
		&eval.IntValue{Value: int(durationMs)},
		&eval.BytesValue{Value: stdout},
		&eval.BytesValue{Value: stderr},
	})
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Err",
		Fields:     []eval.Value{procErr},
	}
}

// makeProcessResultErrSignal wraps AbnormalExit(sigNum, sigName, stdout, stderr) in Result's Err constructor
func makeProcessResultErrSignal(sigNum int, sigName string, stdout, stderr []byte) eval.Value {
	procErr := makeProcessError("AbnormalExit", []eval.Value{
		&eval.IntValue{Value: sigNum},
		&eval.StringValue{Value: sigName},
		&eval.BytesValue{Value: stdout},
		&eval.BytesValue{Value: stderr},
	})
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Err",
		Fields:     []eval.Value{procErr},
	}
}
