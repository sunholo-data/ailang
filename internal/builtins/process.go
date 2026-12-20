package builtins

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// Process effect builtins for AILANG
// Provides external command execution via os/exec

func init() {
	registerProcessExec()
	registerProcessExecWith()
	registerProcessTimeoutNs()
	registerProcessSpawn()
	registerProcessWriteStdin()
	registerProcessCloseStdin()
}

// registerProcessExec registers the _process_exec builtin
func registerProcessExec() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/process",
		Name:    "_process_exec",
		NumArgs: 2,
		IsPure:  false,
		Effect:  "Process",
		Type:    makeProcessExecType,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "Process", "exec", args)
		},

		Metadata: &BuiltinMetadata{
			Description: "Execute an external command synchronously",
			LongDesc: `Executes an external command with the given arguments. Returns a Result
type containing either ProcessOutput (stdout, stderr, exitCode, truncated,
resolvedPath) or a ProcessError.

Completion semantics:
- Ok(ProcessOutput) for all processes that exited (0 or non-zero), setting
  truncated=true when output exceeded --process-max-output or when a background
  child held an I/O pipe open past WaitDelay after clean exit.
- Err pre-start arms (NotAllowed, NotFound, PermissionDenied, SpawnFailed)
  guarantee the target program never executed.
- Err post-start arms (Timeout, OutputLimitExceeded, AbnormalExit) carry
  partial stdout and stderr captured up to the output cap.

The Process capability must be granted to use this function.`,

			Params: []ParamDoc{
				{Name: "cmd", Description: "Command name (resolved via PATH or allowlist)"},
				{Name: "args", Description: "List of string arguments"},
			},

			Returns: "Result[ProcessOutput, ProcessError]",

			Examples: []Example{
				{
					Code:        `let result = _process_exec("echo", ["hello", "world"])`,
					Description: "Execute echo command",
				},
			},

			Since:     "v0.8.0",
			Stability: StabilityStable,
			Tags:      []string{"process", "exec", "command", "shell", "system"},
			Category:  "process",
			SeeAlso:   []string{},
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _process_exec: %v", err))
	}
}

// registerProcessExecWith registers the _process_exec_with builtin
func registerProcessExecWith() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/process",
		Name:    "_process_exec_with",
		NumArgs: 1,
		IsPure:  false,
		Effect:  "Process",
		Type:    makeProcessExecWithType,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "Process", "execWith", args)
		},

		Metadata: &BuiltinMetadata{
			Description: "Execute an external command synchronously with per-call env, cwd, and timeout",
			LongDesc: `Executes an external command with per-call environment overrides, working directory,
and timeout. Returns Result[ProcessOutput, ProcessError]. Fail-closed under confined
Process mode (--policy restricted mode).`,

			Params: []ParamDoc{
				{Name: "opts", Description: "ExecOptions record {cmd, args, env, clearEnv, cwd, timeoutMs}"},
			},

			Returns: "Result[ProcessOutput, ProcessError]",

			Examples: []Example{
				{
					Code:        `let result = _process_exec_with({cmd: "env", args: [], env: [{key: "FOO", value: "bar"}], clearEnv: true, cwd: "", timeoutMs: 5000})`,
					Description: "Execute command with isolated environment and 5s timeout",
				},
			},

			Since:     "v1.1.0",
			Stability: StabilityExperimental,
			Tags:      []string{"process", "exec", "env", "cwd", "timeout", "system"},
			Category:  "process",
			SeeAlso:   []string{"_process_exec"},
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _process_exec_with: %v", err))
	}
}

