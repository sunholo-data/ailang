package pubsub

import (
	"strings"

	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
)

// DefaultTopicPrefix is the default prefix for all AILANG Pub/Sub topics.
const DefaultTopicPrefix = config.DefaultTopicPrefix

// TopicPrefixFromEnv resolves the topic prefix: AILANG_TOPIC_PREFIX (set by
// terraform per environment: ailang / ailang-dev) or DefaultTopicPrefix.
// The one place that reads the variable; eight call sites used to repeat
// the two-line fallback (M-V1-SIMPLIFY-S3 M5).
func TopicPrefixFromEnv() string {
	return config.TopicPrefix()
}

// Topic base names. The full topic name is "{prefix}-{base}".
const (
	TopicMessages    = "messages"    // New message notifications (attribute-routed by inbox)
	TopicTasks       = "tasks"       // Task dispatch to Cloud Run Jobs
	TopicCompletions = "completions" // Task completion notifications
	TopicEvents      = "events"      // Real-time dashboard/laptop event streaming
	TopicDeadLetter  = "dead-letter" // Failed message sink
	TopicCascade     = "cascade"     // Authoritative package cascade triggers (M-PKG-AUTONOMOUS-CASCADE-SAFE M2)
	TopicApprovals   = "approvals"   // Secret-approval push requests → ntfy (M-SECRET-REMOTE-APPROVAL-WIRING)
)

// SourceCascade is the value for the "source" message attribute on
// cascade-topic publishes. Agents check this against the message they
// receive to decide whether to act on a bump request.
const SourceCascade = "cascade"

// Subscription base names. The full name is "{prefix}-{base}".
const (
	SubMessagesCoordinator = "messages-coordinator" // Cloud Run coordinator
	SubMessagesLaptop      = "messages-laptop"      // Developer laptop (pull)
	// SubTasksExecutor names an audit-trail subscription that NOTHING SUBSCRIBES
	// TO. Its old comment said "Eventarc → Cloud Run Job", an architecture that
	// was rejected: the coordinator calls the Cloud Run Jobs API directly and
	// publishes to the tasks topic only as an audit record (see
	// daemon_tasks_exec.go and the commented-out trigger in multivac's
	// eventarc.tf). This constant is referenced nowhere else — a non-zero
	// backlog on that subscription is the steady state, not a stuck consumer.
	SubTasksExecutor          = "tasks-executor"
	SubCompletionsCoordinator = "completions-coordinator" // Coordinator receives results
	SubEventsDashboard        = "events-dashboard"        // Dashboard server
	SubEventsLaptop           = "events-laptop"           // Laptop real-time updates
)

// MessageNotification is published to the messages topic.
// Intentionally minimal — full message content lives in Firestore.
type MessageNotification struct {
	MessageID string `json:"message_id"`
}

// TaskDispatch is published to the tasks topic to trigger a Cloud Run Job.
type TaskDispatch struct {
	TaskID  string `json:"task_id"`
	AgentID string `json:"agent_id"`
}

