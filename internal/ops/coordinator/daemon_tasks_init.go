package coordinator

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/observatory"
	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
	"github.com/sunholo-data/ailang/pkg/executor"
)

// shouldRecoverStaleTasksOnStartup reports whether startup recovery — which
// cancels in-flight tasks — is safe for this mode.
//
// Only local. In cloud mode the executor is a separate Cloud Run Job that
// outlives the coordinator, so a daemon restart says nothing about whether the
// task is alive (M-COORDINATOR-EXECUTION-TRUST M7, V36).
//
// An unset or unrecognised mode recovers, like local: local is the documented
// default, and the asymmetry favours it — recovering when you should not have
// merely re-runs a task, while failing to recover a genuinely dead local task
// leaves it running forever.
func shouldRecoverStaleTasksOnStartup(mode string) bool {
	return mode != CoordinatorModeCloud
}

// CoordinatorMode determines how the coordinator receives messages, broadcasts
// events and runs work. The values are config's; COORDINATOR_MODE is read and
// validated against the storage plane there (config.CoordinatorMode), and
// this package asks IsCloudMode.
const (
	CoordinatorModeLocal = config.CoordinatorModeLocal // Default: SQLite polling + HTTP broadcaster + worktrees on this host
	CoordinatorModeCloud = config.CoordinatorModeCloud // Pub/Sub push + Pub/Sub broadcaster + Cloud Run Jobs
)

// stageToAgentID maps task stages to agent IDs for config lookup.
// Returns empty string for unknown stages (fallback to legacy behavior).
func stageToAgentID(stage TaskStage) string {
	switch stage {
	case TaskStageDesign:
		return "design-doc-creator"
	case TaskStageSprint:
		return "sprint-planner"
	case TaskStageImplementation:
		return "sprint-executor"
	default:
		return ""
	}
}

