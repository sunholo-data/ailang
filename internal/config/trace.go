package config

import (
	"strconv"
	"strings"
)

// AILANG's own execution tracing (internal/trace) — distinct from OTLP
// export, which telemetry.go covers.
const (
	EnvTrace          = "AILANG_TRACE"
	EnvNoTrace        = "AILANG_NO_TRACE"
	EnvTraceMaxSpans  = "AILANG_TRACE_MAX_SPANS"
	EnvTraceValues    = "AILANG_TRACE_VALUES"
	EnvTraceRecording = "AILANG_TRACE_RECORDING"
)

var traceVars = []Var{
	{EnvTrace, "standard", AreaTrace, "Tracing tier: off, standard or deep (~2x overhead); off also stops trace export; an unknown value is an error."},
	{EnvNoTrace, "0", AreaTrace, "1 selects the off tier when AILANG_TRACE is unset."},
	{EnvTraceMaxSpans, "500", AreaTrace, "Cap on spans kept per trace; a non-integer or negative value keeps the default."},
	{EnvTraceValues, "", AreaTrace, "Value-recording mode when the --trace-values flag is empty; an unknown value is an error, never a widening."},
	{EnvTraceRecording, "0", AreaTrace, "1 records span names into the TraceRegistry at start-up."},
}

// traceTierFlag is the process's --trace-tier value; see SetTraceTierFlag.
var traceTierFlag string

// SetTraceTierFlag records the --trace-tier flag, which wins over AILANG_TRACE
// and AILANG_NO_TRACE for the whole process. Call it once, before telemetry is
// initialized: the export switch reads the tier. It does not touch the
// environment, so child processes keep the tier they were given.
func SetTraceTierFlag(v string) { traceTierFlag = v }

// TraceTier returns the --trace-tier flag, else AILANG_TRACE, verbatim; "" when
// neither is set. internal/trace parses it and applies the NoTrace and default
// rules.
func TraceTier() string {
	if traceTierFlag != "" {
		return traceTierFlag
	}
	return get(EnvTrace)
}

// IsTraceOffName reports whether s names the off tier.
func IsTraceOffName(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "off", "none", "disabled":
		return true
	}
	return false
}

// TracingOff reports whether the off tier is selected, with the precedence of
// internal/trace.TierFromEnv: the tier when one is named, else NoTrace.
func TracingOff() bool {
	if v := TraceTier(); v != "" {
		return IsTraceOffName(v)
	}
	return NoTrace()
}

// NoTrace reports AILANG_NO_TRACE=1.
func NoTrace() bool { return getOr(EnvNoTrace) == "1" }

// TraceMaxSpans returns AILANG_TRACE_MAX_SPANS as a non-negative integer,
// falling back to the registered default when unset or invalid.
func TraceMaxSpans() int {
	if v := get(EnvTraceMaxSpans); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	n, _ := strconv.Atoi(defaultOf(EnvTraceMaxSpans))
	return n
}

// TraceValues returns AILANG_TRACE_VALUES verbatim, "" when unset.
func TraceValues() string { return get(EnvTraceValues) }

// TraceRecording reports AILANG_TRACE_RECORDING=1.
func TraceRecording() bool { return getOr(EnvTraceRecording) == "1" }
