//go:build !js

package effects

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/proctree"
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
	var confinedEnvironment []string
	if pc.Confined {
		var cdenial *ProcessDenial
		resolvedPath, cmdArgs, confinedEnvironment, cdenial = pc.confine(cmdName, cmdArgs, ctx.Env.Sandbox)
		if cdenial != nil {
			return makeProcessResultErr(cdenial.Ctor, cdenial.Detail), nil
		}
	}

	return runExecCommand(pc, cmdName, resolvedPath, cmdArgs, confinedEnvironment, ctx.Env.Sandbox, pc.Timeout)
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
	cmdEnv, errMsg := buildExecEnv(envEntries, clearEnvVal.Value)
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

	return runExecCommand(pc, cmdName, resolvedPath, cmdArgs, cmdEnv, cmdDir, timeout)
}

// buildExecEnv validates env entries and constructs the child environment slice.
// Returns (nil, "") when clearEnv is false and no overrides are given (inherit parent).
// Returns (non-nil empty slice, "") when clearEnv is true and entries are empty.
func buildExecEnv(entries []execEnvEntry, clearEnv bool) ([]string, string) {
	for _, e := range entries {
		if e.key == "" || strings.ContainsAny(e.key, "=\x00") {
			return nil, fmt.Sprintf("invalid env var key %q", e.key)
		}
		if strings.ContainsRune(e.value, '\x00') {
			return nil, fmt.Sprintf("invalid env var value for key %q: contains NUL byte", e.key)
		}
	}

	if !clearEnv && len(entries) == 0 {
		return nil, ""
	}

	var result []string
	indexByKey := make(map[string]int, len(entries))
	if clearEnv {
		// Non-nil empty slice so os/exec does not fall back to os.Environ().
		result = make([]string, 0, len(entries))
	} else {
		parent := os.Environ()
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
	pc *ProcessContext,
	cmdName string,
	resolvedPath string,
	cmdArgs []string,
	cmdEnv []string,
	cmdDir string,
	timeout time.Duration,
) (eval.Value, error) {
	// Step 2: Set up command with timeout
	execCtx, cancel := context.WithTimeout(context.Background(), timeout)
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

	// WaitDelay bounds how long cmd.Run() blocks on the I/O pipes after the process exits or the
	// context fires. Without it, a descendant that escaped the group (setsid, a daemon) keeps the
	// stdout pipe open and cmd.Run() hangs FOREVER despite the timeout — the 2026-06-22 motoko
	// BashExec 7h hang. After WaitDelay, Go force-closes the pipes (cmd.Run returns Timeout).
	// Kept at 5 s rather than proctree's default: motoko reports the bound to the model as
	// "timeout after 35005ms" (30 s process timeout + this).
	cmd.WaitDelay = 5 * time.Second

	// Set working directory if configured
	if cmdDir != "" {
		cmd.Dir = cmdDir
	}

	// Step 3: Capture stdout/stderr with output limits
	var stdoutBuf, stderrBuf bytes.Buffer
	stdoutLimited := &limitedWriter{w: &stdoutBuf, max: pc.MaxOutput}
	stderrLimited := &limitedWriter{w: &stderrBuf, max: pc.MaxOutput - int64(stdoutBuf.Len())}

	cmd.Stdout = stdoutLimited
	cmd.Stderr = stderrLimited

	// Step 4: Execute.
	//
	// DEBUG_PROCESS=1 emits stderr trace lines so hangs / timeouts in
	// child processes are attributable to the exact (cmd, args) tuple.
	// The motoko BashExec hang on 2026-05-09 (find . | head -20 in a
	// directory with deep node_modules) cost ~30 min to triage because
	// exec was a black hole — no telemetry until cmd.Run() returned.
	debugProcess := os.Getenv("DEBUG_PROCESS") == "1"
	if debugProcess {
		fmt.Fprintf(os.Stderr, "[process] start cmd=%s args=%v timeout=%s\n",
			resolvedPath, cmdArgs, timeout)
	}
	startTime := time.Now()
	err := cmd.Run()
	durationMs := time.Since(startTime).Milliseconds()
	if debugProcess {
		fmt.Fprintf(os.Stderr, "[process] done cmd=%s duration=%dms err=%v stdout=%dB stderr=%dB\n",
			resolvedPath, durationMs, err, stdoutBuf.Len(), stderrBuf.Len())
	}

	// Step 5: Check for output limit exceeded
	if stdoutLimited.exceeded || stderrLimited.exceeded {
		totalBytes := stdoutBuf.Len() + stderrBuf.Len()
		return makeProcessResultErrInt("OutputLimitExceeded", int64(totalBytes)), nil
	}

	// Step 6: Handle errors
	if err != nil {
		// Timeout?
		if execCtx.Err() == context.DeadlineExceeded {
			return makeProcessResultErrInt("Timeout", durationMs), nil
		}

		// Exit error with signal (abnormal termination)?
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			// Check for signal kill
			if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				sig := status.Signal()
				return makeProcessResultErrSignal(int(sig), sig.String()), nil
			}
			// Non-zero exit — this is Ok (completion semantics)
			return makeProcessResultOk(
				stdoutBuf.Bytes(),
				stderrBuf.Bytes(),
				exitErr.ExitCode(),
				false,
				resolvedPath,
			), nil
		}

		// Permission denied?
		if errors.Is(err, exec.ErrNotFound) {
			return makeProcessResultErr("NotFound", cmdName), nil
		}
		if strings.Contains(err.Error(), "permission denied") {
			return makeProcessResultErr("PermissionDenied", cmdName), nil
		}

		// Other spawn failure
		return makeProcessResultErr("SpawnFailed", err.Error()), nil
	}

	// Step 7: Success — process completed with exit code 0
	return makeProcessResultOk(
		stdoutBuf.Bytes(),
		stderrBuf.Bytes(),
		0,
		false,
		resolvedPath,
	), nil
}

// limitedWriter wraps a writer with a byte limit.
// When exceeded, further writes are silently discarded and exceeded is set.
type limitedWriter struct {
	w        io.Writer
	max      int64
	written  int64
	exceeded bool
}

func (lw *limitedWriter) Write(p []byte) (int, error) {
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

// makeProcessResultErrInt wraps a ProcessError(int) in Result's Err constructor
func makeProcessResultErrInt(ctorName string, value int64) eval.Value {
	procErr := makeProcessError(ctorName, []eval.Value{&eval.IntValue{Value: int(value)}})
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Err",
		Fields:     []eval.Value{procErr},
	}
}

// makeProcessResultErrSignal wraps AbnormalExit(int, string) in Result's Err constructor
func makeProcessResultErrSignal(sigNum int, sigName string) eval.Value {
	procErr := makeProcessError("AbnormalExit", []eval.Value{
		&eval.IntValue{Value: sigNum},
		&eval.StringValue{Value: sigName},
	})
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Err",
		Fields:     []eval.Value{procErr},
	}
}