// initTaskProcessing initializes the message adapter, analyzer, and store
func (d *Daemon) initTaskProcessing() error {
	// Load agent configuration from ~/.ailang/config.yaml
	coordConfig, err := LoadCoordinatorConfig()
	if err != nil {
		return fmt.Errorf("failed to load coordinator config: %w", err)
	}
	d.coordConfig = coordConfig

	// Resolve effective local worktree limit: --max-worktrees flag > YAML > default 3
	// (M-CLOUD-RETRY-AND-LANE-LIMITS D2).
	maxWT, maxWTSource := ResolveMaxWorktrees(d.config, coordConfig)
	d.config.MaxWorktrees = maxWT
	d.logger.Printf("MaxWorktrees: %d (%s)", maxWT, maxWTSource)

	// Propagate dev mode from YAML config to daemon config. (M-COST1)
	if coordConfig.DevMode {
		d.config.DevMode = true
		d.logger.Println("Dev mode enabled via coordinator config")
	}

	// M-FEEDBACK-TRIAGE-GATE: wire the cloud dispatch cost/abuse gate. Opt-in
	// via coordinator.feedback_gate.enabled; when unset/disabled the daemon
	// leaves d.feedbackGate nil and the poll loop is a pass-through (zero
	// behavior change). The deterministic rules + cooldown-key logic run inline
	// here; the Firestore-backed cooldown/classifier stores are attached by the
	// cloud adapter path (follow-up), so the in-repo default gate runs
	// rules-only (Cooldown/Classifier nil => no-op stages).
	if coordConfig.FeedbackGate != nil && coordConfig.FeedbackGate.Enabled {
		d.enableFeedbackGate(coordConfig.FeedbackGate)
	}

	// M-PIPELINE-RECONCILIATION follow-up (measured 2026-08-26): a LOCAL-mode
	// coordinator on SHARED storage writes approval rows the notify daemon can
	// only see via Pub/Sub — and initPubSub ran only in cloud mode, so every
	// coordinator-created approval was silent in Discord. Mark approved two
	// merges "blind" from the dashboard queue because the ping that would have
	// carried the context never existed. On the shared plane the publisher is
	// REQUIRED; failing to build it fails init (and, per M1, the daemon).
	// Pure-local single-machine setups keep no publisher and are unaffected.
	// gcp|hybrid = the shared plane, resolved by the one plane switch.
	plane, err := config.StoragePlane()
	if err != nil {
		return err
	}
	if plane.Shared() && d.pubsubClient == nil {
		if err := d.initPubSub(d.ctx); err != nil {
			return fmt.Errorf("shared-plane coordinator needs a Pub/Sub publisher (approvals would be silent): %w", err)
		}
	}

	// Build agent registry — literal entries plus pipeline expansion
	// (M-PIPELINE-RECONCILIATION M4). Expansion failure is fatal via the
	// initTaskProcessing error path (M1): a config whose pipelines cannot
	// expand is a config we do not understand, and half-loading it would serve
	// some inboxes and silently drop others.
	d.agentRegistry = NewAgentRegistry()
	for _, agent := range coordConfig.Agents {
		if regErr := d.agentRegistry.Register(agent); regErr != nil {
			d.logger.Printf("Warning: Failed to register agent %q: %v", agent.ID, regErr)
		}
	}
	expandedAgents, expErr := coordConfig.ExpandPipelines()
	if expErr != nil {
		return fmt.Errorf("pipeline expansion failed: %w", expErr)
	}
	for _, agent := range expandedAgents {
		if regErr := d.agentRegistry.Register(agent); regErr != nil {
			d.logger.Printf("Warning: Failed to register pipeline agent %q: %v", agent.ID, regErr)
		}
	}
	// M-PKG-QUALITY-LADDER M6: derive a per-package agent for every published
	// package the config does not name, from `package_agent_template` (if any).
	d.agentRegistry.SetPackageAgentTemplate(coordConfig.PackageAgentTemplate)
	d.refreshPackageAgents()
	if len(expandedAgents) > 0 {
		d.logger.Printf("Pipeline expansion: %d agent(s) from %d pipeline(s)", len(expandedAgents), len(coordConfig.Pipelines))
	}
	// M-MESSAGE-PLANE-FAIL-LOUD M2 (D2): declare the inboxes that are
	// deliberately served by no agent, so an unrouted inbox is distinguishable
	// from a forgotten one.
	d.agentRegistry.SetTriageOnlyInboxes(coordConfig.TriageOnlyInboxes)
	// The ladder's moved rows (M-COUNTING-HOUSE-DISCIPLINE M7) before any task
	// is decided on the config's tiers.
	if ld, ok := d.ladderDeps(); ok {
		if err := SyncLadder(d.ctx, ld); err != nil {
			d.logger.Printf("ladder: start-up sync: %v (the config's tiers apply until the next tick)", err)
		}
	}

	d.logger.Printf("Agent registry initialized with %d agent(s): %v",
		d.agentRegistry.Count(), d.agentRegistry.ListInboxes())

	// A `provider:` that contradicts its image is a CONFIG error, reported once
	// at startup for the whole fleet — not a runtime refusal discovered one
	// agent at a time when a task happens to be aimed at it. Two pipeline stages
	// sat undispatchable and nothing said so until a task retried against one
	// every five minutes for half an hour.
	if declErrs := ValidateAgentProviders(d.agentRegistry.ListAgents()); len(declErrs) > 0 {
		d.logger.Printf("CONFIG ERROR: %d agent(s) have an executor_variant/provider pair that cannot run:", len(declErrs))
		for _, err := range declErrs {
			d.logger.Printf("  %v", err)
		}
	}
	if len(coordConfig.TriageOnlyInboxes) > 0 {
		d.logger.Printf("Human-triage inboxes (no agent by design): %v", coordConfig.TriageOnlyInboxes)
	}

	// Validate agent references
	if issues := d.agentRegistry.Validate(); len(issues) > 0 {
		for _, issue := range issues {
			d.logger.Printf("Warning: Agent config issue: %s", issue)
		}
	}

	// Initialize inbox adapters and worktree managers for each configured agent.
	// M-CLOUD-E2E: In cloud mode, use a single PubSubInboxAdapter instead of per-inbox SQLite adapters.
	d.inboxAdapters = make(map[string]*InboxMessageAdapter)
	d.worktreeManagers = make(map[string]*WorktreeManager)

	mode, _, err := config.CoordinatorMode()
	if err != nil {
		return err
	}
	if mode == CoordinatorModeCloud {
		// Cloud mode requires pre-set message store (Firestore via SetStores).
		if d.msgStore == nil {
			return fmt.Errorf("cloud mode requires pre-set message store (SetStores not called)")
		}

		// M-CLOUD-PUSH: Initialize Pub/Sub client and create inbox adapter.
		// Messages are delivered via push HTTP endpoint (/pubsub/push), not pull goroutine.
		if err := d.initPubSub(d.ctx); err != nil {
			return fmt.Errorf("cloud mode requires Pub/Sub: %w", err)
		}

		subscriber := pubsub.NewSubscriber(d.pubsubClient)
		subName := d.pubsubClient.SubscriptionName(pubsub.SubMessagesCoordinator)
		d.cloudInboxAdapter = NewPubSubInboxAdapter(subscriber, subName, "coordinator", d.msgStore, d.logger)
		// Note: Start() not called — push endpoint at /pubsub/push calls HandleNotification directly.
		d.logger.Printf("Cloud mode: inbox adapter ready for push delivery (subscription: %s)", subName)

		// Set msgAdapter non-nil so the poll loop gate in Run() is satisfied.
		d.msgAdapter = NewInboxMessageAdapter(d.msgStore, "coordinator")

		// M-CLOUD-DISPATCH: Cloud dispatcher set via SetCloudDispatcher() from CLI entry point.
		// This avoids circular import (coordinator → dispatch/cloudrun → coordinator).
		if d.cloudDispatcher != nil {
			d.logger.Println("Cloud Run Jobs dispatcher ready for task dispatch")
		} else {
			d.logger.Println("Cloud mode: no dispatcher set — tasks will be published to Pub/Sub only")
		}
	} else {
		// Local mode: use per-inbox SQLite adapters (existing behavior)
		if d.msgStore == nil {
			adapter, store, err := OpenDefaultInboxAdapter("coordinator")
			if err != nil {
				return fmt.Errorf("failed to open inbox adapter: %w", err)
			}
			d.msgAdapter = adapter
			d.msgStore = store
		} else {
			d.msgAdapter = NewInboxMessageAdapter(d.msgStore, "coordinator")
		}

		for _, agent := range coordConfig.Agents {
			// Wildcard inboxes are routing PATTERNS, not addresses. Local mode
			// polls one SQLite adapter per literal inbox name, so an adapter for
			// "pkg:sunholo/motoko_ext_*" would poll an inbox that cannot exist
			// and log a misleading "Watching inbox" line. Cloud mode routes by
			// the message's Inbox attribute through GetAgentForInbox, where the
			// pattern does its work.
			if isWildcardInbox(agent.Inbox) {
				d.logger.Printf("Agent %q serves inbox pattern %q (cloud-routed; no local poller)", agent.ID, agent.Inbox)
				continue
			}
			inboxAdapter := &InboxMessageAdapter{
				store: d.msgStore,
				inbox: agent.Inbox,
			}
			d.inboxAdapters[agent.Inbox] = inboxAdapter
			d.logger.Printf("Watching inbox %q for agent %q", agent.Inbox, agent.ID)
		}
	}

	// Create worktree managers — skip in cloud mode (no git on coordinator image),
	// and in local mode only construct managers for LaneLocal agents
	// (M-CLOUD-RETRY-AND-LANE-LIMITS D2).
	if mode != CoordinatorModeCloud {
		for _, agent := range coordConfig.Agents {
			if agent.ResolveLane() != LaneLocal {
				d.logger.Printf("agent %q is execution_lane=%s; no local worktree manager", agent.ID, agent.ResolveLane())
				continue
			}
			workspace := agent.Workspace
			if workspace == "" || workspace == "." {
				workspace, _ = os.Getwd()
			}
			worktreeBase := filepath.Join(d.config.StateDir, "worktrees", agent.ID)
			worktreeMgr, wmErr := NewWorktreeManager(workspace, worktreeBase, d.config.MaxWorktrees)
			if wmErr != nil {
				d.logger.Printf("Warning: Failed to create worktree manager for agent %q: %v", agent.ID, wmErr)
				continue
			}
			d.worktreeManagers[agent.ID] = worktreeMgr
			d.logger.Printf("Worktree manager ready for agent %q (base: %s)", agent.ID, worktreeBase)
		}
	} else {
		d.logger.Println("Cloud mode: skipping worktree managers (git not available on coordinator image)")
	}

	// Initialize analyzer
	d.analyzer = NewTaskAnalyzer(0.8)

	// Initialize task store (skip if already set via SetStores)
	if d.taskStore == nil {
		dbPath := filepath.Join(d.config.StateDir, "coordinator.db")
		taskStore, err := NewSQLiteStore(dbPath)
		if err != nil {
			return fmt.Errorf("failed to open task store: %w", err)
		}
		d.taskStore = taskStore
	}

	// Legacy worktree manager (for coordinator agent fallback) — skip in cloud mode.
	if mode != CoordinatorModeCloud {
		d.worktreeMgr = d.worktreeManagers["coordinator"]
		if d.worktreeMgr == nil {
			worktreeMgr, wmErr := NewWorktreeManager("", filepath.Join(d.config.StateDir, "worktrees", "coordinator"), d.config.MaxWorktrees)
			if wmErr != nil {
				return fmt.Errorf("failed to create default worktree manager: %w", wmErr)
			}
			d.worktreeMgr = worktreeMgr
		}
	}

	// Apply coordinator config overrides to executor factory before creating executors
	if coordConfig.ClaudePath != "" {
		executor.GlobalFactory().UpdateConfig(func(cfg *executor.Config) {
			cfg.ClaudePath = coordConfig.ClaudePath
		})
		d.logger.Printf("Claude binary path overridden from config: %s", coordConfig.ClaudePath)
	}

	// Initialize task executor with available providers
	taskExecutor, err := DefaultTaskExecutor()
	if err != nil {
		d.logger.Printf("Warning: Failed to create task executor: %v", err)
		d.logger.Println("Task execution disabled - will queue tasks but not execute them")
	} else {
		d.executor = taskExecutor
		d.logger.Printf("Task executor initialized with providers: %v", taskExecutor.ListProviders())
	}

	// Initialize approval checkpoint for human-in-the-loop workflow
	d.approvalCheckpoint = NewApprovalCheckpoint(24 * time.Hour) // 24h default timeout
	d.approvalCheckpoint.SetCallback(func(request *ApprovalRequest) {
		d.logger.Printf("Approval request %s resolved: %s (task: %s)", request.ID, request.Status, request.TaskID)
	})
	d.logger.Println("Approval checkpoint initialized")

	// Initialize GitHub-driven approval workflow (M-COORD-GITHUB-AUTO-ROUTING)
	githubPoster, err := NewGitHubPoster()
	if err != nil {
		d.logger.Printf("Warning: GitHub poster not available: %v", err)
		d.logger.Println("GitHub-based approval workflow disabled")
	} else {
		d.githubPoster = githubPoster

		// Create approval watcher with poll interval from config (default 60s)
		pollInterval := d.config.ApprovalPollInterval
		if pollInterval == 0 {
			pollInterval = 60 * time.Second
		}
		d.approvalWatcher = NewApprovalWatcher(githubPoster, d.taskStore, pollInterval)

		// Create task chain and register approval handlers
		d.taskChain = NewTaskChain(githubPoster, d.taskStore, d.approvalWatcher)

		// Register approval event handlers
		d.approvalWatcher.RegisterHandler(ApprovalEventDesign, d.taskChain.OnDesignApproved)
		d.approvalWatcher.RegisterHandler(ApprovalEventSprint, d.taskChain.OnSprintApproved)
		d.approvalWatcher.RegisterHandler(ApprovalEventMerge, d.taskChain.OnMergeApproved)
		d.approvalWatcher.RegisterHandler(ApprovalEventRevision, d.taskChain.OnNeedsRevision)

		// Load existing watched issues from store
		if err := d.approvalWatcher.LoadWatchedIssuesFromStore(d.ctx); err != nil {
			d.logger.Printf("Warning: Failed to load watched issues: %v", err)
		} else {
			d.logger.Printf("GitHub approval watcher initialized (watching %d issue(s), poll interval: %v)",
				d.approvalWatcher.WatchedIssueCount(), pollInterval)
		}
	}

	// Initialize Observatory sync for trace linking (M-TASK-HIERARCHY)
	if d.obsBackend == nil {
		// Open local SQLite observatory (skip if already set via SetStores)
		obsDBPath := filepath.Join(d.config.StateDir, "observatory.db")
		obsBackend, err := observatory.NewSQLiteBackendFromPath(obsDBPath)
		if err != nil {
			d.logger.Printf("Warning: Failed to initialize Observatory backend: %v", err)
			d.logger.Println("Observatory trace linking disabled")
		} else {
			d.obsBackend = obsBackend
			d.logger.Printf("Observatory sync initialized (db: %s)", obsDBPath)
		}
	}
	if d.obsBackend != nil && d.observatorySync == nil {
		d.observatorySync = NewObservatorySync(d.obsBackend, d.logger)
	}

	// Recover stale tasks from previous daemon runs — LOCAL MODE ONLY.
	//
	// M-COORDINATOR-EXECUTION-TRUST M7 (design doc V36). This marks every
	// running/queued task older than the threshold "cancelled" on startup. Its
	// premise is "the daemon restarted, so anything still running must be dead",
	// which holds in local mode where the daemon owns the worker process — and is
	// FALSE in cloud mode, where the executor is a separate Cloud Run Job whose
	// lifecycle is independent of the coordinator's.
	//
	// The cloud coordinator scales to zero, so every cold start was cancelling
	// live work. Measured in prod 2026-09-02: task-c8126248 dispatched at
	// 12:33:57, the coordinator scaled to zero at 12:49:05, the job finished and
	// opened PR #56 at 12:50:40, a new instance cold-started and cancelled the
	// task at 12:50:45, and the real completion was discarded one second later
	// with "already in terminal state cancelled, skipping". The work succeeded
	// and nobody was told.
	//
	// The split was already documented on StaleTaskDetector ("Only runs in cloud
	// mode ... Local mode uses RecoverStaleTasks at startup instead") — nothing
	// enforced it. In cloud mode the stale-task detector owns this, and it ages
	// tasks from their own timeout rather than from the daemon's lifetime.
	if d.taskStore != nil && shouldRecoverStaleTasksOnStartup(mode) {
		staleThreshold := 5 * time.Minute // Tasks idle for >5 min are considered stale
		recovered, err := d.taskStore.RecoverStaleTasks(d.ctx, staleThreshold)
		if err != nil {
			d.logger.Printf("Warning: Failed to recover stale tasks: %v", err)
		} else if recovered > 0 {
			d.logger.Printf("Recovered %d stale task(s) from previous daemon run", recovered)
		}
	}

	// Clean up worktrees for tasks in terminal states (cancelled, completed, failed, rejected)
	// This handles worktrees left behind by RecoverStaleTasks and any other cleanup gaps
	d.cleanupWorktreesForTerminalTasks()

	return nil
}

