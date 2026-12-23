package coordinator

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/feedbackgate"
	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/observatory"
	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
	"github.com/sunholo-data/ailang/internal/ops/opskit/telemetry"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
	"github.com/sunholo-data/ailang/pkg/statedir"
	traceAttribute "go.opentelemetry.io/otel/attribute"
)

// DefaultMaxWorktrees is the default per-agent local worktree slot cap when
// neither --max-worktrees nor coordinator.max_worktrees in config.yaml is set.
const DefaultMaxWorktrees = 3

// DefaultCloudDispatchBatch is the default number of pending tasks fetched per
// cloud dispatch tick when coordinator.cloud_dispatch_batch is not set.
const DefaultCloudDispatchBatch = 5

// Config holds daemon configuration
type Config struct {
	PollInterval         time.Duration // How often to check for new messages
	MaxWorktrees         int           // Maximum concurrent worktrees
	MaxWorktreesFromFlag bool          // True when --max-worktrees was explicitly set on CLI
	LogFile              string        // Path to log file
	PIDFile              string        // Path to PID file
	StateDir             string        // Directory for state files
	ApprovalPollInterval time.Duration // How often to poll GitHub for approval labels (M-COORD-GITHUB-AUTO-ROUTING)
	DevMode              bool          // Skip stale detector + approval watcher, increase poll interval
}

// ResolveMaxWorktrees resolves the effective local worktree limit and its
// provenance ("flag", "yaml", or "default") with precedence:
// --max-worktrees flag > coordinator.max_worktrees YAML > DefaultMaxWorktrees.
func ResolveMaxWorktrees(cfg *Config, coordCfg *CoordinatorConfig) (int, string) {
	if cfg != nil && cfg.MaxWorktreesFromFlag && cfg.MaxWorktrees > 0 {
		return cfg.MaxWorktrees, "flag"
	}
	if coordCfg != nil && coordCfg.MaxWorktrees > 0 {
		return coordCfg.MaxWorktrees, "yaml"
	}
	if cfg != nil && cfg.MaxWorktrees > 0 && cfg.MaxWorktrees != DefaultMaxWorktrees {
		return cfg.MaxWorktrees, "flag"
	}
	return DefaultMaxWorktrees, "default"
}

// DefaultConfig returns sensible defaults. StateDir comes from statedir.Dir()
// so AILANG_STATE_DIR is honoured; when neither it nor HOME resolves the
// state paths are left EMPTY and NewDaemon refuses to start, rather than
// creating a relative .ailang/state beside the process.
func DefaultConfig() *Config {
	homeDir, _ := os.UserHomeDir()
	logsDir := filepath.Join(homeDir, ".ailang", "logs")
	stateDir, err := statedir.Dir()
	if err != nil {
		return &Config{
			PollInterval: 30 * time.Second,
			MaxWorktrees: DefaultMaxWorktrees,
			LogFile:      filepath.Join(logsDir, "coordinator.log"),
		}
	}

	return &Config{
		PollInterval: 30 * time.Second,
		MaxWorktrees: DefaultMaxWorktrees,
		LogFile:      filepath.Join(logsDir, "coordinator.log"),
		PIDFile:      filepath.Join(stateDir, "coordinator.pid"),
		StateDir:     stateDir,
	}
}

// Status represents the daemon's current state
type Status struct {
	Running   bool      `json:"running"`
	PID       int       `json:"pid,omitempty"`
	StartedAt time.Time `json:"started_at,omitempty"`
	Uptime    string    `json:"uptime,omitempty"`
	TasksRun  int       `json:"tasks_run"`
	// Extended stats from database
	PendingTasks     int     `json:"pending_tasks,omitempty"`
	RunningTasks     int     `json:"running_tasks,omitempty"`
	PendingApprovals int     `json:"pending_approvals,omitempty"` // Tasks awaiting human approval
	FailedTasks      int     `json:"failed_tasks,omitempty"`
	TotalCost        float64 `json:"total_cost,omitempty"`
	TotalTokens      int     `json:"total_tokens,omitempty"`
}

// taskExecutor is the narrow seam executeTask needs. The single production
// implementor is *TaskExecutor (assigned in daemon_tasks_init.go).
type taskExecutor interface {
	ExecuteWithRetry(ctx context.Context, task *AnalyzedTask, opts *ExecuteOptions, maxRetries int) (*ExecuteResult, error)
}

