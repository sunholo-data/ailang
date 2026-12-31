package builtins

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/trace"
)

// Explicit std/trace spans must survive the default tier's call filter (#2146).
func TestExplicitTraceSpans(t *testing.T) {
	for _, tier := range []trace.Tier{trace.TierStandard, trace.TierDeep, trace.TierOff} {
		t.Run(tier.String(), func(t *testing.T) {
			ctx := effects.NewEffContext(nil)
			ctx.Grant(effects.NewCapability("Trace"))
			ctx.Trace = trace.NewCollectorWithTier(tier)
			ctx.RecordFunctionEnter("automatic", []string{"arg"})
			ctx.RecordFunctionExit("automatic", "result")
			args := []eval.Value{&eval.StringValue{Value: "work"}}
			if _, err := traceSpanStartImpl(ctx, args); err != nil {
				t.Fatal(err)
			}
			ctx.RecordEffect("Trace", "progress", nil, "()")
			if _, err := traceSpanEndImpl(ctx, args); err != nil {
				t.Fatal(err)
			}
			events := ctx.Trace.Events()
			if tier == trace.TierOff {
				if len(events) != 0 {
					t.Fatalf("unexpected events with tracing off: %v", events)
				}
				return
			}
			if tier == trace.TierDeep {
				if len(events) != 5 || events[0].Function == nil || events[0].Function.Name != "automatic" {
					t.Fatalf("expected automatic and explicit spans, got %v", events)
				}
				events = events[2:]
			}
			if len(events) != 3 {
				t.Fatalf("expected explicit entry, effect and exit, got %v", events)
			}
			start, effect, end := events[0], events[1], events[2]
			if start.Event != trace.EventFunctionEnter || end.Event != trace.EventFunctionExit ||
				start.Function.Name != "work" || end.Function.Name != "work" ||
				start.SpanID == "" || effect.SpanID != start.SpanID || end.SpanID != start.SpanID {
				t.Fatalf("incorrect span around effect: %v", events)
			}
		})
	}
}

func TestExplicitSpanNameRedaction(t *testing.T) {
	c := trace.NewCollectorWithTier(trace.TierStandard)
	c.SetValueMode(trace.ValuesRedacted)
	c.RecordSpanStart("work")
	c.RecordSpanEnd("work")
	closeScope := c.PushLabelScope("secret")
	c.RecordSpanStart("private")
	c.RecordSpanEnd("private")
	closeScope()
	events := c.Events()
	if len(events) != 4 {
		t.Fatalf("expected two span pairs, got %v", events)
	}
	for i, e := range events {
		want := trace.RedactedDescriptor(len("work"))
		if i >= 2 {
			want = trace.LabelRedactedMarker("secret")
		}
		if e.Function.Name != want {
			t.Errorf("event %d name = %q, want %q", i, e.Function.Name, want)
		}
	}
}