// TaskCompletion is published to the completions topic when a job finishes.
type TaskCompletion struct {
	TaskID     string `json:"task_id"`
	AgentID    string `json:"agent_id"`
	Status     string `json:"status"`                // "completed" or "failed"
	BranchName string `json:"branch_name,omitempty"` // Git branch with changes
	ErrorMsg   string `json:"error_msg,omitempty"`

	// Changed files discovered via git diff after execution.
	// Used by external clients (portal, sidecar) to know which files were created/modified.
	ChangedFiles []string `json:"changed_files,omitempty"`

	// ModelUsed / ChainLinkIndex record WHICH link of the model chain actually
	// produced this result (M-COORDINATOR-EXECUTION-TRUST M3). Without them a
	// retry is unattributable and the banked model field is a guess — which
	// also makes per-task cost attribution wrong for exactly the runs that
	// changed lane.
	ModelUsed      string `json:"model_used,omitempty"`
	ChainLinkIndex int    `json:"chain_link_index,omitempty"`

	// Executor metrics (populated when using full executor infrastructure)
	SessionID     string  `json:"session_id,omitempty"`
	NumTurns      int     `json:"num_turns,omitempty"`
	ToolCallCount int     `json:"tool_call_count,omitempty"`
	InputTokens   int     `json:"input_tokens,omitempty"`
	OutputTokens  int     `json:"output_tokens,omitempty"`
	CostUSD       float64 `json:"cost_usd,omitempty"`
	DurationMS    int     `json:"duration_ms,omitempty"`

	// Cache token breakdown (omitted from InputTokens total — additive cost context)
	CacheReadTokens     int `json:"cache_read_tokens,omitempty"`
	CacheCreationTokens int `json:"cache_creation_tokens,omitempty"`

	// Summary is the agent's OWN account of what it did, in its own words.
	//
	// Without it a `no_changes` or `failed` completion says only that nothing
	// happened, and the reason — which the agent stated plainly — lives in a GCS
	// transcript nobody reads. Measured 2026-09-14: sprint-executor ran, spent
	// 33,737 input tokens, produced 1,015 tokens of output ending
	//
	//	Execution is blocked by the mandatory sprint-executor gate:
	//	.ailang/state/sprints/sprint_M-OPENROUTER-EU-ROUTING.json is missing.
	//
	// and the completion that reached the message plane carried an empty
	// error_msg, changed_files:null, and nothing else. An agent that declines to
	// act for a GOOD reason is indistinguishable from one that silently did
	// nothing, and that is the single worst outcome for trusting a pipeline.
	//
	// Bounded, because this rides on every completion: the tail, since an
	// agent's conclusion is at the end.
	Summary string `json:"summary,omitempty"`

	// GCS path prefix for raw artifacts: transcript.txt, session.jsonl, metrics.json
	// Format: "tasks/{taskID}" (relative to the per-environment artifact bucket)
	ArtifactGCSPath string `json:"artifact_gcs_path,omitempty"`

	// Approval evidence, produced by the executor because it is the only
	// component with a git tree — the cloud coordinator has no clone and cannot
	// run `git diff` at any price (M-COMPLETION-PATH-PARITY M3).
	//
	// The diff is bounded by two IMMUTABLE commit SHAs rather than by a branch
	// name: a branch can move or be deleted between delivery attempts, so a
	// branch-bounded diff could render differently on a replay of the same
	// completion.
	BaseCommit string `json:"base_commit,omitempty"`
	HeadCommit string `json:"head_commit,omitempty"`
	DiffStat   string `json:"diff_stat,omitempty"`
	// Diff is capped by the executor; a patch large enough to breach the Pub/Sub
	// message limit would fail the whole completion, losing the run's status in
	// order to make its approval card prettier.
	Diff string `json:"diff,omitempty"`

	// Intents are the write intents the job filed and decided itself (opening
	// the PR, enabling auto-merge), for the coordinator to add to the task's
	// finalisation ledger (M-COUNTING-HOUSE-DISCIPLINE M4). The job has no
	// ledger of its own, so this is how its outward effects reach the one
	// record. Optional in both directions: an older coordinator ignores the
	// field, and an older job sends none.
	Intents []WriteIntentRecord `json:"intents,omitempty"`

	// CapSignal is set when the run stopped on a cap (length, step_exhausted,
	// cost_killed, token_cap: executor.CapSignal), and HandoffNotes carries the
	// notes a resumed final turn wrote, on harnesses that can resume
	// (M-COUNTING-HOUSE-DISCIPLINE M8). The job still sends Status "failed" for
	// such a run, so an older coordinator records exactly what it did before;
	// a newer one ends the task escalated/cap_reached instead.
	CapSignal    string `json:"cap_signal,omitempty"`
	HandoffNotes string `json:"handoff_notes,omitempty"`
	// HeaderVersion is the shift-facts header version the agent ran under
	// (M-COUNTING-HOUSE-DISCIPLINE M9). Absent = no header (a job that
	// predates it, or a run with no agent).
	HeaderVersion string `json:"header_version,omitempty"`
}