// Daemon is the coordinator daemon
type Daemon struct {
	config    *Config
	logger    *log.Logger
	logFile   *os.File // Underlying log file handle (for cleanup on Windows)
	ctx       context.Context
	cancel    context.CancelFunc
	startedAt time.Time
	tasksRun  int

	// lastPackageAgentRefresh throttles the registry-index re-read that
	// derives inbox agents for newly published packages (M-PKG-QUALITY-LADDER M6).
	lastPackageAgentRefresh time.Time

	// lastLandedCardSweep throttles the PR -> card sweep (daemon_landed_cards.go).
	lastLandedCardSweep time.Time
	// lastShadowMergedSweep throttles the shadow PR-settled sweep (shadow_merged.go).
	lastShadowMergedSweep time.Time
	// lastShadowReportCheck throttles the weekly shadow report check (shadow_weekly.go).
	lastShadowReportCheck time.Time
	// lastLadderSync throttles the ladder tick (intent_ladder_daemon.go).
	lastLadderSync time.Time

	// approvalDedup suppresses duplicate Pub/Sub push deliveries of secret
	// approvals (at-least-once). Lazily initialised on first push.
	approvalDedup     *approvalDedup
	approvalDedupOnce sync.Once

	// Task processing components
	msgStore         messaging.MessageStore
	msgAdapter       *InboxMessageAdapter            // Legacy: single adapter (for backwards compat)
	inboxAdapters    map[string]*InboxMessageAdapter // Key: inbox name
	worktreeManagers map[string]*WorktreeManager     // Key: agent ID
	analyzer         *TaskAnalyzer
	worktreeMgr      *WorktreeManager // Legacy: default worktree manager
	taskStore        Store
	executor         taskExecutor

	// Agent configuration
	agentRegistry *AgentRegistry
	coordConfig   *CoordinatorConfig

	// Approval workflow
	approvalCheckpoint *ApprovalCheckpoint

	// GitHub-driven approval workflow (M-COORD-GITHUB-AUTO-ROUTING)
	githubPoster    *GitHubPoster
	approvalWatcher *ApprovalWatcher
	taskChain       *TaskChain

	// Auto-triage router (M-MSG-TRIAGE-ROUTER). Opt-in via coordinator.triage.
	triageRouter *TriageRouter

	// Feedback cost & abuse gate (M-FEEDBACK-TRIAGE-GATE). Opt-in via
	// coordinator.feedback_gate. Distinct from the triage router above — this
	// gates the CLOUD dispatch path (pollAndProcessTasksCloud), not local
	// intake promotion. Nil decider or nil/disabled config => pass-through.
	feedbackGate    feedbackGateDecider
	feedbackGateCfg *FeedbackGateConfig

	// Feedback-gate injected dependencies, constructed in the CLI entry point
	// (cloud mode only) and attached onto feedbackGateCfg by initTaskProcessing.
	// Nil in local mode / when no key is present — the gate stages degrade to
	// no-ops (rules-only), matching the pre-adapter behavior. Kept separate from
	// feedbackGateCfg so the CLI can hand them in without importing firestore
	// into the coordinator package. (M-FEEDBACK-GATE-CLOUD-ADAPTER)
	feedbackGateCooldown   feedbackgate.CooldownStore
	feedbackGateClassifier *feedbackgate.Classifier

	// Event broadcasting for real-time updates
	eventBroadcaster EventBroadcaster

	// Resource tracking for running tasks
	resourceRegistry *ResourceTrackerRegistry

	// History tracking
	instanceID string

	// Observatory integration for trace linking (M-TASK-HIERARCHY)
	observatorySync *ObservatorySync

	// Observatory backend for chain operations (M-CHAINS-SIMPLIFY)
	obsBackend observatory.Backend

	// Pub/Sub cloud mode (M-PUBSUB)
	pubsubClient    *pubsub.Client
	pubsubPublisher *pubsub.Publisher

	// Cloud mode adapters (M-CLOUD-E2E / M-CLOUD-PUSH):
	// In push mode, HTTP handlers call HandleNotification/HandleCompletion directly.
	// In pull mode, Start() runs background goroutines.
	cloudInboxAdapter *PubSubInboxAdapter
	completionHandler *CompletionHandler

	// Cloud dispatcher for triggering remote task execution (M-CLOUD-DISPATCH)
	cloudDispatcher CloudDispatcher

	// M-COORD-MULTI-HOST-WORKERS (v0.22.0): heartbeat machinery.
	// Optional — nil heartbeatStore means no heartbeats are emitted (legacy
	// single-host setups). When wired, the daemon advertises its presence
	// every heartbeatInterval (default 60s) so `workers list` can see it.
	heartbeatStore    HeartbeatStore
	heartbeatWriter   *HeartbeatWriter
	heartbeatInterval time.Duration
}