// registerProcessTimeoutNs registers the _process_timeout_ns builtin (#2036).
func registerProcessTimeoutNs() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/process",
		Name:    "_process_timeout_ns",
		NumArgs: 1, // Unit-argument model: expects one argument (unit)
		IsPure:  false,
		Effect:  "Process",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Unit()).Returns(T.Int()).Effects("Process")
		},
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "Process", "timeoutNs", args)
		},

		Metadata: &BuiltinMetadata{
			Description: "Return the configured --process-timeout limit in nanoseconds",
			LongDesc: `Returns the configured Process execution timeout (--process-timeout) in
nanoseconds before any process starts. Preserves sub-millisecond precision
(e.g. 1500us returns 1500000) and represents 0 and negative values faithfully.`,
			Params:  []ParamDoc{},
			Returns: "Configured process timeout in nanoseconds",
			Examples: []Example{
				{
					Code:        `let limitNs = _process_timeout_ns()`,
					Description: "Read configured --process-timeout limit in nanoseconds",
				},
			},
			Since:     "v1.2.0",
			Stability: StabilityExperimental,
			Tags:      []string{"process", "timeout", "config", "system"},
			Category:  "process",
			SeeAlso:   []string{"_process_exec", "_process_exec_with"},
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _process_timeout_ns: %v", err))
	}
}

// registerProcessSpawn registers the _process_spawn_process builtin
func registerProcessSpawn() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/process",
		Name:    "_process_spawn_process",
		NumArgs: 2,
		IsPure:  false,
		Effect:  "Process",
		Type:    makeProcessSpawnType,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "Process", "spawnProcess", args)
		},

		Metadata: &BuiltinMetadata{
			Description: "Spawn a subprocess with writable stdin",
			LongDesc: `Spawns a long-running subprocess with a writable stdin pipe.
Stdout and stderr are discarded. Use writeProcessStdin to send data
and closeProcessStdin to signal EOF.

The Process capability must be granted to use this function.`,

			Params: []ParamDoc{
				{Name: "cmd", Description: "Command name (resolved via PATH or allowlist)"},
				{Name: "args", Description: "List of string arguments"},
			},

			Returns: "ProcessHandle",

			Examples: []Example{
				{
					Code:        `let handle = _process_spawn_process("cat", [])`,
					Description: "Spawn cat with writable stdin",
				},
			},

			Since:     "v0.9.0",
			Stability: StabilityStable,
			Tags:      []string{"process", "spawn", "stdin", "pipe", "streaming"},
			Category:  "process",
			SeeAlso:   []string{"_process_write_stdin", "_process_close_stdin"},
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _process_spawn_process: %v", err))
	}
}

// registerProcessWriteStdin registers the _process_write_stdin builtin
func registerProcessWriteStdin() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/process",
		Name:    "_process_write_stdin",
		NumArgs: 2,
		IsPure:  false,
		Effect:  "Process",
		Type:    makeProcessWriteStdinType,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "Process", "writeProcessStdin", args)
		},

		Metadata: &BuiltinMetadata{
			Description: "Write bytes to subprocess stdin",
			LongDesc: `Writes bytes to a managed process's stdin pipe. Returns Ok(())
on success or Err(reason) if the pipe is closed or buffer full.

Non-blocking: uses a 256-slot write channel with backpressure.`,

			Params: []ParamDoc{
				{Name: "handle", Description: "ProcessHandle from spawnProcess"},
				{Name: "data", Description: "Bytes to write to stdin"},
			},

			Returns: "Result[(), string]",

			Examples: []Example{
				{
					Code:        `let result = _process_write_stdin(handle, bytes)`,
					Description: "Write bytes to subprocess stdin",
				},
			},

			Since:     "v0.9.0",
			Stability: StabilityStable,
			Tags:      []string{"process", "stdin", "write", "pipe", "streaming"},
			Category:  "process",
			SeeAlso:   []string{"_process_spawn_process", "_process_close_stdin"},
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _process_write_stdin: %v", err))
	}
}