// initHTTPBroadcaster initializes the HTTP broadcaster for streaming events to dashboard
func (d *Daemon) initHTTPBroadcaster() error {
	serverURL := DefaultServerURL()

	broadcaster := NewHTTPBroadcaster(serverURL, d.logger)

	// Check if server is reachable
	if !broadcaster.CheckServerAvailable() {
		return fmt.Errorf("collaboration hub server not available at %s", serverURL)
	}

	// Set the broadcaster
	d.SetEventBroadcaster(broadcaster.BroadcastFunc())
	d.logger.Printf("HTTP broadcaster initialized, streaming to %s", serverURL)

	return nil
}

// initEventBroadcaster initializes the event broadcaster for the coordinator
// mode. In cloud mode, events are published to Pub/Sub. In local mode
// (default), events are sent to the Collaboration Hub server via HTTP.
func (d *Daemon) initEventBroadcaster() error {
	if IsCloudMode() {
		return d.initPubSubBroadcaster()
	}
	return d.initHTTPBroadcaster()
}

// initPubSub initializes the Pub/Sub client, publisher, and subscriber.
// Called when COORDINATOR_MODE=cloud.
func (d *Daemon) initPubSub(ctx context.Context) error {
	projectID, err := config.CloudProject(ctx)
	if err != nil {
		return fmt.Errorf("cloud mode: %w", err)
	}

	prefix := pubsub.TopicPrefixFromEnv()

	client, err := pubsub.NewClient(ctx, projectID, prefix)
	if err != nil {
		return fmt.Errorf("failed to create Pub/Sub client: %w", err)
	}

	d.pubsubClient = client
	d.pubsubPublisher = pubsub.NewPublisher(client)

	d.logger.Printf("Pub/Sub initialized (project=%s, prefix=%s)", projectID, prefix)
	return nil
}

