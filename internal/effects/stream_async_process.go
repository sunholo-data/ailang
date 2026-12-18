//go:build !js

package effects

import (
	"context"
	"fmt"

	"github.com/sunholo-data/ailang/internal/eval"
)

// StreamAsyncExecProcess spawns a subprocess and delivers its stdout as fixed-chunk SourceBytes events.
//
// Args: [cmd: string, args: [string], name: string, priority: int, chunkSize: int]
// Returns: StreamSource(int) — opaque handle stored in StreamContext.sources
// Requires: Process capability (for subprocess spawning) + Stream capability (for source creation)
func StreamAsyncExecProcess(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 5 {
		return nil, fmt.Errorf("_stream_async_exec_process: expected 5 arguments (cmd, args, name, priority, chunkSize), got %d", len(args))
	}
	chunkSizeVal, ok := args[4].(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("_stream_async_exec_process: expected int for chunkSize, got %T", args[4])
	}
	return streamAsyncExecProcessWithMode(ctx, "_stream_async_exec_process", args[0], args[1], args[2], args[3], readFixedChunk, int(chunkSizeVal.Value))
}

// StreamAsyncExecProcessLines spawns a subprocess and delivers its stdout line-by-line
// as SourceText(name, line) events, followed by ProcessExited(name, exitCode).
//
// Args: [cmd: string, args: [string], name: string, priority: int]
// Returns: StreamSource(int)
func StreamAsyncExecProcessLines(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 4 {
		return nil, fmt.Errorf("_stream_async_exec_process_lines: expected 4 arguments (cmd, args, name, priority), got %d", len(args))
	}
	maxLineBytes := 1 * 1024 * 1024
	if ctx.Stream != nil && ctx.Stream.MaxMessageSize > 0 {
		maxLineBytes = int(ctx.Stream.MaxMessageSize)
	}
	return streamAsyncExecProcessWithMode(ctx, "_stream_async_exec_process_lines", args[0], args[1], args[2], args[3], readLines, maxLineBytes)
}

// StreamAsyncExecProcessStream spawns a subprocess and delivers its stdout bytes
// immediately as OS pipe reads return (up to maxChunkSize per SourceBytes event),
// followed by ProcessExited(name, exitCode).
//
// Args: [cmd: string, args: [string], name: string, priority: int, maxChunkSize: int]
// Returns: StreamSource(int)
func StreamAsyncExecProcessStream(ctx *EffContext, args []eval.Value) (eval.Value, error) {
	if len(args) != 5 {
		return nil, fmt.Errorf("_stream_async_exec_process_stream: expected 5 arguments (cmd, args, name, priority, maxChunkSize), got %d", len(args))
	}
	maxChunkSizeVal, ok := args[4].(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("_stream_async_exec_process_stream: expected int for maxChunkSize, got %T", args[4])
	}
	return streamAsyncExecProcessWithMode(ctx, "_stream_async_exec_process_stream", args[0], args[1], args[2], args[3], readAvailable, int(maxChunkSizeVal.Value))
}

func streamAsyncExecProcessWithMode(ctx *EffContext, builtinName string, cmdArg, argsArg, nameArg, priorityArg eval.Value, mode processReadMode, chunkSize int) (eval.Value, error) {
	cmdVal, ok := cmdArg.(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("%s: expected string for cmd, got %T", builtinName, cmdArg)
	}

	argsVal, ok := argsArg.(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("%s: expected list for args, got %T", builtinName, argsArg)
	}
	cmdArgs := make([]string, len(argsVal.Elements))
	for i, elem := range argsVal.Elements {
		strVal, ok := elem.(*eval.StringValue)
		if !ok {
			return nil, fmt.Errorf("%s: args[%d] expected string, got %T", builtinName, i, elem)
		}
		cmdArgs[i] = strVal.Value
	}

	nameVal, ok := nameArg.(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("%s: expected string for name, got %T", builtinName, nameArg)
	}

	priorityVal, ok := priorityArg.(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("%s: expected int for priority, got %T", builtinName, priorityArg)
	}

	if ctx.Stream == nil {
		return nil, fmt.Errorf("E_STREAM_NO_CONTEXT: Stream effect not configured (missing --caps Stream)")
	}

	// A process source is a Process operation: the Stream label alone must
	// not authorize it (M-EXECUTOR-POLICY-HARDENING M3, AC7). The builtin's
	// effect row says {Stream, Process}; this is the runtime half.
	if err := ctx.RequireCap("Process"); err != nil {
		return nil, fmt.Errorf("%s: %w", builtinName, err)
	}
	if ctx.Process != nil && ctx.Process.Confined {
		return nil, fmt.Errorf("%s: a process source is not available under confined Process (restricted mode is exec-only)", builtinName)
	}

	// Resolve command path via the one Process authorizer (allowlist + subcommands + LookPath)
	resolvedPath, denial := ctx.Process.Authorize(cmdVal.Value, cmdArgs)
	if denial != nil {
		return nil, fmt.Errorf("%s: %w", builtinName, denial)
	}

	admission, err := ctx.BeginWorker()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", builtinName, err)
	}
	var source EventSource
	switch mode {
	case readLines:
		source, err = NewProcessLineSource(admission.Context(), resolvedPath, cmdArgs, nameVal.Value, int(priorityVal.Value), chunkSize)
	case readAvailable:
		source, err = NewProcessStreamSource(admission.Context(), resolvedPath, cmdArgs, nameVal.Value, int(priorityVal.Value), chunkSize)
	default:
		source, err = NewProcessSource(admission.Context(), resolvedPath, cmdArgs, nameVal.Value, int(priorityVal.Value), chunkSize)
	}
	if err != nil {
		admission.Abort()
		return nil, fmt.Errorf("%s: %w", builtinName, err)
	}
	worker := source.(*processSource)
	// Register data before completing admission: host source teardown follows
	// the owner barrier and must not miss a concurrently starting source.
	sourceID := ctx.Stream.AcquireSource(source)
	admission.SetResourceID(sourceID)
	if err := admission.Complete(worker); err != nil {
		ctx.Stream.ReleaseSource(sourceID)
		return nil, fmt.Errorf("%s: %w", builtinName, err)
	}
	go func() {
		<-worker.Done()
		// Event delivery outlives the OS child: retain the source so even a fast
		// child's queued final bytes remain selectable. Host teardown or explicit
		// cancellation releases the source data. Keep failures owned for receipt.
		if worker.Join(context.Background()) == nil {
			admission.ReleaseWorker(worker)
		}
	}()
	return makeStreamSource(sourceID), nil
}