// SetHeartbeatStore installs the worker-heartbeat backend. Call between
// NewDaemon() and Start() (M-COORD-MULTI-HOST-WORKERS, v0.22.0). Default
// interval is 60s; override via SetHeartbeatInterval.
func (d *Daemon) SetHeartbeatStore(store HeartbeatStore) {
	d.heartbeatStore = store
}

// SetHeartbeatInterval overrides the default 60s heartbeat write cadence.
// Tests use shorter intervals; production should keep the default.
func (d *Daemon) SetHeartbeatInterval(interval time.Duration) {
	d.heartbeatInterval = interval
}

// SetStores pre-sets the task store, messaging store, and observatory backend.
// When set, initTaskProcessing() will use these instead of opening local SQLite databases.
// Call this after NewDaemon() but before Start() to use cloud backends.
func (d *Daemon) SetStores(taskStore Store, msgStore messaging.MessageStore, obsBackend observatory.Backend) {
	d.taskStore = taskStore
	d.msgStore = msgStore
	d.obsBackend = obsBackend
}

// SetCloudDispatcher sets the cloud task dispatcher.
// Call this after NewDaemon() but before Start() to enable Cloud Run Job dispatch.
// The dispatcher is created in the CLI entry point to avoid circular imports.
func (d *Daemon) SetCloudDispatcher(dispatcher CloudDispatcher) {
	d.cloudDispatcher = dispatcher
}

// SetFeedbackGateDeps installs the Firestore-backed cooldown store and the real
// classifier for the feedback gate (M-FEEDBACK-GATE-CLOUD-ADAPTER). These are
// constructed in the CLI entry point (cloud mode only) to keep the coordinator
// package free of a firestore/anthropic import. initTaskProcessing attaches
// them onto the gate config the decider reads, but ONLY when the gate is
// enabled. In local mode (or when no ANTHROPIC_API_KEY is present) the stages
// stay nil and the gate runs rules-only, exactly as before this adapter.
// Call after NewDaemon(), before Start().
func (d *Daemon) SetFeedbackGateDeps(cooldown feedbackgate.CooldownStore, classifier *feedbackgate.Classifier) {
	d.feedbackGateCooldown = cooldown
	d.feedbackGateClassifier = classifier
}

// NewDaemon creates a new daemon instance
func NewDaemon(config *Config) (*Daemon, error) {
	if config == nil {
		config = DefaultConfig()
	}
	if config.StateDir == "" {
		return nil, fmt.Errorf("coordinator: no state directory: set %s (or HOME)", statedir.EnvVar)
	}

	// Ensure directories exist
	if err := os.MkdirAll(filepath.Dir(config.LogFile), 0755); err != nil {
		return nil, fmt.Errorf("failed to create log directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(config.PIDFile), 0755); err != nil {
		return nil, fmt.Errorf("failed to create state directory: %w", err)
	}

	// Open log file
	logFile, err := os.OpenFile(config.LogFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open log file: %w", err)
	}

	// The coordinator mode must agree with the storage plane before anything
	// else starts: COORDINATOR_MODE=cloud with a SQLite coordinator or
	// messaging store used to open the wrong database and publish to
	// Pub/Sub about it (M-V1-SIMPLIFY-S3 M3).
	if err := validateCoordinatorMode(); err != nil {
		_ = logFile.Close()
		return nil, err
	}

	// M-CLOUD-DISPATCH: In cloud mode, log to both file and stderr.
	// Cloud Run only ingests stdout/stderr into Cloud Logging.
	var writer io.Writer = logFile
	if IsCloudMode() {
		writer = io.MultiWriter(logFile, os.Stderr)
	}
	logger := log.New(writer, "[coordinator] ", log.LstdFlags|log.Lshortfile)

	ctx, cancel := context.WithCancel(context.Background())

	return &Daemon{
		config:           config,
		logger:           logger,
		logFile:          logFile,
		ctx:              ctx,
		cancel:           cancel,
		resourceRegistry: NewResourceTrackerRegistry(),
	}, nil
}

// Start starts the daemon
func (d *Daemon) Start() error {
	// Check if already running
	if status, _ := d.Status(); status.Running {
		return fmt.Errorf("daemon already running with PID %d", status.PID)
	}

	// Write PID file
	if err := d.writePIDFile(); err != nil {
		return fmt.Errorf("failed to write PID file: %w", err)
	}

	d.startedAt = time.Now()
	d.logger.Printf("Daemon starting (PID: %d)", os.Getpid())

	// M-COORD-MULTI-HOST-WORKERS (v0.22.0): start heartbeat writer if a store
	// is configured. Without a store, this is a no-op (legacy single-host).
	d.startHeartbeat()

	// Set up signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-sigChan
		d.logger.Printf("Received signal: %v, shutting down...", sig)
		d.cancel()
	}()

	// Run main loop
	return d.Run()
}

