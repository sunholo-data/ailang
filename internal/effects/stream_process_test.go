//go:build !js

package effects

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
)

func TestProcessSource_EchoOutput(t *testing.T) {
	src, err := NewProcessSource(context.Background(), "echo", []string{"hello world"}, "test", 5, 1024)
	if err != nil {
		t.Fatalf("NewProcessSource: %v", err)
	}
	defer src.Close()

	select {
	case evt, ok := <-src.Events():
		if !ok {
			t.Fatal("channel closed before receiving event")
		}
		if evt.kind != "source_bytes" {
			t.Errorf("kind = %q, want source_bytes", evt.kind)
		}
		if evt.sourceName != "test" {
			t.Errorf("sourceName = %q, want test", evt.sourceName)
		}
		got := string(evt.data)
		if got != "hello world\n" {
			t.Errorf("data = %q, want %q", got, "hello world\n")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for event")
	}

	// Next event should be ProcessExited(0)
	select {
	case evt, ok := <-src.Events():
		if !ok {
			t.Fatal("channel closed before receiving process_exited event")
		}
		if evt.kind != "process_exited" {
			t.Errorf("kind = %q, want process_exited", evt.kind)
		}
		if evt.sourceName != "test" {
			t.Errorf("sourceName = %q, want test", evt.sourceName)
		}
		if evt.code != 0 {
			t.Errorf("code = %d, want 0", evt.code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for process_exited event")
	}

	// Channel should close immediately after ProcessExited
	select {
	case _, ok := <-src.Events():
		if ok {
			t.Error("expected channel to close after process_exited")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for channel close")
	}
}

func TestProcessSource_ChunkSize(t *testing.T) {
	// Use printf to output exactly 10 bytes without trailing newline
	src, err := NewProcessSource(context.Background(), "printf", []string{"0123456789"}, "chunk", 1, 4)
	if err != nil {
		t.Fatalf("NewProcessSource: %v", err)
	}
	defer src.Close()

	var events []streamEvent
	for evt := range src.Events() {
		events = append(events, evt)
	}

	// 10 bytes / 4 chunk = 2 full chunks + 1 partial (2 bytes) + 1 trailing process_exited(0)
	if len(events) != 4 {
		t.Fatalf("got %d events, want 4: %+v", len(events), events)
	}
	if events[0].kind != "source_bytes" || string(events[0].data) != "0123" {
		t.Errorf("event[0] = (%q, %q), want (source_bytes, %q)", events[0].kind, string(events[0].data), "0123")
	}
	if events[1].kind != "source_bytes" || string(events[1].data) != "4567" {
		t.Errorf("event[1] = (%q, %q), want (source_bytes, %q)", events[1].kind, string(events[1].data), "4567")
	}
	if events[2].kind != "source_bytes" || string(events[2].data) != "89" {
		t.Errorf("event[2] = (%q, %q), want (source_bytes, %q)", events[2].kind, string(events[2].data), "89")
	}
	if events[3].kind != "process_exited" || events[3].sourceName != "chunk" || events[3].code != 0 {
		t.Errorf("event[3] = %+v, want process_exited(chunk, 0)", events[3])
	}
}

func TestProcessSource_PartialFinalChunk(t *testing.T) {
	// 3 bytes output, chunkSize=1024 → one partial chunk + trailing process_exited(0)
	src, err := NewProcessSource(context.Background(), "printf", []string{"abc"}, "partial", 1, 1024)
	if err != nil {
		t.Fatalf("NewProcessSource: %v", err)
	}
	defer src.Close()

	var events []streamEvent
	for evt := range src.Events() {
		events = append(events, evt)
	}

	if len(events) != 2 {
		t.Fatalf("got %d events, want 2: %+v", len(events), events)
	}
	if events[0].kind != "source_bytes" || string(events[0].data) != "abc" {
		t.Errorf("event[0] = (%q, %q), want (source_bytes, %q)", events[0].kind, string(events[0].data), "abc")
	}
	if events[1].kind != "process_exited" || events[1].sourceName != "partial" || events[1].code != 0 {
		t.Errorf("event[1] = %+v, want process_exited(partial, 0)", events[1])
	}
}

func TestProcessSource_CloseKillsProcess(t *testing.T) {
	// Start a long-running process
	src, err := NewProcessSource(context.Background(), "sleep", []string{"60"}, "sleeper", 1, 1024)
	if err != nil {
		t.Fatalf("NewProcessSource: %v", err)
	}

	// Close should kill the process
	src.Close()

	// Channel should close shortly after
	select {
	case _, ok := <-src.Events():
		if ok {
			// Might get an event, but eventually should close
			select {
			case <-src.Events():
			case <-time.After(6 * time.Second):
				t.Fatal("channel didn't close after Close()")
			}
		}
	case <-time.After(6 * time.Second):
		t.Fatal("channel didn't close after Close()")
	}
}

func TestProcessSource_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	src, err := NewProcessSource(ctx, "sleep", []string{"60"}, "ctx-test", 1, 1024)
	if err != nil {
		t.Fatalf("NewProcessSource: %v", err)
	}
	defer src.Close()

	// Cancel parent context
	cancel()

	// Channel should close as subprocess is killed
	select {
	case <-src.Events():
		// ok — either event or close
	case <-time.After(6 * time.Second):
		t.Fatal("channel didn't close after context cancellation")
	}
}

func TestProcessSource_CommandNotFound(t *testing.T) {
	_, err := NewProcessSource(context.Background(), "/nonexistent/binary", nil, "bad", 1, 1024)
	if err == nil {
		t.Fatal("expected error for nonexistent command, got nil")
	}
}

func TestProcessSource_InvalidChunkSize(t *testing.T) {
	_, err := NewProcessSource(context.Background(), "echo", []string{"test"}, "bad", 1, 0)
	if err == nil {
		t.Fatal("expected error for zero chunkSize")
	}

	_, err = NewProcessSource(context.Background(), "echo", []string{"test"}, "bad", 1, -1)
	if err == nil {
		t.Fatal("expected error for negative chunkSize")
	}
}

func TestProcessSource_EOFClosesCleanly(t *testing.T) {
	// Quick command that exits immediately with no stdout → process_exited(0) then close
	src, err := NewProcessSource(context.Background(), "true", nil, "quick", 1, 1024)
	if err != nil {
		t.Fatalf("NewProcessSource: %v", err)
	}
	defer src.Close()

	var events []streamEvent
	done := make(chan struct{})
	go func() {
		defer close(done)
		for evt := range src.Events() {
			events = append(events, evt)
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for channel close")
	}
	if len(events) != 1 || events[0].kind != "process_exited" || events[0].code != 0 {
		t.Fatalf("events = %+v, want single process_exited(0)", events)
	}
}

func TestProcessSource_ExitNonZeroAndCausalOrdering(t *testing.T) {
	src, err := NewProcessSource(context.Background(), "sh", []string{"-c", "echo hi; exit 3"}, "w", 5, 1024)
	if err != nil {
		t.Fatalf("NewProcessSource: %v", err)
	}
	defer src.Close()

	var events []streamEvent
	for evt := range src.Events() {
		events = append(events, evt)
	}

	if len(events) != 2 {
		t.Fatalf("got %d events, want 2: %+v", len(events), events)
	}
	if events[0].kind != "source_bytes" || events[0].sourceName != "w" || string(events[0].data) != "hi\n" {
		t.Errorf("event[0] = (%q, %q, %q), want (source_bytes, w, \"hi\\n\")", events[0].kind, events[0].sourceName, string(events[0].data))
	}
	if events[1].kind != "process_exited" || events[1].sourceName != "w" || events[1].code != 3 {
		t.Errorf("event[1] = %+v, want process_exited(w, 3)", events[1])
	}

	adt := eventToADT(events[1])
	tv, ok := adt.(*eval.TaggedValue)
	if !ok {
		t.Fatalf("eventToADT returned %T, want *eval.TaggedValue", adt)
	}
	if tv.ModulePath != "std/stream" || tv.TypeName != "StreamEvent" || tv.CtorName != "ProcessExited" {
		t.Errorf("ADT header = (%q, %q, %q), want (std/stream, StreamEvent, ProcessExited)", tv.ModulePath, tv.TypeName, tv.CtorName)
	}
	if len(tv.Fields) != 2 || tv.Fields[0].(*eval.StringValue).Value != "w" || tv.Fields[1].(*eval.IntValue).Value != 3 {
		t.Errorf("ADT fields = %+v, want (\"w\", 3)", tv.Fields)
	}
}

func TestProcessSource_SignalExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX signal exit codes are not supported on Windows")
	}
	src, err := NewProcessSource(context.Background(), "sh", []string{"-c", "kill -9 $$"}, "sig", 5, 1024)
	if err != nil {
		t.Fatalf("NewProcessSource: %v", err)
	}
	defer src.Close()

	var events []streamEvent
	for evt := range src.Events() {
		events = append(events, evt)
	}

	if len(events) != 1 {
		t.Fatalf("got %d events, want 1: %+v", len(events), events)
	}
	if events[0].kind != "process_exited" || events[0].sourceName != "sig" || events[0].code != -9 {
		t.Errorf("event[0] = %+v, want process_exited(sig, -9)", events[0])
	}
}

// echoThenWait gives a shell command that prints a, then b only after release.
// A source that held a back until the process ended would never deliver it, so
// the tests need no clock.
func echoThenWait(t *testing.T) (cmd string, release func()) {
	t.Helper()
	gate := filepath.Join(t.TempDir(), "gate")
	cmd = fmt.Sprintf("echo a; while [ ! -e '%s' ]; do sleep 0.05; done; echo b", filepath.ToSlash(gate))
	return cmd, func() {
		if err := os.WriteFile(gate, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProcessLineSource_LowLatencyAndExit(t *testing.T) {
	cmd, release := echoThenWait(t)
	src, err := NewProcessLineSource(context.Background(), "sh", []string{"-c", cmd}, "lines", 5, 1024*1024)
	if err != nil {
		t.Fatalf("NewProcessLineSource: %v", err)
	}
	defer src.Close()

	// The first line must arrive while the process still runs.
	select {
	case evt, ok := <-src.Events():
		if !ok {
			t.Fatal("channel closed before first line")
		}
		if evt.kind != "source_text" || evt.sourceName != "lines" || evt.text != "a" {
			t.Fatalf("event[0] = %+v, want source_text(lines, \"a\")", evt)
		}
		release()
	case <-time.After(30 * time.Second):
		t.Fatal("the first line did not arrive while the process was still running")
	}

	// Remaining events: "b" then ProcessExited("lines", 0)
	var rest []streamEvent
	for evt := range src.Events() {
		rest = append(rest, evt)
	}
	if len(rest) != 2 {
		t.Fatalf("got %d remaining events, want 2: %+v", len(rest), rest)
	}
	if rest[0].kind != "source_text" || rest[0].text != "b" {
		t.Errorf("event[1] = %+v, want source_text(lines, \"b\")", rest[0])
	}
	if rest[1].kind != "process_exited" || rest[1].sourceName != "lines" || rest[1].code != 0 {
		t.Errorf("event[2] = %+v, want process_exited(lines, 0)", rest[1])
	}
}

func TestProcessLineSource_StripsCRLF(t *testing.T) {
	src, err := NewProcessLineSource(context.Background(), "printf", []string{"one\\r\\ntwo\\n"}, "crlf", 1, 1024)
	if err != nil {
		t.Fatalf("NewProcessLineSource: %v", err)
	}
	defer src.Close()

	var events []streamEvent
	for evt := range src.Events() {
		events = append(events, evt)
	}
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3: %+v", len(events), events)
	}
	if events[0].kind != "source_text" || events[0].text != "one" {
		t.Errorf("event[0] = %+v, want source_text(one)", events[0])
	}
	if events[1].kind != "source_text" || events[1].text != "two" {
		t.Errorf("event[1] = %+v, want source_text(two)", events[1])
	}
	if events[2].kind != "process_exited" || events[2].code != 0 {
		t.Errorf("event[2] = %+v, want process_exited(0)", events[2])
	}
}

func TestProcessStreamSource_LowLatencyAndExit(t *testing.T) {
	cmd, release := echoThenWait(t)
	src, err := NewProcessStreamSource(context.Background(), "sh", []string{"-c", cmd}, "raw", 5, 4096)
	if err != nil {
		t.Fatalf("NewProcessStreamSource: %v", err)
	}
	defer src.Close()

	// "a\n" (2 bytes << 4096) must arrive immediately without waiting to fill 4096 bytes or EOF
	select {
	case evt, ok := <-src.Events():
		if !ok {
			t.Fatal("channel closed before first chunk")
		}
		if evt.kind != "source_bytes" || evt.sourceName != "raw" || string(evt.data) != "a\n" {
			t.Fatalf("event[0] = (%q, %q, %q), want (source_bytes, raw, \"a\\n\")", evt.kind, evt.sourceName, string(evt.data))
		}
		release()
	case <-time.After(30 * time.Second):
		t.Fatal("the first chunk did not arrive while the process was still running")
	}

	var rest []streamEvent
	for evt := range src.Events() {
		rest = append(rest, evt)
	}
	if len(rest) != 2 {
		t.Fatalf("got %d remaining events, want 2: %+v", len(rest), rest)
	}
	if rest[0].kind != "source_bytes" || string(rest[0].data) != "b\n" {
		t.Errorf("event[1] = (%q, %q), want (source_bytes, \"b\\n\")", rest[0].kind, string(rest[0].data))
	}
	if rest[1].kind != "process_exited" || rest[1].sourceName != "raw" || rest[1].code != 0 {
		t.Errorf("event[2] = %+v, want process_exited(raw, 0)", rest[1])
	}
}

func TestStreamAsyncExecProcessLinesAndStream_Ops(t *testing.T) {
	ctx := NewEffContext(nil)
	ctx.Grant(NewCapability("Stream"))
	ctx.Stream = NewStreamContext()

	// Missing Process cap must fail for both new ops
	_, err := StreamAsyncExecProcessLines(ctx, []eval.Value{
		&eval.StringValue{Value: "echo"},
		&eval.ListValue{Elements: []eval.Value{&eval.StringValue{Value: "hi"}}},
		&eval.StringValue{Value: "w"},
		&eval.IntValue{Value: 1},
	})
	if err == nil {
		t.Fatal("StreamAsyncExecProcessLines succeeded without Process capability")
	}
	_, err = StreamAsyncExecProcessStream(ctx, []eval.Value{
		&eval.StringValue{Value: "echo"},
		&eval.ListValue{Elements: []eval.Value{&eval.StringValue{Value: "hi"}}},
		&eval.StringValue{Value: "w"},
		&eval.IntValue{Value: 1},
		&eval.IntValue{Value: 4096},
	})
	if err == nil {
		t.Fatal("StreamAsyncExecProcessStream succeeded without Process capability")
	}

	// Confined Process must also fail
	ctx.Grant(NewCapability("Process"))
	ctx.Process = NewProcessContext()
	ctx.Process.Confined = true
	if _, err := StreamAsyncExecProcessLines(ctx, []eval.Value{
		&eval.StringValue{Value: "echo"},
		&eval.ListValue{Elements: []eval.Value{&eval.StringValue{Value: "hi"}}},
		&eval.StringValue{Value: "w"},
		&eval.IntValue{Value: 1},
	}); err == nil {
		t.Fatal("StreamAsyncExecProcessLines succeeded under confined Process")
	}

	// Normal execution succeeds and delivers SourceText / SourceBytes + ProcessExited
	ctx.Process.Confined = false
	t.Cleanup(func() { _ = ctx.CloseWorkers() })

	srcVal, err := StreamAsyncExecProcessLines(ctx, []eval.Value{
		&eval.StringValue{Value: "echo"},
		&eval.ListValue{Elements: []eval.Value{&eval.StringValue{Value: "hello-lines"}}},
		&eval.StringValue{Value: "l"},
		&eval.IntValue{Value: 1},
	})
	if err != nil {
		t.Fatalf("StreamAsyncExecProcessLines: %v", err)
	}
	id, err := extractSourceID(srcVal)
	if err != nil {
		t.Fatalf("extractSourceID: %v", err)
	}
	src, ok := ctx.Stream.GetSource(id)
	if !ok {
		t.Fatalf("source %d not found", id)
	}
	var events []streamEvent
	for evt := range src.Events() {
		events = append(events, evt)
	}
	if len(events) != 2 || events[0].kind != "source_text" || events[0].text != "hello-lines" || events[1].kind != "process_exited" || events[1].code != 0 {
		t.Fatalf("lines op events = %+v, want [source_text(hello-lines), process_exited(0)]", events)
	}

	srcVal2, err := StreamAsyncExecProcessStream(ctx, []eval.Value{
		&eval.StringValue{Value: "echo"},
		&eval.ListValue{Elements: []eval.Value{&eval.StringValue{Value: "hello-stream"}}},
		&eval.StringValue{Value: "s"},
		&eval.IntValue{Value: 1},
		&eval.IntValue{Value: 4096},
	})
	if err != nil {
		t.Fatalf("StreamAsyncExecProcessStream: %v", err)
	}
	id2, _ := extractSourceID(srcVal2)
	src2, _ := ctx.Stream.GetSource(id2)
	var events2 []streamEvent
	for evt := range src2.Events() {
		events2 = append(events2, evt)
	}
	if len(events2) != 2 || events2[0].kind != "source_bytes" || string(events2[0].data) != "hello-stream\n" || events2[1].kind != "process_exited" || events2[1].code != 0 {
		t.Fatalf("stream op events = %+v, want [source_bytes(hello-stream\\n), process_exited(0)]", events2)
	}
}

func TestProcessSource_NameAndPriority(t *testing.T) {
	src, err := NewProcessSource(context.Background(), "echo", []string{"x"}, "myproc", 42, 1024)
	if err != nil {
		t.Fatalf("NewProcessSource: %v", err)
	}
	defer src.Close()

	if src.Name() != "myproc" {
		t.Errorf("Name() = %q, want %q", src.Name(), "myproc")
	}
	if src.Priority() != 42 {
		t.Errorf("Priority() = %d, want 42", src.Priority())
	}
}
