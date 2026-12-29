package motoko

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/pkg/executor"
)

// motokoStateDir is the per-repo state subdirectory motoko writes to:
// session JSONL, profile config, etc. Used by findSessionJSONL when
// searching multiple candidate roots (workspace, MOTOKO_REPO, discovered).
const motokoStateDir = ".motoko"

// SessionEvent is the ONE decoder for motoko's session JSONL (schema v1:
// every event carries `schema_version: "1"`, `session_id`, and `type`;
// documented in motoko_agent design_docs/implemented/motoko_agent/
// m-motoko-eval-instrumentation.md). The eval adapter reads it for the
// Result; internal/observatory's ImportMotokoSession reads it for chains —
// it used to carry its own copy, which lacked the cache-token fields.
//
// json.RawMessage covers fields whose shape varies by event type so one
// struct spans all events — narrowed by a `type` switch in the consumer.
type SessionEvent struct {
	SchemaVersion string `json:"schema_version,omitempty"`
	SessionID     string `json:"session_id,omitempty"`
	Type          string `json:"type"`

	// Shared fields (present on most events)
	Step  *int   `json:"step,omitempty"`
	Model string `json:"model,omitempty"`

	// Per-step usage (thinking, native_tool_calls, native_tool_results)
	InputTokens              *int     `json:"input_tokens,omitempty"`
	OutputTokens             *int     `json:"output_tokens,omitempty"`
	CostUSD                  *float64 `json:"cost_usd,omitempty"`
	CacheReadInputTokens     *int     `json:"cache_read_input_tokens,omitempty"`
	CacheCreationInputTokens *int     `json:"cache_creation_input_tokens,omitempty"`

	// thinking event
	FinishReason string `json:"finish_reason,omitempty"`
	Text         string `json:"text,omitempty"`
	// ToolCallsRaw decodes the union: an int (count, in thinking events) or
	// an array of ToolCall objects (in native_tool_calls events). The
	// disambiguation happens in parseSessionLine using ev.Type — we do
	// NOT json-tag this as `tool_calls` because the field's shape varies.
	ToolCallsRaw json.RawMessage `json:"tool_calls,omitempty"`

	// session_start
	Task             string    `json:"task,omitempty"`
	MotokoCommit     string    `json:"motoko_commit,omitempty"`
	BrainVersion     string    `json:"brainVersion,omitempty"`
	ConfigProfile    string    `json:"config_profile,omitempty"`
	LoadedExtensions *[]string `json:"loaded_extensions,omitempty"`

	// context_limit_resolved (motoko main step-0 context window resolution, Row 22a)
	ContextLimit       *int                `json:"context_limit,omitempty"`
	ContextLimitSource *ContextLimitSource `json:"context_limit_source,omitempty"`

	// done event (per-step success)
	Output string `json:"output,omitempty"`
	Source string `json:"source,omitempty"`

	// run_summary (terminal totals)
	StepsExecuted       *int             `json:"steps_executed,omitempty"`
	Usage               *runSummaryUsage `json:"usage,omitempty"`
	TotalCostUSD        *float64         `json:"total_cost_usd,omitempty"`
	TotalCostMillicents *int             `json:"total_cost_millicents,omitempty"`
	DurationMS          *int64           `json:"duration_ms,omitempty"`
	Error               string           `json:"error,omitempty"`

	// dp7_verifier_rejected
	Errors string `json:"errors,omitempty"`

	// cost_warning — Threshold is unique to this event; total_cost_millicents
	// is shared with run_summary above (TotalCostMillicents field).
	Threshold     string `json:"threshold,omitempty"`
	CapMillicents *int   `json:"cap_millicents,omitempty"`

	// compaction_structural — the per-step elision level/threshold (e.g. 70/85/95).
	// compaction_extension / compaction_exhausted carry no level; Step is shared.
	Level *int `json:"level,omitempty"`

	// native_tool_results
	Results []ToolResult `json:"results,omitempty"`

	// NativeToolCalls is populated by ParseSessionLine from ToolCallsRaw
	// when ev.Type == "native_tool_calls" (where the field is an array).
	// Not json-tagged — set by the parser, not the decoder.
	NativeToolCalls []json.RawMessage `json:"-"`
}

