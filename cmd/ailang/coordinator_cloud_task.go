//go:build !ailang_lang

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/gitexec"
	"github.com/sunholo-data/ailang/internal/ops/executor"
	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

// runtimePluginRoot is where execute-job clones a per-task plugin repo. It must
// be the ONE directory Dockerfile.agent-base chowns to ailang under /plugins:
// /plugins itself and the pre-baked hooks stay root-owned (audit H-6 P0.3).
// TestRuntimePluginRootMatchesImage pins the two together.
const runtimePluginRoot = "/plugins/tasks"

// Test seams: the job's workspace root, its executor and its PR opener. Tests
// point them at a temp dir and fakes so the whole job can run against a local
// bare repository.
var (
	cloudWorkspaceRoot = "/workspace"
	runExecutorFn      = runExecutor
	openPullRequestFn  = openCascadePullRequest
)

// executeCloudTask runs the AI executor in a cloned repository.
// Returns the branch name with changes, executor result with metrics, or error.
//
// When AILANG_PUSH_BRANCH is set, the agent works directly on the cloned branch
// and pushes to that branch (no coordinator/{taskID} branch creation). This is
// used for skip_approval agents like website-builder that push directly to main.
func executeCloudTask(ctx context.Context, taskID, agentID, repoURL, baseBranch, directive, provider, pluginRepo, model, timeoutStr string) (outBranch string, outResult *executor.Result, outEvidence gitEvidence, outErr error) {
	// The wrapper's own write intents (open_pr, auto-merge), for the completion.
	var intents []pubsub.WriteIntentRecord
	// A run that stopped on a cap (M8): its signal and handoff notes ride every
	// return's evidence, so the completion reports them whatever happens after.
	var capSignal, handoffNotes string
	// The shift-facts header version the agent actually ran under (M9): set
	// only once the executor ran with a header, so a deterministic path that
	// called no model banks none.
	var headerVersion string
	defer func() {
		if capSignal != "" {
			outEvidence.CapSignal, outEvidence.HandoffNotes = capSignal, handoffNotes
		}
		outEvidence.HeaderVersion = headerVersion
	}()
	inputs, err := messaging.DecodeTaskInputs([]byte(config.TaskInputs()))
	if err != nil {
		return "", nil, gitEvidence{}, fmt.Errorf("AILANG_TASK_INPUTS: %w", err)
	}
	// Before anything is cloned or spent.
	if shadowRun() {
		if err := useShadowKey(); err != nil {
			return "", nil, gitEvidence{}, err
		}
	}
	var inputProvenance []taskInputProvenance
	// Preserve provenance on every later return, including executor/push failures.
	defer func() { outEvidence.Inputs = inputProvenance }()
	workDir := filepath.Join(cloudWorkspaceRoot, taskID)
	pushBranch := config.PushBranch()

	// When push branch is set, clone that branch instead of baseBranch.
	// This handles repos where the default branch differs from "dev"
	// (e.g., sunholo-websites uses "main"). The push branch is the branch
	// that actually exists in the remote and where we want to commit.
	if pushBranch != "" && baseBranch != pushBranch {
		fmt.Printf("execute-job: overriding clone branch %s → %s (push branch)\n", baseBranch, pushBranch)
		baseBranch = pushBranch
	}

	// Step -1: Configure git credentials from GITHUB_TOKEN.
	// Cloud containers don't have a credential helper — git can't authenticate HTTPS
	// requests without this. GITHUB_TOKEN is provided via Secret Manager.
	// The helper reads the token at call time, never embeds it (see
	// envTokenCredentialHelper, M-EXECUTOR-ENV-HARDENING E5).
	if config.GitHubToken() != "" {
		credCmd := gitexec.CommandContext(ctx, "config", "--global", "credential.helper", envTokenCredentialHelper)
		if err := credCmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to configure git credentials: %v\n", err)
		}
	}

	// Who the commits are BY. Separate from the token that pushes them: git
	// distinguishes authorship from transport, and only authorship is a claim
	// about who did the work.
	//
	// Unset inherits the container's identity, which resolves to the fleet bot.
	// That was every agent's author line in every repo — including an agent
	// working inside another identity's own memory repo, where the record being
	// that identity's own is the point.
	//
	// Repo-local, not --global: the credential helper above IS global (it must
	// cover clones of other repos), but authorship belongs to the work, and a
	// global author would silently follow the process into any other checkout.
	configureGitAuthor(ctx, workDir)

	// Step 0: Resolve shared skills plugin directory (M-CLOUD-PLUGIN-SKILLS, v0.9.1)
	pluginDir := ""
	if pluginRepo != "" {
		// Under /plugins/tasks, the one ailang-owned subdirectory: /plugins itself
		// is root-owned so the pre-baked hooks cannot be rewritten (audit H-6 P0.3).
		pluginDir = filepath.Join(runtimePluginRoot, taskID, "ailang_bootstrap")
		fmt.Printf("execute-job: cloning plugin repo %s\n", pluginRepo)
		pluginCloneCmd := gitexec.CommandContext(ctx, "clone", "--depth", "1", pluginRepo, pluginDir)
		pluginCloneCmd.Stdout = os.Stdout
		pluginCloneCmd.Stderr = os.Stderr
		if err := pluginCloneCmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "warning: plugin clone failed: %v\n", err)
			pluginDir = ""
		}
	}
	// Fall back to pre-baked plugin from Docker image build
	if pluginDir == "" {
		if info, err := os.Stat("/plugins/ailang_bootstrap"); err == nil && info.IsDir() {
			pluginDir = "/plugins/ailang_bootstrap"
			fmt.Printf("execute-job: using pre-baked plugin at %s\n", pluginDir)
		}
	}

	// Step 1: Clone the repository (required in cloud mode)
	if repoURL == "" {
		return "", nil, gitEvidence{}, fmt.Errorf("AILANG_REPO_URL is required: set workspace to GitHub org/repo (e.g., sunholo-data/ailang) in agent config")
	}
	// A per-agent SSH deploy key, when the registry gave this agent one. It
	// replaces the fleet token for THIS repo only, because the fleet token is
	// deliberately read-only on some repos and a deploy key is scoped to one.
	//
	// Fatal on failure, not best-effort: the alternative is silently falling
	// back to the fleet identity, which would push as the wrong actor or fail
	// later with a confusing permission error. If an agent was configured to use
	// its own credential, using someone else's instead is never the right
	// recovery.
	deployKeyRepo := ""
	if sshDeployKeyRequested() {
		keyProject, keyErr := config.CloudProject(ctx)
		if keyErr != nil {
			return "", nil, gitEvidence{}, fmt.Errorf("ssh deploy key: %w", keyErr)
		}
		alias, keyErr := configureSSHDeployKey(ctx, keyProject)
		if keyErr != nil {
			return "", nil, gitEvidence{}, fmt.Errorf("ssh deploy key: %w", keyErr)
		}
		// READ only, here: `git push --dry-run ... HEAD:...` resolves a LOCAL ref
		// and cannot run outside a repository, which is what broke attempt 3 on
		// task-98301715. The write half runs from inside the clone, below.
		if ownerRepo := gitHubOwnerRepoFromURL(repoURL); ownerRepo != "" {
			if vErr := verifyDeployKeyRead(ctx, alias, ownerRepo); vErr != nil {
				// Pre-flight, so this costs seconds instead of surfacing after a
				// full agent run has produced work it then cannot push.
				return "", nil, gitEvidence{}, vErr
			}
			deployKeyRepo = ownerRepo
		}
		repoURL = sshCloneURL(repoURL, alias)
	}

	fmt.Printf("execute-job: cloning %s (branch=%s)\n", repoURL, baseBranch)
	cloneCmd := gitexec.CommandContext(ctx, "clone", "--branch", baseBranch, "--depth", "1", repoURL, workDir)
	cloneCmd.Stdout = os.Stdout
	cloneCmd.Stderr = os.Stderr
	if err := cloneCmd.Run(); err != nil {
		return "", nil, gitEvidence{}, fmt.Errorf("git clone failed: %w", err)
	}

	// The WRITE half of the deploy-key pre-flight. Here because it needs a
	// repository, and still before the agent does any work — which is what a
	// pre-flight is for. Fatal: an agent that cannot push should not spend a run
	// discovering that at the end.
	if needsDeployKeyWriteCheck(deployKeyRepo) {
		if vErr := verifyDeployKeyWrite(ctx, workDir, deployKeyRepo); vErr != nil {
			return "", nil, gitEvidence{}, vErr
		}
	}
	if shadowRun() {
		if err := disableShadowPush(ctx, workDir); err != nil {
			return "", nil, gitEvidence{}, err
		}
	}

	// M-HARNESS-COMMIT-CONTRACT: Capture clone point for artifact discovery.
	clonePointCmd := gitexec.CommandContext(ctx, "-C", workDir, "rev-parse", "HEAD")
	clonePointOutput, _ := clonePointCmd.Output()
	clonePoint := strings.TrimSpace(string(clonePointOutput))

	// Step 1.5: Inject AGENTS.md from plugin if repo doesn't have one.
	//
	// The cascade-only skip that used to guard this is GONE. It existed because
	// "AGENTS.md is generic agent guidance and just clutters the cascade PR" —
	// true, and true of every other PR too. injectAgentsMD now excludes the
	// injected copy via .git/info/exclude, so it clutters nothing anywhere and
	// cascade needs no special case. The old guard fixed one caller and left the
	// rest committing the file into four ailang-parse PRs.
	if pluginDir != "" {
		injectAgentsMD(pluginDir, workDir)
	}

	// Step 2: Create task branch (skip if direct push mode)
	var branchName string
	if pushBranch != "" {
		branchName = pushBranch
		fmt.Printf("execute-job: direct push mode — working on %s (no coordinator branch)\n", pushBranch)
	} else {
		branchName = fmt.Sprintf("coordinator/%s", taskID)
		fmt.Printf("execute-job: creating branch %s\n", branchName)

		checkoutCmd := gitexec.CommandContext(ctx, "-C", workDir, "checkout", "-b", branchName)
		checkoutCmd.Stdout = os.Stdout
		checkoutCmd.Stderr = os.Stderr
		if err := checkoutCmd.Run(); err != nil {
			return "", nil, gitEvidence{}, fmt.Errorf("git checkout -b failed: %w", err)
		}
	}

	// Parent-only input reads finish before either deterministic work or the AI.
	inputProvenance, err = fetchTaskInputs(ctx, workDir, inputs)
	if err != nil {
		return branchName, nil, gitEvidence{}, err
	}

	// M-PKG-AUTONOMOUS-UPDATES: Scope executor to monorepo subdirectory if set.
	execWorkDir := workDir
	if subdir := config.Subdirectory(); subdir != "" {
		execWorkDir = filepath.Join(workDir, subdir)
		fmt.Printf("execute-job: scoped to subdirectory %s (within %s)\n", subdir, workDir)
	}

	// M-PKG-CASCADE-DETERMINISTIC-FIRST: try deterministic bump before AI.
	// For class A (content-only) and class B (additive) cascades, the toml
	// bump + lock + check + test is pure computation — no interpretation
	// needed. We can complete the entire workflow in <10s with no AI cost
	// instead of spinning up a 3min haiku/sonnet run.
	var execResult *executor.Result
	var execErr error
	deterministicSuccess := false
	if rootPackage := config.CascadeRootPackage(); rootPackage != "" {
		changeClass := config.CascadeChangeClass()
		toVersion := config.CascadeToVersion()
		path := classifyDispatchPath(changeClass)
		fmt.Printf("execute-job: cascade detected — root=%s, change_class=%s, dispatch_path=%s\n",
			rootPackage, changeClass, path)

		if path == DispatchDeterministic {
			bumpErr := deterministicCascadeBump(ctx, execWorkDir, rootPackage, toVersion, taskID, agentID)
			if bumpErr == nil {
				deterministicSuccess = true
				execResult = &executor.Result{
					NumTurns:      0,
					ToolCallCount: 0,
					InputTokens:   0,
					OutputTokens:  0,
					CostUSD:       0,
					SessionID:     "deterministic-bump",
				}
				fmt.Printf("execute-job: ✓ deterministic cascade bump succeeded — skipping AI executor\n")
			} else {
				fmt.Fprintf(os.Stderr, "execute-job: deterministic bump failed (%v) — falling through to AI executor\n", bumpErr)
			}
		}
	}

	// Step 3: Run the AI executor (unless deterministic bump already succeeded)
	if !deterministicSuccess {
		if directive == "" {
			directive = fmt.Sprintf("Execute task %s as agent %s", taskID, agentID)
		}

		// M-GIT-GUARDRAILS: Default to guardrails if not set per-agent or via Terraform.
		if !config.GitModeSet() {
			os.Setenv(config.EnvGitMode, "guardrails")
		}

		// F-H6-1: CLAUDE_CONFIG_DIR is LOCAL (it holds the OAuth credential); only its
		// projects/ is symlinked to /artifacts/tasks/{taskID}/claude/projects, so the
		// session JSONL still streams to GCS at the same path. See coordinator_cloud_claudecfg.go.
		if claudeConfigDir, err := setupClaudeConfigDir(cloudClaudeConfigBase(), cloudArtifactRoot, taskID); err != nil {
			fmt.Fprintf(os.Stderr, "execute-job: WARNING: %v — Claude uses its default config dir; session JSONL will not stream to GCS\n", err)
		} else {
			os.Setenv(config.EnvClaudeConfigDir, claudeConfigDir)
			fmt.Printf("execute-job: CLAUDE_CONFIG_DIR=%s (local; projects/ → GCS)\n", claudeConfigDir)
		}

		// M-COORDINATOR-EXECUTION-TRUST M6 (V30): the globally installed pi suite
		// and a repo that ships .pi/extensions/ register the same tool names, and
		// pi exits 1 before turn 1. Let the workspace's own copy win. No-op for a
		// repo without .pi/extensions/, which is the common case and keeps the
		// gate applying everywhere (D2).
		if globalExt := piGlobalExtensionsDir(); globalExt != "" {
			if removed, cErr := resolveExtensionCollisions(globalExt, execWorkDir); cErr != nil {
				// Loud, but not fatal: a task that can still start is better than
				// one killed by the mitigation for a crash.
				fmt.Fprintf(os.Stderr, "execute-job: WARNING: could not resolve pi extension collisions: %v\n", cErr)
			} else if len(removed) > 0 {
				fmt.Printf("execute-job: workspace ships %d pi extension(s) that shadow the global suite; using the workspace copies: %v\n",
					len(removed), removed)
			}
		}

		fmt.Printf("execute-job: running %s executor (unified path)\n", provider)
		execResult, execErr = runExecutorFn(ctx, execWorkDir, provider, directive, taskID, pluginDir, model, timeoutStr, repoURL)
		if config.ShiftFacts() != "" {
			headerVersion = config.ShiftFactsVersion()
		}
		// A cap is not a failure (M8): keep the work, push it, open no PR, and
		// let the coordinator escalate. Checked whether or not the executor
		// returned an error, because a capped run with no error string would
		// otherwise be published as completed and opened as a PR.
		if sig, capped := executor.CapSignal(execResult); capped {
			capSignal = sig
			fmt.Printf("execute-job: %s stopped on a cap (%s) — keeping its work and escalating (%v)\n", provider, sig, execErr)
			handoffNotes = capHandoffNotes(ctx, execWorkDir, provider, taskID, pluginDir, model, repoURL, sig, execResult)
		} else if execErr != nil {
			return branchName, execResult, gitEvidence{}, fmt.Errorf("executor failed: %w", execErr)
		}

		// Log executor metrics
		if execResult != nil {
			fmt.Printf("execute-job: executor completed (turns=%d, tools=%d, tokens=%d+%d, cost=$%.4f, session=%s)\n",
				execResult.NumTurns, execResult.ToolCallCount,
				execResult.InputTokens, execResult.OutputTokens,
				execResult.CostUSD, execResult.SessionID)
		}
	}

	// Step 4/5a: stage whatever changed — except the agent's scratch dir
	// (coordinator_cloud_scratch.go) — and commit only if something is staged.
	staged, err := stageForCommit(ctx, workDir)
	if err != nil {
		return branchName, execResult, gitEvidence{}, err
	}
	if staged {
		// M-HARNESS-COMMIT-CONTRACT: Use structured commit message when site metadata available.
		// Co-author resolves to the actual model the executor invoked (AILANG_MODEL env var,
		// set by the dispatcher from the agent config). Falls back to "AILANG cascade wrapper"
		// when there's no model — e.g., the deterministic bump path that doesn't invoke AI.
		var commitMsg string
		coAuthor := "AILANG cascade wrapper <noreply@sunholo.com>"
		if m := config.Model(); m != "" {
			coAuthor = fmt.Sprintf("Claude (%s) <noreply@anthropic.com>", m)
		}
		siteSlug := config.SiteSlug()
		briefID := config.BriefID()
		if siteSlug != "" {
			subject := fmt.Sprintf("Build: %s", siteSlug)
			if briefID != "" {
				subject += fmt.Sprintf(" [briefId=%s]", briefID)
			}
			commitMsg = fmt.Sprintf("%s\n\nTask: %s\nAgent: %s\nTimestamp: %s\n\nCo-Authored-By: %s",
				subject, taskID, agentID, time.Now().UTC().Format(time.RFC3339), coAuthor)
		} else {
			// Subject is a bounded, readable summary; the FULL directive moves
			// into the body. Previously the whole prompt was the subject line —
			// raw JSON for a structured request, unbounded for prose.
			commitMsg = fmt.Sprintf("%s\n\nTask: %s\nAgent: %s\nTimestamp: %s\n\n%s\n\nCo-Authored-By: %s",
				agentCommitSubject(taskID, directive), taskID, agentID,
				time.Now().UTC().Format(time.RFC3339), strings.TrimSpace(directive), coAuthor)
		}

		commitCmd := gitexec.CommandContext(ctx, "-C", workDir, "commit", "-m", commitMsg)
		commitCmd.Stdout = os.Stdout
		commitCmd.Stderr = os.Stderr
		if err := commitCmd.Run(); err != nil {
			return branchName, execResult, gitEvidence{}, fmt.Errorf("git commit failed: %w", err)
		}
	} else {
		fmt.Println("execute-job: no uncommitted changes (agent may have committed directly)")
	}

	// Step 5b: does this branch CONTAIN work at all? "Nothing left to push" is
	// not the same answer. Without this test, a task that changed nothing
	// pushed an empty branch and then asked GitHub to open a PR for it:
	//
	//   pr create failed: 422 "No commits between main and coordinator/task-…"
	//
	// Observed 2026-08-26 on task-90d5eeef, an acknowledge-only probe. Every
	// no-op cloud task left an orphan branch behind and logged a failure for
	// doing exactly the right thing. Compare against the clone point instead.
	// Does this branch actually CONTAIN work? That is the question the PR
	// depends on, and it is not the same as "does the wrapper have something
	// left to push".
	//
	// Measured 2026-09-12, task-389b7a51 (design-doc-creator-daneel, its first
	// run): the agent pushed the branch itself, so origin/BRANCH..HEAD was empty,
	// the wrapper logged "no commits to push" and returned — and the PR call
	// lived INSIDE the push block, so no PR was ever opened. The design doc sat
	// on a pushed branch nobody was told about, and the PR was opened by hand six
	// minutes later. An agent that does its own pushing is not an agent that
	// wants no review.
	hasWork := true
	aheadCmd := gitexec.CommandContext(ctx, "-C", workDir, "log", clonePoint+"..HEAD", "--oneline")
	if aheadOut, aheadErr := aheadCmd.Output(); aheadErr == nil {
		hasWork = len(strings.TrimSpace(string(aheadOut))) > 0
	}
	if !hasWork {
		fmt.Println("execute-job: no commits since the clone point (agent made no changes) — not creating branch or PR")
		return branchName, execResult, gitEvidence{BaseCommit: clonePoint, ChangedFiles: discoverChangedFilesFromCommit(workDir, clonePoint)}, nil
	}

	// A shadow run stops here: its commit stays local, and the diff against the
	// clone point is its whole output.
	if shadowRun() {
		fmt.Println("execute-job: shadow run — work kept as evidence; not pushing or opening a PR")
		return branchName, execResult, collectGitEvidence(ctx, workDir, clonePoint), nil
	}

	// Step 5b': is HEAD already on origin/<branch>? Asked of the remote
	// (remoteBranchHead), never the tracking ref: see remoteBranchHead for the
	// single-branch-clone defect that made the old check say "nothing to push"
	// after an agent's own push (D-FLEET-23).
	headOut, err := gitexec.CommandContext(ctx, "-C", workDir, "rev-parse", "HEAD").Output()
	if err != nil {
		return branchName, execResult, gitEvidence{}, fmt.Errorf("cannot read HEAD before the push: %w", err)
	}
	head := strings.TrimSpace(string(headOut))
	remoteHead, lsErr := remoteBranchHead(ctx, workDir, branchName)
	switch {
	case lsErr != nil:
		// Unknown is not "already published": push, and let the push and its
		// assertion fail loudly if the remote really is unreachable.
		fmt.Fprintf(os.Stderr, "execute-job: ls-remote origin refs/heads/%s failed: %v — will push\n", branchName, lsErr)
	case remoteHead == "":
		fmt.Printf("execute-job: branch %s not on remote yet — will push\n", branchName)
	}
	unpushed := branchNeedsPush(remoteHead, head)

	// Step 5c: Push all commits, if any are still local.
	// Shallow clones can't push new branches — unshallow first so the remote
	// has full history context for the new branch ref.
	if repoURL != "" {
		if unpushed {
			fmt.Printf("execute-job: origin/%s is at %q, HEAD is %s — pushing\n", branchName, remoteHead, head)
			unshallowCmd := gitexec.CommandContext(ctx, "-C", workDir, "fetch", "--unshallow")
			unshallowCmd.Stdout = os.Stdout
			unshallowCmd.Stderr = os.Stderr
			if err := unshallowCmd.Run(); err != nil {
				// Already a full clone or network issue — log and continue
				fmt.Fprintf(os.Stderr, "execute-job: fetch --unshallow skipped: %v\n", err)
			}
			// HEAD:refs/heads/<branch>, never the bare branch NAME.
			//
			// Measured 2026-09-13, tasks 70b77905 and 1063e5fd
			// (design-doc-creator-daneel): the wrapper creates
			// coordinator/task-<id> and the agent then made its OWN branch
			// (design-doc/...) and committed there, so the coordinator branch
			// never moved. `git push origin coordinator/task-<id>` pushed that
			// unmoved ref — an empty branch — and GitHub refused the PR with
			// 422 "No commits between main and coordinator/task-1063e5fd".
			// The design docs existed the whole time, on a branch nobody was
			// told about, and a human opened and merged the PRs six hours later.
			//
			// hasWork above already measures clonePoint..HEAD, so it FOUND those
			// commits; the push then sent a different ref. The check and the push
			// have to be talking about the same commits, and HEAD is the one
			// thing that means "what the agent actually produced" whichever
			// branch it decided to stand on.
			//
			// The push is a push_branch write intent (M-COUNTING-HOUSE-DISCIPLINE
			// M5): with the child holding no push credential (D3) it is the only
			// write path, and assertRemoteMatchesHead is its read-back.
			rec, err := pushTaskBranch(ctx, workDir, repoURL, branchName, taskID)
			intents = append(intents, rec)
			if err != nil {
				return branchName, execResult, gitEvidence{Intents: intents}, err
			}
		} else {
			fmt.Printf("execute-job: branch %s is already on the remote (the agent pushed it) — still opening the PR\n", branchName)
		}

		// Step 5d: Open a deterministic PR (M-PKG-AUTONOMOUS-CASCADE-SAFE follow-up).
		// Always-PR is the design — no autonomous merge for v1. Doing this in the
		// wrapper (vs the agent) means the agent doesn't need to know `gh` syntax,
		// and we get a consistent PR title/body across every agent run.
		//
		// Deliberately outside the `if unpushed` arm, and deliberately NOT gated on
		// auto_merge: whether a PR gets merged automatically is a separate question
		// from whether one exists. Best-effort: failures don't fail the task.
		//
		// A direct-push agent (skip_approval, committing onto merge_branch itself)
		// has no head/base pair to open a PR between, and GitHub answers 422; skip
		// it rather than log a failure for working as designed.
		if capSignal != "" {
			fmt.Printf("execute-job: capped run (%s) — branch %s holds the work; no PR for unfinished work\n", capSignal, branchName)
		} else if !branchWantsPR(branchName, baseBranch) {
			fmt.Printf("execute-job: %s IS the base branch (direct-push agent) — no PR to open\n", branchName)
		} else {
			recs, prErr := openPullRequestFn(ctx, workDir, branchName, taskID, agentID, baseBranch, directive)
			if prErr != nil {
				return branchName, execResult, gitEvidence{Intents: append(intents, recs...)}, prErr
			}
			intents = append(intents, recs...)
		}
	}

	// Step 6: Discover changed files for the completion message.
	// After the push: HEAD is final, so the two SHAs bounding the diff are
	// immutable and the approval card renders identically on every replay.
	ev := collectGitEvidence(ctx, workDir, clonePoint)
	ev.Intents = intents
	return branchName, execResult, ev, nil
}
