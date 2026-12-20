package effects

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// M-V1-MEMORY-FOOTPRINT M2 (D-E): with a sink attached, Debug.log lines are
// written when they arrive and never accumulate; --log-level is applied on
// arrival. Without a sink the collect-then-flush host contract is unchanged.

func attachedSink(minLevel int) (*DebugContext, *bytes.Buffer) {
	var buf bytes.Buffer
	d := NewDebugContext()
	DebugSink{W: &buf, MinLevel: minLevel}.Attach(d)
	return d, &buf
}

func TestDebugLogStreamsThroughSinkAndDoesNotAccumulate(t *testing.T) {
	d, buf := attachedSink(0)
	for i := 0; i < 1000; i++ {
		d.Log(fmt.Sprintf("line %d", i), "t.ail:1")
	}
	if got := len(d.Collect().Logs); got != 0 {
		t.Fatalf("sink attached but %d lines were retained", got)
	}
	if n := strings.Count(buf.String(), "\n"); n != 1000 {
		t.Fatalf("sink received %d lines, want 1000", n)
	}
	if !strings.Contains(buf.String(), "line 999") {
		t.Fatalf("last line missing from sink output")
	}
}

func TestDebugLogFiltersByLevelOnArrival(t *testing.T) {
	d, buf := attachedSink(3) // ERROR
	d.Log(`{"severity":"DEBUG","message":"noise"}`, "t.ail:1")
	d.Log(`{"severity":"ERROR","message":"boom"}`, "t.ail:2")
	d.Log("plain text always passes", "t.ail:3")
	d.Log(`{"message":"no severity passes"}`, "t.ail:4")
	out := buf.String()
	if strings.Contains(out, "noise") {
		t.Fatalf("DEBUG line passed an ERROR threshold: %s", out)
	}
	for _, want := range []string{`"boom"`, "plain text always passes", "no severity passes"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if got := len(d.Collect().Logs); got != 0 {
		t.Fatalf("filtered lines were retained: %d", got)
	}
}

func TestDebugCheckFailureStreamsAndPassesAreNotRetained(t *testing.T) {
	d, buf := attachedSink(0)
	d.Check(true, "fine", "t.ail:1")
	d.Check(false, "broken", "t.ail:2")
	if !strings.Contains(buf.String(), "[ASSERT FAIL] broken at t.ail:2") {
		t.Fatalf("failed check not streamed: %q", buf.String())
	}
	if strings.Contains(buf.String(), "fine") {
		t.Fatalf("passed check was written: %q", buf.String())
	}
	if got := len(d.Collect().Assertions); got != 0 {
		t.Fatalf("sink attached but %d assertions were retained", got)
	}
	// Flush after streaming is a no-op: nothing is written twice.
	before := buf.Len()
	DebugSink{W: buf}.Flush(d)
	if buf.Len() != before {
		t.Fatalf("Flush re-emitted streamed output")
	}
}

func TestDebugContextWithoutSinkStillCollects(t *testing.T) {
	d := NewDebugContext()
	d.Log("kept", "t.ail:1")
	d.Check(false, "kept too", "t.ail:2")
	out := d.Collect()
	if len(out.Logs) != 1 || len(out.Assertions) != 1 {
		t.Fatalf("host contract changed: %+v", out)
	}
}

// A request clone must not share the log buffer of the server's context —
// serve-api runs requests concurrently on shallow clones. It must share the
// sink, so streamed lines still reach stderr.
func TestCloneGivesEachRequestItsOwnDebugContext(t *testing.T) {
	ctx := NewEffContext(nil)
	d, buf := attachedSink(0)
	ctx.Debug = d
	clone := ctx.Clone().(*EffContext)
	if clone.Debug == nil || clone.Debug == ctx.Debug {
		t.Fatalf("clone shares the Debug context (%p == %p)", clone.Debug, ctx.Debug)
	}
	clone.Debug.Log("from clone", "t.ail:1")
	if !strings.Contains(buf.String(), "from clone") {
		t.Fatalf("clone's sink not inherited: %q", buf.String())
	}
	if got := len(clone.Debug.Collect().Logs); got != 0 {
		t.Fatalf("the clone streamed its line AND retained %d", got)
	}
	// Without a sink, the clone shares the parent accumulator so Debug.log lines
	// emitted via runtime.CallEntrypoint are not silently dropped (#2355).
	plain := NewEffContext(nil)
	plain.Debug = NewDebugContext()
	pc := plain.Clone().(*EffContext)
	if pc.Debug != plain.Debug {
		t.Fatalf("clone without sink created a detached DebugContext (%p != %p)", pc.Debug, plain.Debug)
	}
	pc.Debug.Log("from clone without sink", "t.ail:1")
	if got := len(plain.Debug.Collect().Logs); got != 1 {
		t.Fatalf("expected parent accumulator to retain 1 line, got %d", got)
	}
}

// The CLI's entrypoint never runs on the context the runner attaches the sink
// to: CallEntrypoint forks the evaluator, and Clone gives the fork a Fresh()
// context that shares the sink. So "a context with a sink retains nothing"
// must hold for that cloned context too, for lines above AND below the level.
// TestDebugLogFiltersByLevelOnArrival covers only a directly attached sink;
// the runner-level TestDebugLogDoesNotAccumulateDuringRun sees only what is
// written, not what the clone keeps (review mutant D4b retained in the clone
// only, streamed every line, and passed both).
func TestClonedContextWithSinkRetainsNothing(t *testing.T) {
	ctx := NewEffContext(nil)
	d, buf := attachedSink(3) // ERROR
	ctx.Debug = d
	clone := ctx.Clone().(*EffContext)
	clone.Debug.Log(`{"severity":"DEBUG","message":"below"}`, "t.ail:1")
	clone.Debug.Log(`{"severity":"ERROR","message":"above"}`, "t.ail:2")
	clone.Debug.Check(true, "passes", "t.ail:3")
	clone.Debug.Check(false, "fails", "t.ail:4")
	out := buf.String()
	if strings.Contains(out, "below") || !strings.Contains(out, "above") || !strings.Contains(out, "[ASSERT FAIL] fails") {
		t.Fatalf("clone did not stream through the shared sink at ERROR: %q", out)
	}
	got := clone.Debug.Collect()
	if len(got.Logs) != 0 || cap(got.Logs) != 0 || len(got.Assertions) != 0 {
		t.Fatalf("the cloned context retained %d log lines (cap %d) and %d checks; want none — the entrypoint runs on this context",
			len(got.Logs), cap(got.Logs), len(got.Assertions))
	}
	if n := len(d.Collect().Logs); n != 0 {
		t.Fatalf("the parent context retained %d lines", n)
	}
}