// ContextLimitSource records how motoko main resolved the session's context
// window limit at step 0 (`context_limit_resolved` event, Motoko Mission Row 22a).
type ContextLimitSource struct {
	Arm           string `json:"arm,omitempty"`
	Origin        string `json:"origin,omitempty"`
	ProfileMiss   string `json:"profile_miss,omitempty"`
	CatalogueMiss string `json:"catalogue_miss,omitempty"`
	Model         string `json:"model,omitempty"`
}

// Format renders a concise, deterministic description of how context_limit was
// resolved (e.g. "profile (origin=ollama_microrag)" or
// "unknown (profile_miss=profile_key_absent, catalogue_miss=catalogue_absent)").
func (s *ContextLimitSource) Format() string {
	if s == nil {
		return ""
	}
	var details []string
	if s.Origin != "" {
		details = append(details, "origin="+s.Origin)
	}
	if s.Model != "" {
		details = append(details, "model="+s.Model)
	}
	if s.ProfileMiss != "" {
		details = append(details, "profile_miss="+s.ProfileMiss)
	}
	if s.CatalogueMiss != "" {
		details = append(details, "catalogue_miss="+s.CatalogueMiss)
	}
	arm := strings.TrimSpace(s.Arm)
	if arm == "" && len(details) == 0 {
		return ""
	}
	if arm == "" {
		arm = "unknown"
	}
	if len(details) == 0 {
		return arm
	}
	return fmt.Sprintf("%s (%s)", arm, strings.Join(details, ", "))
}

