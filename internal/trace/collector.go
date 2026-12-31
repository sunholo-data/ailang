package trace

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/sunholo-data/ailang/internal/core"
)

const traceVersion = "1.0"

// Collector accumulates trace events during AILANG program execution.
// Records evaluation and concurrent host cleanup safely. Span nesting models
// one evaluation; cleanup effects observe the current serialized span.
// Set on EffContext.Trace before execution begins.
type Collector struct {
	mu        sync.RWMutex
	events    []TraceEvent
	startTime time.Time
	depth     int
	enabled   bool
	engine    Engine // reported on module_end

	// retainedBytes tracks the approximate size of the values held in events,
	// so the retention cap can be expressed in BYTES. Event count is the wrong
	// dimension: one function_enter carrying an accumulator was measured at
	// 6,133 bytes, so a count cap admits a thousand fat events (6 MB) while
	// rejecting a hundred thousand thin ones (2 MB).
	retainedBytes int
	// dropped counts events evicted by the retention cap. Surfaced so a
	// truncated trace announces itself rather than silently lying.
	dropped int

	// valueMode decides whether values are recorded at all. Orthogonal to tier.
	valueMode ValueMode

	// labelScopes is the stack of IFC labels whose dynamic extent is being
	// evaluated (M-TRACE-LABEL-AWARE, label_scope.go). Non-empty means no
	// value is recorded, whatever site rendered it.
	labelScopes []string

	// maxValueBytes bounds each rendered argument/result. This is what turns a
	// recursion over a growing accumulator from O(n^2) into O(n): every call
	// still gets its event, but no single value can be arbitrarily large.
	maxValueBytes int
	// maxRetainedBytes bounds the total retained. On overflow the OLDEST events
	// are evicted — the tail is what a debugger needs.
	maxRetainedBytes int

	// tier governs WHICH events are recorded. Before M-TRACE-TIER-NOT-ENFORCED
	// the collector had no tier at all: it was resolved in cmd/ailang, used to
	// decide whether a collector existed and which banner to print, and never
	// passed in — so `standard` and `deep` recorded identically, against the
	// documented behavior in options.go. That cost 2059 MB of peak RSS on a
	// 400-iteration accumulator loop (106 MB with tracing off), and made every
	// function's arguments and results a retained value surface by default.
	tier Tier

	// Track function entry times for duration calculation
	funcEntryTimes map[int]time.Time // depth -> entry time

	// OnEvent is called for each trace event as it is recorded.
	// Used by WASM to stream events to JavaScript in real-time.
	// Nil means no streaming (events are only accumulated in events[]).
	// Assign only before recording starts; use SetOnEvent for live changes.
	// Callbacks run outside the lock and must synchronize their own shared sinks.
	OnEvent func(TraceEvent)

	// OTEL-compatible span IDs (M-WASM-TRACE)
	traceID   string   // consistent across all events in one execution
	spanStack []string // stack of active span IDs (push on enter, pop on exit)
}

// NewCollector creates a new trace collector that records everything.
//
// Callers with a tier in hand should use NewCollectorWithTier. This constructor
// defaults to TierDeep because a caller that supplied no tier has expressed no
// preference, and silently recording LESS than such a caller expects would lose
// data with no diagnostic. The CLI always passes a tier.
func NewCollector() *Collector {
	return NewCollectorWithTier(TierDeep)
}

// NewCollectorWithTier creates a collector that records only what the given tier
// admits. See Tier in options.go for what each one covers.
func NewCollectorWithTier(tier Tier) *Collector {
	return &Collector{
		events:           make([]TraceEvent, 0, 256),
		startTime:        time.Now(),
		depth:            0,
		enabled:          true,
		tier:             tier,
		maxValueBytes:    DefaultMaxValueBytes,
		maxRetainedBytes: DefaultMaxRetainedBytes,
		funcEntryTimes:   make(map[int]time.Time),
		traceID:          generateID(16), // 32-hex-char trace ID (W3C trace-context)
		spanStack:        make([]string, 0, 16),
	}
}