// WriteIntentRecord is one decided write intent: what was asked, what the
// policy said, and what happened. Reason is a code from the policy module's
// closed set, or "" on success.
type WriteIntentRecord struct {
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	Target  string `json:"target,omitempty"`
	Verdict string `json:"verdict"`
	Reason  string `json:"reason,omitempty"`
	Rule    string `json:"rule,omitempty"`
	Outcome string `json:"outcome,omitempty"`
	At      string `json:"at"` // RFC3339
	// Await and AwaitUntil (RFC3339): what the effect waits on after it ran,
	// and the deadline (M-COUNTING-HOUSE-DISCIPLINE M10).
	Await      string `json:"await,omitempty"`
	AwaitUntil string `json:"await_until,omitempty"`
}

// MessageAttributes carries routing metadata as Pub/Sub message attributes.
// Used for subscription filtering (e.g., filter by inbox or workspace).
type MessageAttributes struct {
	Inbox       string // Target agent inbox (e.g., "design-doc-creator")
	Workspace   string // Project workspace (e.g., "sunholo-data/ailang")
	FromAgent   string // Sender agent ID (e.g., "user", "sprint-planner")
	Category    string // Message category (e.g., "bug", "feature", "general")
	MessageType string // Message type (e.g., "request", "notification")

	// Source identifies which Pub/Sub topic the message arrived on.
	// (M-PKG-AUTONOMOUS-CASCADE-SAFE M1) Used by the agent to distinguish
	// authoritative cascade-driven bumps ("cascade") from public-routed
	// feedback ("messages" or empty). Set by the publisher; the receiving
	// adapter copies it through to Message.Source for downstream guards.
	Source string

	// Requires lists worker tags this message must be routed to a worker
	// advertising (M-COORD-MULTI-HOST-WORKERS, v0.22.0). Encoded as a
	// comma-separated string in the Pub/Sub `requires` attribute. Empty =
	// no constraint (any worker subscribed to the inbox may claim).
	// Examples: "ollama:gemma4-26b-ailang", "gpu:m4-max,local-models".
	Requires []string
}

// ToMap converts attributes to map[string]string for Pub/Sub message publishing.
// Only non-empty values are included.
func (a MessageAttributes) ToMap() map[string]string {
	m := make(map[string]string, 6)
	if a.Inbox != "" {
		m["inbox"] = a.Inbox
	}
	if a.Workspace != "" {
		m["workspace"] = a.Workspace
	}
	if a.FromAgent != "" {
		m["from_agent"] = a.FromAgent
	}
	if a.Category != "" {
		m["category"] = a.Category
	}
	if a.MessageType != "" {
		m["message_type"] = a.MessageType
	}
	if a.Source != "" {
		m["source"] = a.Source
	}
	// M-COORD-MULTI-HOST-WORKERS (v0.22.0): encode worker tag requirements
	// as comma-separated `requires` attribute. Empty values dropped to keep
	// the on-the-wire encoding clean.
	if reqs := nonEmptyTags(a.Requires); len(reqs) > 0 {
		m["requires"] = strings.Join(reqs, ",")
	}
	return m
}

// AttributesFromMap creates MessageAttributes from a Pub/Sub message attributes map.
func AttributesFromMap(m map[string]string) MessageAttributes {
	attrs := MessageAttributes{
		Inbox:       m["inbox"],
		Workspace:   m["workspace"],
		FromAgent:   m["from_agent"],
		Category:    m["category"],
		MessageType: m["message_type"],
		Source:      m["source"],
	}
	// M-COORD-MULTI-HOST-WORKERS (v0.22.0): parse comma-separated `requires`
	// attribute back into the structured field, trimming whitespace and
	// dropping empty entries.
	if raw := strings.TrimSpace(m["requires"]); raw != "" {
		for _, p := range strings.Split(raw, ",") {
			if t := strings.TrimSpace(p); t != "" {
				attrs.Requires = append(attrs.Requires, t)
			}
		}
	}
	return attrs
}

// nonEmptyTags filters out empty strings while preserving order.
func nonEmptyTags(xs []string) []string {
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}