// startHeartbeat launches the worker-heartbeat writer if a HeartbeatStore is
// configured (M-COORD-MULTI-HOST-WORKERS, v0.22.0). Tags + host_id are read
// LAZILY at each Snapshot() — the agent registry may be empty when this
// runs (Start calls us BEFORE Run populates the registry), so we re-read on
// every tick. First non-empty WorkerHostID / WorkerTags across agents wins.
func (d *Daemon) startHeartbeat() {
	if d.heartbeatStore == nil {
		return
	}
	interval := d.heartbeatInterval
	if interval == 0 {
		interval = 60 * time.Second
	}
	source := &daemonHeartbeatSource{daemon: d}
	d.heartbeatWriter = NewHeartbeatWriter(d.heartbeatStore, source, interval, d.logger)
	d.heartbeatWriter.Start(d.ctx)
	d.logger.Printf("Heartbeat writer started: interval=%s (tags resolved lazily from agent registry)", interval)
}

// daemonHeartbeatSource adapts a Daemon to the HeartbeatSource interface.
// Snapshot is called per-tick by the writer, so it re-reads the agent
// registry each time — important because the registry is populated AFTER
// startHeartbeat() runs (during Run's init phase).
type daemonHeartbeatSource struct {
	daemon *Daemon
}

func (s *daemonHeartbeatSource) Snapshot() WorkerHeartbeat {
	var hostID string
	var tags []string
	if s.daemon.agentRegistry != nil {
		for _, a := range s.daemon.agentRegistry.ListAgents() {
			if hostID == "" && a.WorkerHostID != "" {
				hostID = a.WorkerHostID
			}
			if len(tags) == 0 && len(a.WorkerTags) > 0 {
				tags = append([]string{}, a.WorkerTags...)
			}
			if hostID != "" && len(tags) > 0 {
				break
			}
		}
	}
	hostID = ResolveHostID(hostID)
	uptime := time.Since(s.daemon.startedAt).Seconds()
	return WorkerHeartbeat{
		HostID:      hostID,
		Tags:        tags,
		ActiveTasks: 0, // active task tracking is a follow-up — see Future Work in design doc
		LastSeen:    time.Now(),
		Version:     "v0.22.0",
		UptimeSecs:  int64(uptime),
		Type:        "bare-metal",
	}
}