// registerProcessCloseStdin registers the _process_close_stdin builtin
func registerProcessCloseStdin() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/process",
		Name:    "_process_close_stdin",
		NumArgs: 1,
		IsPure:  false,
		Effect:  "Process",
		Type:    makeProcessCloseStdinType,
		Impl: func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			return effects.Call(ctx, "Process", "closeProcessStdin", args)
		},

		Metadata: &BuiltinMetadata{
			Description: "Close subprocess stdin pipe (signals EOF)",
			LongDesc: `Closes the stdin pipe of a managed process, signaling EOF.
The subprocess will receive EOF on its next read from stdin.
Safe to call multiple times (idempotent).`,

			Params: []ParamDoc{
				{Name: "handle", Description: "ProcessHandle from spawnProcess"},
			},

			Returns: "()",

			Examples: []Example{
				{
					Code:        `_process_close_stdin(handle)`,
					Description: "Close stdin pipe",
				},
			},

			Since:     "v0.9.0",
			Stability: StabilityStable,
			Tags:      []string{"process", "stdin", "close", "pipe", "eof"},
			Category:  "process",
			SeeAlso:   []string{"_process_spawn_process", "_process_write_stdin"},
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _process_close_stdin: %v", err))
	}
}

// makeProcessSpawnType builds: (String, List[String]) -> ProcessHandle ! {Process}
func makeProcessSpawnType() types.Type {
	T := types.NewBuilder()
	return T.Func(
		T.String(),         // cmd
		T.List(T.String()), // args
	).Returns(
		T.Con("ProcessHandle"),
	).Effects("Process")
}

// makeProcessWriteStdinType builds: (ProcessHandle, Bytes) -> Result[(), String] ! {Process}
func makeProcessWriteStdinType() types.Type {
	T := types.NewBuilder()
	return T.Func(
		T.Con("ProcessHandle"), // handle
		T.Bytes(),              // data
	).Returns(
		T.App("Result", T.Unit(), T.String()),
	).Effects("Process")
}

// makeProcessCloseStdinType builds: (ProcessHandle) -> () ! {Process}
func makeProcessCloseStdinType() types.Type {
	T := types.NewBuilder()
	return T.Func(
		T.Con("ProcessHandle"), // handle
	).Returns(
		T.Unit(),
	).Effects("Process")
}

// makeProcessExecType builds the type signature for _process_exec
// Type: (String, List[String])
//
//	-> Result[{stdout: Bytes, stderr: Bytes, exitCode: Int, truncated: Bool, resolvedPath: String}, ProcessError]
//	! {Process}
func makeProcessExecType() types.Type {
	T := types.NewBuilder()

	// ProcessOutput type
	outputType := T.Record(
		types.Field("stdout", T.Bytes()),
		types.Field("stderr", T.Bytes()),
		types.Field("exitCode", T.Int()),
		types.Field("truncated", T.Bool()),
		types.Field("resolvedPath", T.String()),
	)

	return T.Func(
		T.String(),         // cmd
		T.List(T.String()), // args
	).Returns(
		T.App("Result", outputType, T.Con("ProcessError")),
	).Effects("Process")
}

// makeProcessExecWithType builds the type signature for _process_exec_with
// Type: ({cmd: String, args: List[String], env: List[{key: String, value: String}], clearEnv: Bool, cwd: String, timeoutMs: Int})
//
//	-> Result[{stdout: Bytes, stderr: Bytes, exitCode: Int, truncated: Bool, resolvedPath: String}, ProcessError]
//	! {Process}
func makeProcessExecWithType() types.Type {
	T := types.NewBuilder()

	envVarType := T.Record(
		types.Field("key", T.String()),
		types.Field("value", T.String()),
	)

	optsType := T.Record(
		types.Field("cmd", T.String()),
		types.Field("args", T.List(T.String())),
		types.Field("env", T.List(envVarType)),
		types.Field("clearEnv", T.Bool()),
		types.Field("cwd", T.String()),
		types.Field("timeoutMs", T.Int()),
	)

	outputType := T.Record(
		types.Field("stdout", T.Bytes()),
		types.Field("stderr", T.Bytes()),
		types.Field("exitCode", T.Int()),
		types.Field("truncated", T.Bool()),
		types.Field("resolvedPath", T.String()),
	)

	return T.Func(
		optsType,
	).Returns(
		T.App("Result", outputType, T.Con("ProcessError")),
	).Effects("Process")
}
