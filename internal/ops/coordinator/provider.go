// Package coordinator provides task execution and orchestration for the AILANG daemon.
package coordinator

import (
	"context"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/executor"
)

// TaskType represents the category of a task
type TaskType string

const (
	TaskTypeBugFix   TaskType = "bug-fix"
	TaskTypeFeature  TaskType = "feature"
	TaskTypeDocs     TaskType = "docs"
	TaskTypeResearch TaskType = "research"
	TaskTypeRefactor TaskType = "refactor"
	TaskTypeTest     TaskType = "test"
	TaskTypeUnknown  TaskType = "unknown"
)

// Task represents a task to be executed
type Task struct {
	Inputs       []TaskInput
	ID           string
	Title        string
	Content      string
	Kind         string // "directive" or "question" - affects execution mode
	Priority     int
	MessageID    string
	ParentTaskID string // Parent task ID for hierarchy tracking (M-TASK-HIERARCHY)
	CreatedAt    time.Time
	// M-TRANSCRIPT: Feedback loop support
	Iteration int    // Current iteration (1 = first run, 2+ = re-run with feedback)
	SessionID string // Session ID for resume capability
}

// AnalyzedTask is a task with analysis metadata
type AnalyzedTask struct {
	Task        *Task
	Type        TaskType
	Keywords    []string
	Fingerprint uint64
	DuplicateOf string // ID of duplicate task, if any

	// Capability detection (migrated from internal/agent)
	Capabilities  []Capability `json:"capabilities,omitempty"`   // Detected capability requirements
	ImpactLevel   string       `json:"impact_level,omitempty"`   // "low", "medium", or "high"
	EstimatedCost float64      `json:"estimated_cost,omitempty"` // Pre-execution cost estimate in USD
}

// ExecuteOptions configures task execution
type ExecuteOptions struct {
	Timeout      time.Duration // Hard ceiling (max wall-clock time)
	IdleTimeout  time.Duration // Kill if no events for this long (v0.8.1+)
	DryRun       bool
	Workspace    string                // Working directory for the task
	Model        string                // Model to use (provider-specific)
	EventHandler executor.EventHandler // Optional handler for streaming events

	// Observatory context for trace linking (M-TASK-HIERARCHY)
	ObservatoryContext *ObservatoryContext

	// InvokeConfig for script execution (v0.6.4+)
	// Set when the agent has invoke.type: "script"
	InvokeConfig *InvokeConfig

	// AgentConfig for system prompt construction (v0.8.0+)
	// Used by providers to build the meta-prompt with agent-specific instructions.
	AgentConfig *AgentConfig

	// Effort level for Claude Code (low/medium/high). Empty = Claude's default.
	Effort string

	// PluginDirs for Claude Code (M-CLOUD-PLUGIN-SKILLS, v0.9.1).
	// Paths to plugin directories passed as --plugin-dir flags.
	PluginDirs []string

	// Plugins for per-agent third-party plugin installation (M-CLOUD-PLUGIN-SKILLS, v0.9.1).
	Plugins *PluginsConfig

	// RetryBaseDelay is the base delay for ExecuteWithRetry's exponential backoff
	// (M-COORDINATOR-TEST-PARALLELISM). Set explicitly by DefaultExecuteOptions;
	// there is deliberately no zero-value fallback (FIX 2).
	RetryBaseDelay time.Duration

	// Wait is the cancellable backoff wait seam used by ExecuteWithRetry
	// (M-COORDINATOR-TEST-PARALLELISM). It must return ctx.Err() when the
	// context is cancelled mid-wait so backoff stays cancellable in production
	// (defaultWait). Set explicitly by DefaultExecuteOptions.
	Wait func(ctx context.Context, d time.Duration) error
}

// defaultWait is the production-default backoff wait: it sleeps for d but
// returns ctx.Err() as soon as the context is cancelled, so a cancelled
// context is noticed immediately rather than after the full delay. This
// preserves the pre-injection cancellable semantics of the original
// `select { case <-time.After(delay): case <-ctx.Done(): }` (M-COORDINATOR-
// TEST-PARALLELISM, FIX 1).
func defaultWait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ObservatoryContext holds context for linking traces to coordinator entities.
// This enables the unified hierarchy: CHAIN → STAGE → TASK → SPANS in Observatory.
type ObservatoryContext struct {
	TaskID       string // Coordinator task ID
	AgentID      string // Agent handling the task (e.g., "design-doc-creator")
	AssignmentID string // Observatory agent_assignment ID (aa_xxx)
	WorkspaceID  string // Observatory workspace ID (ws_xxx)

	// Chain context for unified hierarchy tracking (M-CHAINS-SIMPLIFY)
	ChainID   string // Execution chain ID (UUID)
	StageID   string // Chain stage ID (UUID)
	MessageID string // Source message ID that triggered this chain
}

// DefaultExecuteOptions returns sensible defaults
func DefaultExecuteOptions() *ExecuteOptions {
	return &ExecuteOptions{
		Timeout:        5 * time.Minute,
		DryRun:         false,
		RetryBaseDelay: time.Second,
		Wait:           defaultWait,
	}
}

// ExecuteResult contains the result of task execution
type ExecuteResult struct {
	Success  bool
	Output   string
	Error    string
	Provider string
	Duration time.Duration
	Cost     float64
	// CostProvenance says whether Cost was actually billed — "metered",
	// "list-price-equivalent" (subscription lane), "free-local", or "" for
	// unclassified. Carried through to the chain stage so cost rollups can
	// keep notional and real dollars apart.
	CostProvenance string
	TokensUsed     int // Total tokens (InputTokens + OutputTokens)
	// Detailed token breakdown
	InputTokens  int
	OutputTokens int
	// Execution detail
	NumTurns      int
	ToolCallCount int
	// Files affected
	FilesCreated  []string
	FilesModified []string
	// Session continuity (for agent-to-agent handoffs)
	SessionID string // Claude Code --resume ID or Gemini CLI --conversation-id

	// CapSignal is set when the run stopped on a cap (executor.CapSignal): the
	// task ends escalated/cap_reached, not failed (M-COUNTING-HOUSE-DISCIPLINE M8).
	CapSignal string

	// GCS path prefix for raw artifacts (e.g. "tasks/{taskID}").
	// Set when the job ran with an artifact bucket mounted at /artifacts.
	ArtifactGCSPath string
}

// Provider executes tasks using a specific AI backend.
// There are two types of providers:
//   - Executor-based (Claude Code, Gemini CLI): For agentic coding tasks
//   - API-based (Gemini API, Claude API): For simple text generation
type Provider interface {
	// Name returns the provider identifier (e.g., "claude", "gemini", "gemini-api")
	Name() string

	// CanHandle returns true if this provider can handle the given task type
	CanHandle(task *AnalyzedTask) bool

	// Execute runs a task and returns the result
	Execute(ctx context.Context, task *AnalyzedTask, opts *ExecuteOptions) (*ExecuteResult, error)
}