// Run is the main daemon loop
func (d *Daemon) Run() error {
	// M-CLOUD-WEBHOOK: In cloud mode, use a longer poll interval (safety net only).
	// Primary work arrives via push handlers and webhooks, not polling.
	pollInterval := d.config.PollInterval
	if IsCloudMode() {
		pollInterval = 5 * time.Minute
	}
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	// Initialize task processing components.
	//
	// M-MESSAGE-PLANE-FAIL-LOUD M1 (decision D1, ratified 2026-08-26): FATAL.
	//
	// This used to log one Warning and continue in "standby mode (no message
	// processing)". Standby is indistinguishable from idle from outside the
	// process: `coordinator status` says running, /health answers, and the log
	// prints "Checking for new tasks..." on every tick forever. Nothing ever
	// restates the warning.
	//
	// Measured on the rig 2026-08-26: 20 standby startups against 11 healthy,
	// first on 2026-05-25 — three months of a registered, tagged, alive worker
	// claiming nothing. The trigger is that initTaskProcessing builds a default
	// worktree manager with an empty repo path, which resolves the git root from
	// CWD; launchd's WorkingDirectory was $HOME. So the SAME BINARY was healthy
	// launched from a terminal in the repo and inert under launchd — which is how
	// a manual end-to-end verification passed while production processed nothing.
	//
	// Returning the error exits non-zero (Start returns it, and the CLI
	// propagates). launchd's KeepAlive.SuccessfulExit=false restarts, and
	// ThrottleInterval=10 bounds the loop, so a misconfigured daemon crash-loops
	// visibly instead of idling silently. Per CLAUDE.md Critical Principle 2, a
	// fallback that changes whether work happens at all is not a fallback.
	if err := d.initTaskProcessing(); err != nil {
		d.logger.Printf("FATAL: cannot initialize task processing: %v", err)
		// initTaskProcessing opens the task store BEFORE the step that usually
		// fails here, so bailing out leaks the SQLite handle. The process is
		// about to exit either way, but an unreleased file handle is not
		// harmless everywhere: on Windows an open file cannot be deleted, so the
		// leak surfaces as a cleanup failure rather than a leak (caught by
		// test-windows, 2026-08-26). Release it on the way out.
		if closer, ok := d.taskStore.(interface{ Close() error }); ok && closer != nil {
			if cerr := closer.Close(); cerr != nil {
				d.logger.Printf("also failed to close task store: %v", cerr)
			}
		}
		return fmt.Errorf("cannot initialize task processing (daemon would be reachable but process no messages): %w", err)
	}
	d.logger.Println("Daemon running, polling for tasks...")

	// Start HTTP health server if PORT env var is set (Cloud Run convention)
	if port := config.Port(); port != "" {
		go d.startHealthServer(port)
	}

	// Initialize event broadcaster for real-time streaming
	// cloud mode uses Pub/Sub, local (default) uses HTTP
	if err := d.initEventBroadcaster(); err != nil {
		d.logger.Printf("Warning: Event broadcaster not available: %v", err)
		d.logger.Println("Task streaming disabled - events will be logged only")
	} else {
		d.logger.Println("Event broadcaster initialized")
	}

	// M-CLOUD-PUSH: Create completion handler in cloud mode.
	// In push mode, the HTTP handler at /pubsub/completions calls HandleCompletion directly.
	// In pull mode (fallback), Start() would run a background goroutine.
	if d.cloudInboxAdapter != nil && d.pubsubClient != nil && d.taskStore != nil {
		subscriber := pubsub.NewSubscriber(d.pubsubClient)
		d.completionHandler = NewCompletionHandler(subscriber, d.taskStore, d.msgStore, d.agentRegistry, d.logger)
		// Without the observatory backend a cloud completion can set a status and
		// nothing else — no chain, no stage, no metrics. That was the state of
		// production: every chain "active", every stage frozen at "pending"
		// (M-COMPLETION-PATH-PARITY M1).
		d.completionHandler.SetFinalizationDeps(d.obsBackend, d.instanceID)
		d.logger.Println("Cloud mode: completion handler ready (push delivery via /pubsub/completions)")
	}

	// M-CLOUD-JOB-RELIABILITY: Start stale task detector in cloud mode.
	// Periodically marks queued/running tasks as failed if they exceed their timeout.
	// Catches container failures, Pub/Sub delivery failures, and missed completions.
	// M-COST1: Skip in dev mode to reduce Firestore reads.
	if IsCloudMode() && d.taskStore != nil && !d.config.DevMode {
		detector := NewStaleTaskDetector(d.taskStore, d.agentRegistry, d.msgStore, d.logger).
			WithObservatory(d.obsBackend)
		go detector.Run(d.ctx)
		d.logger.Println("Cloud mode: stale task detector started (interval=2m)")

		// M-MESSAGE-PLANE-TRUST M1: receive-side floor under Pub/Sub delivery.
		// Cloud intake reads the adapter only, so an undelivered notification is
		// permanent rather than late. Defaults to report-only.
		if d.cloudInboxAdapter != nil && d.msgStore != nil && d.agentRegistry != nil {
			sweep := NewBackstopSweep(d.msgStore, d.agentRegistry, d.cloudInboxAdapter, d.logger)
			go sweep.Run(d.ctx)
		}
	} else if d.config.DevMode {
		d.logger.Println("Dev mode: stale task detector disabled")
	}

	// Register as an agent in the collaboration hub
	if err := d.registerAgent(); err != nil {
		d.logger.Printf("Warning: Failed to register agent: %v", err)
	}

	// M-CLOUD-WEBHOOK: In cloud mode, GitHub webhooks replace polling goroutines.
	// Local mode keeps polling as before.
	if !IsCloudMode() {
		// Local mode: start polling-based GitHub sync and approval watcher
		if d.coordConfig != nil && d.coordConfig.GitHubSync != nil && d.coordConfig.GitHubSync.Enabled {
			go d.runGitHubSync()

			// Start label resync if enabled (M-MSG-ROUTING)
			if d.coordConfig.GitHubSync.ResyncLabels {
				go d.runLabelResync()
			}
		}

		// Start GitHub approval watcher (M-COORD-GITHUB-AUTO-ROUTING)
		// M-COST1: Skip in dev mode to reduce Firestore reads.
		if d.approvalWatcher != nil && !d.config.DevMode {
			if err := d.approvalWatcher.Start(d.ctx); err != nil {
				d.logger.Printf("Warning: Failed to start approval watcher: %v", err)
			} else {
				d.logger.Println("GitHub approval watcher started")
			}
		} else if d.config.DevMode {
			d.logger.Println("Dev mode: approval watcher disabled")
		}

		// Start auto-triage router (M-MSG-TRIAGE-ROUTER). Opt-in: requires
		// coordinator.triage.enabled. Runs locally on the always-on coordinator.
		if d.coordConfig != nil && d.coordConfig.Triage != nil && d.coordConfig.Triage.Enabled &&
			d.msgStore != nil && !d.config.DevMode {
			d.triageRouter = NewTriageRouter(d.msgStore, *d.coordConfig.Triage, d.logger)
			if err := d.triageRouter.Start(d.ctx); err != nil {
				d.logger.Printf("Warning: Failed to start triage router: %v", err)
			} else {
				d.logger.Println("Auto-triage router started")
			}
		}
	} else {
		d.logger.Println("Cloud mode: GitHub polling disabled (using webhook delivery)")
		// Still load watched issues map for webhook label lookup
		if d.approvalWatcher != nil {
			if err := d.approvalWatcher.LoadWatchedIssuesFromStore(d.ctx); err != nil {
				d.logger.Printf("Warning: Failed to load watched issues: %v", err)
			} else {
				d.logger.Printf("Cloud mode: loaded %d watched issues for webhook lookup",
					d.approvalWatcher.WatchedIssueCount())
			}
		}
	}

	// Catch-up: trigger any missed handoffs from approvals processed before this code was deployed
	if count, err := d.triggerMissedHandoffs(); err != nil {
		d.logger.Printf("Warning: Failed to trigger missed handoffs: %v", err)
	} else if count > 0 {
		d.logger.Printf("Triggered %d missed handoff(s) from previous approvals", count)
	}

	// M-OBS-RETENTION: Periodic retention cleanup (every hour)
	retentionTicker := time.NewTicker(1 * time.Hour)
	defer retentionTicker.Stop()

	for {
		select {
		case <-d.ctx.Done():
			d.logger.Println("Daemon shutting down gracefully")
			d.cleanup()
			return nil
		case <-ticker.C:
			d.logger.Println("Checking for new tasks...")
			d.refreshPackageAgents() // new packages get an inbox without a config roll
			if d.msgAdapter != nil {
				if err := d.pollAndProcessTasks(); err != nil {
					d.logger.Printf("Error processing tasks: %v", err)
				}
			}

			// Execute pending tasks
			if d.executor != nil {
				if err := d.executeTaskQueue(); err != nil {
					d.logger.Printf("Error executing tasks: %v", err)
				}
			}

			// Sync worktree manager state with disk (handles CLI-initiated cleanups)
			d.syncWorktreeState()
			// M-PIPELINE-RECONCILIATION M7: finalize approvals resolved on
			// another machine for tasks whose worktree lives here.
			d.sweepStrandedApprovals()
			// Cards whose coordinator PR merged: the merge is the approval.
			d.sweepLandedCards()

		case <-retentionTicker.C:
			// M-OBS-RETENTION: Run retention cleanup on observatory + coordinator DBs
			d.runRetentionCleanup()
		}
	}
}