// RecordsFunctionCalls reports whether per-call function events are admitted at
// this collector's tier.
//
// Exposed so the evaluator can skip RENDERING arguments that would be discarded.
// The rendering — a String() per argument, per call — is where the superlinear
// cost is actually paid, so gating only inside the collector would fix the
// retention without fixing the memory.
func (c *Collector) RecordsFunctionCalls() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.tier >= TierDeep
}

// ValueBudget tells a render site how to render a value BEFORE recording it:
// redacted means "record only the byte count" (see RedactedDescriptor), else
// maxBytes is the per-value budget for eval.ShowBounded (<= 0 = unbounded).
//
// This exists because bounding inside the collector fixes retention but not
// peak: by the time boundValues ran, the site had already materialised the
// whole value. record() still applies boundValues as a backstop for sites
// that pass raw strings; both markers are idempotent so a pre-bounded value
// passes through unchanged (M-V1-MEMORY-FOOTPRINT M1).
func (c *Collector) ValueBudget() (maxBytes int, redacted bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.maxValueBytes, c.valueMode == ValuesRedacted
}

// generateID returns a random hex string of the given byte length (2*n hex chars).
func generateID(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// pushSpan generates a new span ID, pushes it onto the stack, and returns it.
func (c *Collector) pushSpan() string {
	id := generateID(8) // 16-hex-char span ID
	c.spanStack = append(c.spanStack, id)
	return id
}

// popSpan removes and returns the top span ID from the stack.
// Returns empty string if stack is empty.
func (c *Collector) popSpan() string {
	if len(c.spanStack) == 0 {
		return ""
	}
	id := c.spanStack[len(c.spanStack)-1]
	c.spanStack = c.spanStack[:len(c.spanStack)-1]
	return id
}

// currentSpanID returns the span ID at the top of the stack (current parent).
func (c *Collector) currentSpanID() string {
	if len(c.spanStack) == 0 {
		return ""
	}
	return c.spanStack[len(c.spanStack)-1]
}

// Enabled returns whether trace collection is active.
func (c *Collector) Enabled() bool {
	if c == nil {
		return false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.enabled
}

// Events returns all collected events.
func (c *Collector) Events() []TraceEvent {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	events := make([]TraceEvent, len(c.events))
	for i, event := range c.events {
		events[i] = cloneTraceEvent(event)
	}
	return events
}

// RecordModuleStart records module entry.
func (c *Collector) RecordModuleStart(name string, caps []string) {
	if !c.beginRecord(TierStandard) {
		return
	}
	parentSpan := c.currentSpanID()
	spanID := c.pushSpan()
	evt := TraceEvent{
		Version:      traceVersion,
		Event:        EventModuleStart,
		TimestampNS:  c.nowNS(),
		TraceID:      c.traceID,
		SpanID:       spanID,
		ParentSpanID: parentSpan,
		Module: &ModuleEvent{
			Name: name,
			Caps: caps,
		},
	}
	c.record(evt)
}

// SetEngine notes which engine ran the entry function, for module_end.
func (c *Collector) SetEngine(e Engine) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.engine = e
}

// RecordModuleEnd records module completion.
func (c *Collector) RecordModuleEnd(name string, durationNS int64) {
	if !c.beginRecord(TierStandard) {
		return
	}
	spanID := c.popSpan()
	evt := TraceEvent{
		Version:     traceVersion,
		Event:       EventModuleEnd,
		TimestampNS: c.nowNS(),
		TraceID:     c.traceID,
		SpanID:      spanID,
		Module: &ModuleEvent{
			Name:         name,
			DurationNS:   durationNS,
			Engine:       c.engine.Name,
			EngineReason: c.engine.Reason,
		},
	}
	c.record(evt)
}

// Explicit names come from runtime strings, unlike compiler-generated
// function names. Apply value limits and redaction while holding the lock.
func (c *Collector) spanName(name string, minimum Tier) string {
	if minimum == TierDeep {
		return core.DisplayFuncName(name)
	}
	if label := c.labelScopeLocked(); label != "" {
		return LabelRedactedMarker(label)
	}
	if c.valueMode == ValuesRedacted {
		return redactValue(name)
	}
	return truncateValue(name, c.maxValueBytes)
}

// RecordFunctionEnter records function call entry.
func (c *Collector) RecordFunctionEnter(name string, args []string) {
	c.recordEnter(name, args, TierDeep)
}

// RecordSpanStart opens an explicit std/trace span even at the standard tier.
func (c *Collector) RecordSpanStart(name string) {
	c.recordEnter(name, nil, TierStandard)
}

func (c *Collector) recordEnter(name string, args []string, minimum Tier) {
	if !c.beginRecord(minimum) {
		return
	}
	c.depth++
	c.funcEntryTimes[c.depth] = time.Now()
	parentSpan := c.currentSpanID()
	spanID := c.pushSpan()
	evt := TraceEvent{
		Version:      traceVersion,
		Event:        EventFunctionEnter,
		TimestampNS:  c.nowNS(),
		Depth:        c.depth,
		TraceID:      c.traceID,
		SpanID:       spanID,
		ParentSpanID: parentSpan,
		Function: &FunctionEvent{
			Name: c.spanName(name, minimum),
			Args: args,
		},
	}
	c.record(evt)
}

// RecordFunctionExit records function return.
func (c *Collector) RecordFunctionExit(name string, result string) {
	c.recordExit(name, result, TierDeep)
}

// RecordSpanEnd closes an explicit std/trace span.
func (c *Collector) RecordSpanEnd(name string) {
	c.recordExit(name, "", TierStandard)
}

func (c *Collector) recordExit(name, result string, minimum Tier) {
	if !c.beginRecord(minimum) {
		return
	}
	var durationNS int64
	if entry, ok := c.funcEntryTimes[c.depth]; ok {
		durationNS = time.Since(entry).Nanoseconds()
		delete(c.funcEntryTimes, c.depth)
	}
	spanID := c.popSpan()
	evt := TraceEvent{
		Version:     traceVersion,
		Event:       EventFunctionExit,
		TimestampNS: c.nowNS(),
		Depth:       c.depth,
		TraceID:     c.traceID,
		SpanID:      spanID,
		Function: &FunctionEvent{
			Name:       c.spanName(name, minimum),
			Result:     result,
			DurationNS: durationNS,
		},
	}
	if c.depth > 0 {
		c.depth--
	}
	c.record(evt)
}

// RecordEffect records an effect invocation.
func (c *Collector) RecordEffect(effectName, opName string, args []string, result string) {
	if !c.beginRecord(TierStandard) {
		return
	}
	evt := EffectEvent{
		EffectName: effectName,
		OpName:     opName,
		Args:       args,
		Result:     result,
	}
	// Flag known non-deterministic operations for replay tolerance
	if IsNonDeterministic(effectName, opName) {
		f := false
		evt.Deterministic = &f
	}
	traceEvt := TraceEvent{
		Version:     traceVersion,
		Event:       EventEffect,
		TimestampNS: c.nowNS(),
		Depth:       c.depth,
		TraceID:     c.traceID,
		SpanID:      c.currentSpanID(),
		Effect:      &evt,
	}
	c.record(traceEvt)
}

// RecordModedEffect records an effect invocation carrying a parameterised-effect
// mode and its replay-contract label (M-EFFECT-REPLAY-CONTRACTS). Behaves like
// RecordEffect but additionally attaches mode + contract. Empty mode/contract
// strings are omitted from the serialised event (omitempty), so this is safe to
// call for any effect; callers pass "" when a field is not applicable.
func (c *Collector) RecordModedEffect(effectName, opName string, args []string, result, mode, contract string) {
	if !c.beginRecord(TierStandard) {
		return
	}
	evt := EffectEvent{
		EffectName: effectName,
		OpName:     opName,
		Args:       args,
		Result:     result,
		Mode:       mode,
		Contract:   contract,
	}
	if IsNonDeterministic(effectName, opName) {
		f := false
		evt.Deterministic = &f
	}
	traceEvt := TraceEvent{
		Version:     traceVersion,
		Event:       EventEffect,
		TimestampNS: c.nowNS(),
		Depth:       c.depth,
		TraceID:     c.traceID,
		SpanID:      c.currentSpanID(),
		Effect:      &evt,
	}
	c.record(traceEvt)
}

// RecordAIEffect records an AI effect invocation with optional routing metadata.
//
// Behaves like RecordEffect with EffectName="AI" but additionally attaches
// the supplied ResolvedRoute (which may be nil for non-routed AI calls).
// Used by the AI effect ops to surface OpenRouter routing decisions in the
// trace stream.
func (c *Collector) RecordAIEffect(opName string, args []string, result string, route *ResolvedRoute) {
	if !c.beginRecord(TierStandard) {
		return
	}
	evt := EffectEvent{
		EffectName: "AI",
		OpName:     opName,
		Args:       args,
		Result:     result,
		Route:      route,
	}
	if IsNonDeterministic("AI", opName) {
		f := false
		evt.Deterministic = &f
	}
	traceEvt := TraceEvent{
		Version:     traceVersion,
		Event:       EventEffect,
		TimestampNS: c.nowNS(),
		Depth:       c.depth,
		TraceID:     c.traceID,
		SpanID:      c.currentSpanID(),
		Effect:      &evt,
	}
	c.record(traceEvt)
}

// RecordContractCheck records a contract verification result.
func (c *Collector) RecordContractCheck(kind string, passed bool, msg, location, function string) {
	if !c.beginRecord(TierStandard) {
		return
	}
	evt := TraceEvent{
		Version:     traceVersion,
		Event:       EventContractCheck,
		TimestampNS: c.nowNS(),
		Depth:       c.depth,
		TraceID:     c.traceID,
		SpanID:      c.currentSpanID(),
		Contract: &ContractEvent{
			Kind:     kind,
			Passed:   passed,
			Message:  msg,
			Location: location,
			Function: function,
		},
	}
	c.record(evt)
}

// RecordBudgetDelta records a budget state change after an effect invocation.
func (c *Collector) RecordBudgetDelta(effect string, used, limit, remaining, physical int) {
	if !c.beginRecord(TierStandard) {
		return
	}
	evt := TraceEvent{
		Version:     traceVersion,
		Event:       EventBudgetDelta,
		TimestampNS: c.nowNS(),
		Depth:       c.depth,
		TraceID:     c.traceID,
		SpanID:      c.currentSpanID(),
		Budget: &BudgetEvent{
			Effect:    effect,
			Used:      used,
			Limit:     limit,
			Remaining: remaining,
			Physical:  physical,
		},
	}
	c.record(evt)
}

// RecordError records an error event.
func (c *Collector) RecordError(msg, location string) {
	if !c.beginRecord(TierStandard) {
		return
	}
	evt := TraceEvent{
		Version:     traceVersion,
		Event:       EventError,
		TimestampNS: c.nowNS(),
		Depth:       c.depth,
		TraceID:     c.traceID,
		SpanID:      c.currentSpanID(),
		Error: &ErrorEvent{
			Message:  msg,
			Location: location,
		},
	}
	c.record(evt)
}

// BaseTime returns the collector's creation time.
// Used by EmitOTELSpans to reconstruct absolute timestamps.
func (c *Collector) BaseTime() time.Time {
	if c == nil {
		return time.Time{}
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.startTime
}

// SetOnEvent safely replaces the observer while evaluation is active.
func (c *Collector) SetOnEvent(observer func(TraceEvent)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.OnEvent = observer
}

// beginRecord owns state through record, which releases the lock before calling
// user code. Internal span/retention helpers must not acquire this lock again.
func (c *Collector) beginRecord(minimum Tier) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if !c.enabled || c.tier < minimum {
		c.mu.Unlock()
		return false
	}
	return true
}

// nowNS returns nanoseconds since collector creation.
func (c *Collector) nowNS() int64 {
	return time.Since(c.startTime).Nanoseconds()
}