// EnvWorkspace names the workspace a cloud process partitions its data under:
// the Pub/Sub broadcaster's event workspace here, and the execute-job's
// completion workspace in cmd/ailang. DeprecatedWorkspaceDefault is the value
// both silently assumed before M-V1-SIMPLIFY-S4 M1; it is now served only
// through config.DeprecatedDefault.
const (
	EnvWorkspace               = config.EnvWorkspace
	DeprecatedWorkspaceDefault = "default"
)

// initPubSubBroadcaster initializes the Pub/Sub event broadcaster.
func (d *Daemon) initPubSubBroadcaster() error {
	if d.pubsubPublisher == nil {
		// Initialize Pub/Sub if not already done
		if err := d.initPubSub(d.ctx); err != nil {
			return err
		}
	}

	// The workspace partitions every event this daemon broadcasts; a silent
	// "default" put a mis-deployed daemon's events in a partition nobody
	// watched. Deprecated default under D3 (M-V1-SIMPLIFY-S4 M1): warned once,
	// refused under AILANG_STRICT_CONFIG=1.
	workspace := config.Workspace()
	if workspace == "" {
		var err error
		if workspace, err = config.DeprecatedDefault(EnvWorkspace, DeprecatedWorkspaceDefault); err != nil {
			return fmt.Errorf("pubsub broadcaster: %w", err)
		}
	}

	broadcaster := NewPubSubBroadcaster(d.pubsubPublisher, workspace, d.logger)
	d.SetEventBroadcaster(broadcaster.BroadcastFunc())
	d.logger.Printf("Pub/Sub broadcaster initialized (workspace=%s)", workspace)
	return nil
}

// SetEventBroadcaster sets the event broadcaster for real-time task updates.
// When set, task execution events will be streamed via the broadcaster.
func (d *Daemon) SetEventBroadcaster(broadcaster EventBroadcaster) {
	d.eventBroadcaster = broadcaster
}