// ToolCall is one entry of a native_tool_calls event's array.
type ToolCall struct {
	ID        string          `json:"id"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
}

// ToolResult is one entry of a native_tool_results event's array.
type ToolResult struct {
	ToolCallID string          `json:"tool_call_id"`
	ExitCode   int             `json:"exit_code"`
	Stdout     string          `json:"stdout"`
	Stderr     string          `json:"stderr"`
	Payload    json.RawMessage `json:"payload"`
}

// ToolCalls decodes NativeToolCalls into typed entries; malformed entries
// are skipped, the count of NativeToolCalls remains the authority.
func (e *SessionEvent) ToolCalls() []ToolCall {
	out := make([]ToolCall, 0, len(e.NativeToolCalls))
	for _, raw := range e.NativeToolCalls {
		var tc ToolCall
		if json.Unmarshal(raw, &tc) == nil {
			out = append(out, tc)
		}
	}
	return out
}

// runSummaryUsage matches the omit-when-absent semantics of motoko's
// usage block. Cache fields are pointers so we can distinguish absent from 0.
type runSummaryUsage struct {
	InputTokens              int  `json:"input_tokens"`
	OutputTokens             int  `json:"output_tokens"`
	CacheReadInputTokens     *int `json:"cache_read_input_tokens,omitempty"`
	CacheCreationInputTokens *int `json:"cache_creation_input_tokens,omitempty"`
	TotalTokens              int  `json:"total_tokens"`
}

// ParseSessionLine parses a single JSONL line. Returns (event, raw, err).
// Raw map preserves the full payload for ProviderData round-trip.
func ParseSessionLine(line []byte) (*SessionEvent, map[string]any, error) {
	trimmed := strings.TrimSpace(string(line))
	if trimmed == "" {
		return nil, nil, fmt.Errorf("empty line")
	}
	if trimmed[0] != '{' {
		return nil, nil, fmt.Errorf("non-JSON line")
	}
	var ev SessionEvent
	if err := json.Unmarshal(line, &ev); err != nil {
		return nil, nil, fmt.Errorf("parse: %w", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(line, &raw); err != nil {
		// We have ev; raw is best-effort
		raw = nil
	}
	// Disambiguate the union-typed `tool_calls` field by event type:
	//   - thinking event:           tool_calls is int (count)
	//   - native_tool_calls event:  tool_calls is array of {id, tool, arguments}
	if len(ev.ToolCallsRaw) > 0 {
		if ev.Type == "native_tool_calls" {
			var arr []json.RawMessage
			if err := json.Unmarshal(ev.ToolCallsRaw, &arr); err == nil {
				ev.NativeToolCalls = arr
			}
		}
		// For thinking events the count is unused (we increment NumTurns
		// per thinking event regardless); no need to decode the int.
	}
	return &ev, raw, nil
}

// findSessionJSONL locates the session_<id>.jsonl file produced by a motoko
// run. Strategy:
//  1. If MOTOKO_SESSION_ID was set (we always set it), look for that exact
//     filename: ${workspace}/.motoko/logfile/<sessionID>.jsonl
//  2. Fall back to the newest *.jsonl in the same directory (handles cases
//     where the wrapper renames the file or our env-var injection didn't
//     reach the wrapper layer).
//  3. **MOTOKO_REPO fallback** (added after smoke testing 2026-05-08): the
//     current motoko wrapper does `cd "$MOTOKO_REPO"` before exec'ing the
//     agent, so JSONL actually lands in `$MOTOKO_REPO/.motoko/logfile/`
//     — NOT the workspace. Search there too.
//  4. **discoveredRepo fallback** (M-MOTOKO-EVAL-HARNESS-HARDENING M3b,
//     gap #5): when MOTOKO_REPO env is not set but the executor's
//     HealthCheck populated motokoRepo from `motoko --version` output,
//     use that path. Lets the adapter work with zero env-var setup.
//  5. Return ("", err) if none exist — caller treats as "no JSONL" and
//     emits a Result with Error pointing to that fact.
func findSessionJSONL(workspace, sessionID, discoveredRepo string) (string, error) {
	candidates := []string{filepath.Join(workspace, motokoStateDir, "logfile")}
	if motokoRepo := config.MotokoRepo(); motokoRepo != "" {
		candidates = append(candidates, filepath.Join(motokoRepo, motokoStateDir, "logfile"))
	} else if discoveredRepo != "" {
		// MOTOKO_REPO env was unset but `motoko --version` reported one.
		// This is the zero-config path: HealthCheck queried the binary,
		// stashed the answer, and now we use it without requiring the
		// caller to plumb an env var through their setup.
		candidates = append(candidates, filepath.Join(discoveredRepo, motokoStateDir, "logfile"))
	}

	var lastErr error
	for _, logDir := range candidates {
		if _, err := os.Stat(logDir); err != nil {
			lastErr = err
			continue
		}
		path, err := findJSONLInDir(logDir, sessionID)
		if err == nil {
			return path, nil
		}
		lastErr = err
	}
	return "", fmt.Errorf("motoko session JSONL not found in workspace or MOTOKO_REPO: %w", lastErr)
}

// findJSONLInDir is the single-directory search logic used by findSessionJSONL.
func findJSONLInDir(logDir, sessionID string) (string, error) {

	if sessionID != "" {
		candidate := filepath.Join(logDir, sessionID+".jsonl")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}

	// Fallback: newest .jsonl in dir
	entries, err := os.ReadDir(logDir)
	if err != nil {
		return "", fmt.Errorf("read motoko logfile dir: %w", err)
	}
	type fileTime struct {
		path string
		mod  int64
	}
	var jsonls []fileTime
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".jsonl") {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		jsonls = append(jsonls, fileTime{
			path: filepath.Join(logDir, ent.Name()),
			mod:  info.ModTime().UnixNano(),
		})
	}
	if len(jsonls) == 0 {
		return "", fmt.Errorf("no .jsonl files in %s", logDir)
	}
	sort.Slice(jsonls, func(i, j int) bool { return jsonls[i].mod > jsonls[j].mod })
	return jsonls[0].path, nil
}

// summarizeToolCall renders one motoko native tool call as a compact, bounded
// one-liner for the retained transcript: "<tool> <args>" with args truncated.
// For a write_file call this surfaces the destination path and a content
// preview — the signal we need to tell "wrote to the wrong path" from "made a
// non-write call and stopped". Robust to unknown arg shapes (dumps raw JSON).
func summarizeToolCall(raw json.RawMessage) string {
	var tc struct {
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &tc); err != nil {
		return truncateForTranscript(string(raw), 300)
	}
	name := tc.Tool
	if name == "" {
		name = "(unknown)"
	}
	if len(tc.Arguments) == 0 {
		return name
	}
	return name + " " + truncateForTranscript(string(tc.Arguments), 400)
}

// toolCallName extracts just the tool name from one native tool call, for the
// per-tool-name histogram. Mirrors summarizeToolCall's empty/unparseable handling
// so the count and the histogram never disagree on what a call was.
func toolCallName(raw json.RawMessage) string {
	var tc struct {
		Tool string `json:"tool"`
	}
	if err := json.Unmarshal(raw, &tc); err != nil {
		return "(unparseable)"
	}
	if tc.Tool == "" {
		return "(unknown)"
	}
	return tc.Tool
}

// truncateForTranscript bounds a transcript fragment, collapsing newlines so
// each tool call stays on one line, and appends a byte count when truncated.
func truncateForTranscript(s string, max int) string {
	s = strings.ReplaceAll(s, "\n", "\\n")
	if len(s) <= max {
		return s
	}
	return fmt.Sprintf("%s…(+%d bytes)", s[:max], len(s)-max)
}

// parseSessionJSONL reads a motoko session JSONL file and folds its events
// into an executor.Result. The terminal `run_summary` event is the
// authoritative source for totals when present; otherwise the parser sums
// per-step `thinking` events as a fallback (covers the crash-mid-run case
// where motoko never emitted run_summary).
//
// Ordering: events are processed in file order. State accumulates as we go;
// run_summary OVERRIDES the accumulated totals (it's authoritative).
func parseSessionJSONL(path string) (*executor.Result, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open session JSONL: %w", err)
	}
	defer func() { _ = f.Close() }()

	res := &executor.Result{
		ProviderData: map[string]any{},
	}
	rawEvents := []map[string]any{}

	// Per-step accumulators (used as fallback when run_summary is absent).
	var (
		sumInputTokens     int
		sumOutputTokens    int
		sumCacheRead       int
		sumCacheCreation   int
		sumCostUSD         float64
		numTurns           int
		numToolCalls       int
		toolCalls          = map[string]int{} // per-tool-name histogram (alongside numToolCalls)
		lastDoneOutput     string
		lastFinishReason   string
		gotRunSummary      bool
		gotErrorEvent      bool
		errorEventMessage  string
		motokoCommit       string
		motokoModel        string
		dp7RejectionsCount int
		systemMDState      string          // 'set'/'unset' from runtime_config_resolved (M-RIG-RELIABILITY)
		systemPrefixChars  int             // largest system_prefix_chars on provider_call_prepared (upstream main)
		resolvedProfile    string          // MOTOKO_CONFIG the run ACTUALLY loaded (M-EVAL-MEASUREMENT-CONTRACT M4)
		resolvedExtensions string          // extension ids actually LOADED — treatment-integrity evidence
		transcript         strings.Builder // compact tool-call/turn log (M-MOTOKO-OBS-TRANSCRIPT)

		// Step-0 context-window resolution telemetry (Motoko Mission Row 22a).
		// sawContextLimit separates observed 0 from an absent event on older builds.
		sawContextLimit    bool
		resolvedContextLim int
		contextLimitSource *ContextLimitSource

		// Context-compaction telemetry (M-AILANG-SEMANTIC-CONTEXT). Counts every
		// compaction event (structural elision, extension, exhausted) as a
		// leading indicator of convergence thrash.
		compactionCount     int
		compactionFirstStep int // 0 = none; first compaction event's step
		compactionMaxLevel  int // highest structural level seen (0 = none)
	)

	scanner := bufio.NewScanner(f)
	// motoko events can carry full file contents in tool results — bump the
	// buffer ceiling well above the default 64KB.
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		ev, raw, err := ParseSessionLine(line)
		if err != nil {
			// Skip non-JSON / malformed lines silently (preamble chatter etc.)
			continue
		}
		if raw != nil {
			rawEvents = append(rawEvents, raw)
		}

		switch ev.Type {
		case "session_start":
			if ev.SessionID != "" {
				res.SessionID = ev.SessionID
			}
			if ev.MotokoCommit != "" {
				motokoCommit = ev.MotokoCommit
			}
			if ev.Model != "" {
				motokoModel = ev.Model
			}
			// Motoko main (ABI 8.0) never emits runtime_config_resolved; its
			// launcher emits config_profile and loaded_extensions on the first
			// session_start event (followed by a v2-core session_start that
			// omits them). Preserve non-empty launcher values here;
			// runtime_config_resolved still overrides if present on older forks.
			if ev.ConfigProfile != "" && resolvedProfile == "" {
				resolvedProfile = ev.ConfigProfile
			}
			if ev.LoadedExtensions != nil && len(*ev.LoadedExtensions) > 0 && resolvedExtensions == "" {
				resolvedExtensions = strings.Join(*ev.LoadedExtensions, ",")
			}

		case "context_limit_resolved":
			sawContextLimit = true
			if ev.ContextLimit != nil {
				resolvedContextLim = *ev.ContextLimit
			}
			if ev.ContextLimitSource != nil {
				cp := *ev.ContextLimitSource
				contextLimitSource = &cp
			}

		case "thinking":
			numTurns++
			if ev.InputTokens != nil {
				sumInputTokens += *ev.InputTokens
			}
			if ev.OutputTokens != nil {
				sumOutputTokens += *ev.OutputTokens
			}
			if ev.CostUSD != nil {
				sumCostUSD += *ev.CostUSD
			}
			if ev.CacheReadInputTokens != nil {
				sumCacheRead += *ev.CacheReadInputTokens
			}
			if ev.CacheCreationInputTokens != nil {
				sumCacheCreation += *ev.CacheCreationInputTokens
			}
			lastFinishReason = ev.FinishReason

		case "native_tool_calls":
			numToolCalls += len(ev.NativeToolCalls)
			// Retain a compact, bounded summary of WHAT each tool call did
			// (tool name + truncated args — crucially the write path/content).
			// The parser previously counted tool calls but discarded their
			// content, which made it impossible to diagnose runs that made a
			// tool call yet left solution.ail as the placeholder. See
			// design_docs/motoko-harness-analysis-log.md (2026-06-17).
			for _, tc := range ev.NativeToolCalls {
				transcript.WriteString("tool_call: ")
				transcript.WriteString(summarizeToolCall(tc))
				transcript.WriteByte('\n')
				toolCalls[toolCallName(tc)]++
			}

		case "done":
			lastDoneOutput = ev.Output
			if ev.Output != "" {
				transcript.WriteString("done: ")
				transcript.WriteString(truncateForTranscript(ev.Output, 300))
				transcript.WriteByte('\n')
			}

		case "runtime_config_resolved":
			// End-to-end signal for the recurring "AILANG system prompt never
			// reached the model" bug (M-RIG-RELIABILITY). motoko reports
			// system_md as 'set' (a system-role prompt was delivered via
			// SYSTEM_MD) or 'unset' (it was not). Read from raw — it's a plain
			// string field on this event. The executor asserts on this after
			// parsing so ANY layer regression (default flag, env-forward,
			// path rejection) fails loudly instead of silently recurring.
			if raw != nil {
				if s, ok := raw["system_md"].(string); ok {
					systemMDState = s
				}
				// The profile the subject actually loaded. Banked and asserted
				// against the models.yml claim so a model silently running the
				// wrong profile is caught (M4).
				if s, ok := raw["profile"].(string); ok {
					resolvedProfile = s
				}
				// Which extensions were LIVE. A profile name is a request; this
				// is the outcome. An eval arm whose treatment IS an extension
				// needs the outcome, not the request.
				if s, ok := raw["extensions"].(string); ok {
					resolvedExtensions = s
				}
			}

		case "dp7_verifier_rejected":
			dp7RejectionsCount++

		case "compaction_structural", "compaction_extension", "compaction_exhausted":
			// M-AILANG-SEMANTIC-CONTEXT: every context-compaction event is a
			// thrash signal. compaction_structural carries a level; the other
			// two do not. Step is shared (may be absent on older streams).
			compactionCount++
			if compactionFirstStep == 0 && ev.Step != nil && *ev.Step > 0 {
				compactionFirstStep = *ev.Step
			}
			if ev.Level != nil && *ev.Level > compactionMaxLevel {
				compactionMaxLevel = *ev.Level
			}

		case "error":
			gotErrorEvent = true
			errorEventMessage = ev.Error
			if errorEventMessage == "" {
				// motoko emits {code, message, source} on error events; map raw
				if raw != nil {
					if msg, ok := raw["message"].(string); ok {
						errorEventMessage = msg
					}
				}
			}

		case "provider_call_prepared":
			// Upstream motoko main (DST core) never emits runtime_config_resolved.
			// It reports the pinned system prefix on every provider call instead,
			// which is the delivery evidence the guard falls back to.
			if raw != nil {
				if n, ok := raw["system_prefix_chars"].(float64); ok && int(n) > systemPrefixChars {
					systemPrefixChars = int(n)
				}
			}

		case "run_summary":
			gotRunSummary = true
			res.NumTurns = 0
			if ev.StepsExecuted != nil {
				res.NumTurns = *ev.StepsExecuted
			}
			if ev.Usage != nil {
				res.InputTokens = ev.Usage.InputTokens
				res.OutputTokens = ev.Usage.OutputTokens
				if ev.Usage.CacheReadInputTokens != nil {
					res.CacheReadInputTokens = *ev.Usage.CacheReadInputTokens
				}
				if ev.Usage.CacheCreationInputTokens != nil {
					res.CacheCreationInputTokens = *ev.Usage.CacheCreationInputTokens
				}
			}
			if ev.TotalCostUSD != nil {
				res.CostUSD = *ev.TotalCostUSD
			}
			if ev.DurationMS != nil {
				res.DurationMS = int(*ev.DurationMS)
			}
			res.Success = ev.FinishReason == "stop"
			if !res.Success {
				if ev.Error != "" {
					res.Error = ev.Error
				} else {
					res.Error = "motoko terminated with finish_reason=" + ev.FinishReason
				}
			}
			if motokoModel != "" {
				res.ProviderData["motoko_model"] = motokoModel
			}
			res.ProviderData["motoko_finish_reason"] = ev.FinishReason
			// M-EVAL-SWEET-SPOT: promote the finish_reason to the canonical
			// top-level field so the eval harness can categorize without
			// reaching into ProviderData.
			res.FinishReason = ev.FinishReason
			// M-EVAL-SWEET-SPOT-FOLLOWUP: when motoko stopped because its
			// cost cap fired, populate Result.CostKilledAt so the per-result
			// JSON's cost_killed_at field is non-zero (drives the new
			// budget_blocked sweet-spot bucket).
			if ev.FinishReason == "cost_exhausted" {
				res.CostKilledAt = res.CostUSD
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scanner: %w", err)
	}

	// End-to-end system-prompt delivery signal (M-RIG-RELIABILITY). The executor
	// asserts on this: if it wrote a SYSTEM_MD file (intended delivery) but this
	// is not "set", the AILANG teaching never reached the model — the recurring
	// bug. Empty means the session predates the runtime_config_resolved event
	// — OR motoko crashed at startup before emitting it (see the guard in
	// motoko.go, which uses motoko_run_summary_present below to tell the two
	// apart).
	res.ProviderData["system_md"] = systemMDState
	if systemPrefixChars > 0 {
		res.ProviderData["system_prefix_chars"] = systemPrefixChars
	}
	if resolvedProfile != "" {
		res.ProviderData["resolved_profile"] = resolvedProfile
	}
	if resolvedExtensions != "" {
		res.ProviderData["resolved_extensions"] = resolvedExtensions
	}
	if sawContextLimit {
		res.ProviderData["context_limit"] = resolvedContextLim
		res.ProviderData["context_limit_resolved"] = true
		if contextLimitSource != nil {
			if formatted := contextLimitSource.Format(); formatted != "" {
				res.ProviderData["context_limit_source"] = formatted
			}
			if contextLimitSource.Arm != "" {
				res.ProviderData["context_limit_arm"] = contextLimitSource.Arm
			}
			if contextLimitSource.Origin != "" {
				res.ProviderData["context_limit_origin"] = contextLimitSource.Origin
			}
			if contextLimitSource.ProfileMiss != "" {
				res.ProviderData["context_limit_profile_miss"] = contextLimitSource.ProfileMiss
			}
			if contextLimitSource.CatalogueMiss != "" {
				res.ProviderData["context_limit_catalogue_miss"] = contextLimitSource.CatalogueMiss
			}
			if contextLimitSource.Model != "" {
				res.ProviderData["context_limit_model"] = contextLimitSource.Model
			}
		}
	}
	res.ProviderData["motoko_run_summary_present"] = gotRunSummary

	// If run_summary is missing, fall back to summed totals + infer success
	// from the last thinking event's finish_reason. M-MOTOKO-EVAL-HARNESS-
	// HARDENING M3a (gap #2): pre-M1c the JSONL frequently truncated before
	// run_summary reached disk, but the run had completed successfully. The
	// parser was setting Success=false in that case, mis-attributing
	// successful runs as crashes. Now: prefer run_summary when present;
	// otherwise treat finish_reason="stop" on the last thinking event as
	// success (motoko emitted a clean stop, just lost the trailing summary).
	// finish_reason="error" or absent = treat as crash.
	if !gotRunSummary {
		res.InputTokens = sumInputTokens
		res.OutputTokens = sumOutputTokens
		res.CacheReadInputTokens = sumCacheRead
		res.CacheCreationInputTokens = sumCacheCreation
		res.CostUSD = sumCostUSD
		res.NumTurns = numTurns
		switch {
		case gotErrorEvent:
			res.Success = false
			res.Error = "motoko emitted error event without run_summary: " + errorEventMessage
		case lastFinishReason == "stop":
			res.Success = true
			res.ProviderData["motoko_finish_reason"] = lastFinishReason
			res.ProviderData["motoko_run_summary_missing"] = true
			res.FinishReason = lastFinishReason
		default:
			res.Success = false
			if lastFinishReason != "" {
				res.Error = "motoko terminated with finish_reason=" + lastFinishReason + " and no run_summary"
				res.FinishReason = lastFinishReason
			} else {
				res.Error = "motoko terminated without emitting run_summary (likely crash)"
			}
		}
	}

	// Always populated (regardless of run_summary presence).
	res.ToolCallCount = numToolCalls
	if len(toolCalls) > 0 {
		res.ToolCalls = toolCalls
	}
	res.CompactionCount = compactionCount
	res.CompactionFirstStep = compactionFirstStep
	res.CompactionMaxLevel = compactionMaxLevel
	res.Transcript = transcript.String()
	res.Output = lastDoneOutput
	if lastDoneOutput == "" && lastFinishReason != "" {
		res.Output = "(motoko terminated with finish_reason=" + lastFinishReason + ")"
	}

	// ProviderData round-trip — keep the full event stream + key motoko metadata
	// so consumers can extract anything we didn't explicitly map.
	res.ProviderData["motoko_events"] = rawEvents
	if motokoCommit != "" {
		res.ProviderData["motoko_commit"] = motokoCommit
	}
	if dp7RejectionsCount > 0 {
		res.ProviderData["dp7_rejections"] = dp7RejectionsCount
	}

	return res, nil
}
