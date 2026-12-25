package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Trace is a trace whose times and ids no longer depend on the run.
type Trace struct {
	Events []string
	// Engine and EngineReason come from module_end. They differ on purpose, so
	// they are kept apart from the events.
	Engine, EngineReason string
	// Uses counts the effect operations by effect.
	Uses map[string]int
	// Calls counts the functions that started.
	Calls int
}

// Ids are numbered in order of first use, not removed: the shape of the span
// tree is part of the trace.
var (
	timeFields = []string{"timestamp_ns", "duration_ns"}
	idFields   = []string{"trace_id", "span_id", "parent_span_id"}
)

// readTrace normalises a JSONL trace. A line that is not an event is kept as it
// is: a program must not write to stdout while a trace is recorded there.
func readTrace(jsonl string) Trace {
	t := Trace{Uses: map[string]int{}}
	ids := map[string]string{}
	for _, line := range strings.Split(jsonl, "\n") {
		if line == "" {
			continue
		}
		event := map[string]any{}
		dec := json.NewDecoder(strings.NewReader(line))
		dec.UseNumber()
		if err := dec.Decode(&event); err != nil || event["event"] == nil || event["timestamp_ns"] == nil {
			// A program can print JSON too.
			t.Events = append(t.Events, "not an event: "+line)
			continue
		}
		if m, ok := event["module"].(map[string]any); ok {
			if name, ok := m["engine"].(string); ok {
				t.Engine = name
				t.EngineReason, _ = m["engine_reason"].(string)
			}
			delete(m, "engine")
			delete(m, "engine_reason")
		}
		if e, ok := event["effect"].(map[string]any); ok {
			name, _ := e["effect_name"].(string)
			t.Uses[name]++
		}
		if event["event"] == "function_enter" {
			t.Calls++
		}
		normalise(event, ids)
		if f := asMap(event["function"]); f["name"] == "std/clock.now" && f["result"] != nil {
			f["result"] = "time"
		}
		if e := asMap(event["effect"]); e["op_name"] == "shutdownWorkers" {
			args, _ := e["args"].([]any)
			for i := range args {
				if s, ok := args[i].(string); ok && strings.HasPrefix(s, "elapsed_ms=") {
					args[i] = "elapsed_ms=time"
				}
			}
		}
		out, err := json.Marshal(event) // map keys are sorted
		if err != nil {
			out = []byte("not an event: " + line)
		}
		t.Events = append(t.Events, string(out))
	}
	return t
}

func normalise(event map[string]any, ids map[string]string) {
	for _, field := range idFields {
		id, ok := event[field].(string)
		if !ok {
			continue
		}
		if ids[id] == "" {
			ids[id] = fmt.Sprintf("id%d", len(ids)+1)
		}
		event[field] = ids[id]
	}
	for _, part := range []map[string]any{event, asMap(event["module"]), asMap(event["function"])} {
		for _, field := range timeFields {
			if _, ok := part[field]; ok {
				part[field] = "time"
			}
		}
	}
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}