// runRetentionCleanup runs periodic retention on observatory and coordinator databases.
func (d *Daemon) runRetentionCleanup() {
	// Observatory DB retention (spans, metrics, chat_messages)
	obsStore, err := observatory.OpenDefaultStore()
	if err == nil {
		stats, err := obsStore.RunRetention(d.ctx)
		obsStore.Close()
		if err != nil {
			d.logger.Printf("Warning: observatory retention failed: %v", err)
		} else if stats.Total() > 0 {
			d.logger.Printf("Observatory retention: %s", stats)
		}
	}

	// Coordinator task_events retention (30-day TTL)
	if sqliteStore, ok := d.taskStore.(*SQLiteStore); ok {
		count, err := sqliteStore.DeleteOldTaskEvents(d.ctx, 30*24*time.Hour)
		if err != nil {
			d.logger.Printf("Warning: task event cleanup failed: %v", err)
		} else if count > 0 {
			d.logger.Printf("Task event retention: deleted %d old events", count)
		}
	}
}

// triggerMissedHandoffs finds approved merge_handoff approvals that never had their handoffs triggered
// (due to approvals being processed before the handoff code was deployed) and triggers them now.
// Returns the count of handoffs triggered.
func (d *Daemon) triggerMissedHandoffs() (int, error) {
	if d.taskStore == nil || d.msgStore == nil || d.agentRegistry == nil {
		return 0, nil
	}

	// Find approved merge_handoff approvals where handoffs_triggered is still 0
	missedApprovals, err := d.taskStore.ListApprovedMergeHandoffsWithoutTrigger(d.ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to list missed handoffs: %w", err)
	}

	if len(missedApprovals) == 0 {
		return 0, nil
	}

	d.logger.Printf("Found %d approved merge_handoff approval(s) without triggered handoffs", len(missedApprovals))

	triggered := 0
	for _, approval := range missedApprovals {
		// The window is applied HERE, once, for both stores. An approval older
		// than it is not fired — its downstream is stale — and is resolved as
		// expired so no later boot fetches it again: the candidate set holds only
		// genuinely unresolved recent approvals, never a growing backlog
		// (M-TASK-STATUS-TRUTH D3, quorum round 3).
		if !approval.CreatedAt.IsZero() && time.Since(approval.CreatedAt) > HandoffRecoveryWindow {
			if err := d.taskStore.MarkApprovalHandoffsExpired(d.ctx, approval.TaskID, workIDFromContext(approval.ContextJSON)); err != nil {
				d.logger.Printf("Warning: could not expire stale approval %s: %v", approval.TaskID, err)
			} else {
				d.logger.Printf("Expired approval %s: older than the %v recovery window, handoffs not fired", approval.TaskID, HandoffRecoveryWindow)
			}
			continue
		}
		// Get the task for context
		task, err := d.taskStore.GetTask(d.ctx, approval.TaskID)
		if err != nil || task == nil {
			d.logger.Printf("Warning: could not get task %s for missed handoff: %v", approval.TaskID, err)
			continue
		}

		// Create ApprovalParams to reuse the existing handoff triggering logic
		params := &ApprovalParams{
			TaskID:        approval.TaskID,
			Store:         d.taskStore,
			MsgStore:      d.msgStore,
			AgentRegistry: d.agentRegistry,
		}

		// Use a background context span for catch-up
		ctx, span := telemetry.StartSpan(d.ctx, approvalProcessorTracer, "approval.catchup_handoff")
		span.SetAttributes(
			traceAttribute.String("task.id", approval.TaskID),
			traceAttribute.String("approval.type", approval.Type),
		)

		handoffTriggered, err := triggerHandoffsFromApprovalRecord(ctx, span, params, task, approval.TaskID, approval)
		if err != nil {
			d.logger.Printf("Warning: failed to trigger missed handoff for %s: %v", approval.TaskID, err)
			span.End()
			continue
		}

		if handoffTriggered {
			d.logger.Printf("Triggered missed handoff for task %s (title: %s)", approval.TaskID, task.Title)
			triggered++
		}
		span.End()
	}

	return triggered, nil
}
