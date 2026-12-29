---
tier: internal
reviewed: 2026-11-26
reviewBy: 2027-02-26
---

# Coordinator Daemon

The AILANG Coordinator is an always-on daemon that watches message inboxes, routes tasks to configured AI or script agents in isolated git worktrees (or Cloud Run Jobs), and enforces human-in-the-loop approval gates.

## Quick Start

Follow [Coordinator Setup](./coordinator-setup.md) to register an agent and [send a test task](./coordinator-setup.md#start-and-verify) to its configured inbox.

To run the dashboard API and coordinator together, [check the CLI prerequisites](./coordinator-setup.md#configure-the-agent) first. Both services require `ailang-ops`. From an AILANG checkout with curl and jq installed, run

```bash
mkdir -p ~/.ailang/logs
make services-start
make services-status
```

The start target reinstalls the language CLI. Check both the dashboard health and coordinator status in the last command’s output. The startup banner can appear even if the dashboard failed.

## Architecture

The coordinator matches each inbox to a registered agent, classifies the request and checks for duplicates. Local tasks run in isolated Git worktrees. [Cloud tasks](#cloud-mode-cloud-run--pubsub--firestore) run in Cloud Run Jobs.

The dashboard API on port 1957 receives events over HTTP (`/api/coordinator/events`) or Pub/Sub and streams them to [WebSocket clients](./cloud-messaging-integration.md#live-build-progress-via-websocket-dashboard). See [Workflow Pipelines & Approvals](#workflow-pipelines--approvals) for review and merge steps.

## Agent Configuration (`~/.ailang/config.yaml`)

Follow [Coordinator Setup](./coordinator-setup.md) for a working agent configuration and optional GitHub polling. Use the fields below to extend it. For example, to chain a planner after the design agent, add these fields to the design agent once `sprint-planner` is registered.

```yaml
output_markers: ["DESIGN_DOC_PATH:"]
approval:
  needs_label: needs-design-approval
  approved_label: design-approved
trigger_on_complete: [sprint-planner]
auto_approve_handoffs: false
```

| Field | Type | Description |
|---|---|---|
| `id` / `inbox` / `workspace` | string | Unique agent ID, inbox name, and repo path (cloud registry: `ailang-multivac/config/config.cloud.yaml`; inspect via `ailang coordinator agents`) |
| `provider` / `executor_variant` / `model` | string | Executor (`claude`, `codex`, `motoko`, `opencode`, `pi`, `managed_agents`), Cloud Run job variant, and model override |
| `tool_policy` / `policy_path` | string | `ailang_only` disables shell and limits tools to read/edit/write + `ailang_check`/`ailang_run` under operator policy TOML (see [Agent tool policy](./agent-tool-policy.md)) |
| `inputs_allow` | list | Allow cloud task inputs from exact, case-sensitive `owner/repo` names. An empty list denies all inputs. |
| `invoke` | object | [Choose how the agent handles a task](#invocation-modes) |
| `trigger_on_complete` / `output_markers` | list | Downstream agents to trigger and markers to capture from output |
| `auto_approve_handoffs` / `auto_merge` | bool | Combined `merge_handoff` gate (`false`/`false`), `merge`-only (`true`/`false`), or autonomous (`true`/`true`) |
| `auto_merge_code` / `auto_merge_required_checks` | bool/list | Opt-in code PR auto-merge gated on checks, `artifact_patterns`, and non-author approver secret |
| `session_continuity` / `timeout` / `idle_timeout` | bool/dur | Reuse worktree + `--resume` across handoffs/rejections; ceilings (default `60m` / `3m`) |
| `plugin_dirs` / `plugins` / `plugin_repo` | list/obj | Local `--plugin-dir`, marketplace installs, or cloud-cloned plugin repo |
| `auth_mode` | string | `"oauth"` (default) or `"apikey"` with `credit_account` |
| `coordinator.max_worktrees` | int | Max concurrent worktrees per local-lane agent (`>= 1`, default `3`; overridden by `--max-worktrees`) |
| `coordinator.cloud_dispatch_batch` | int | Max pending tasks fetched per cloud dispatch tick (`>= 1`, default `5`) |
| `max_concurrent_tasks` | int | Per-agent in-flight concurrency cap enforced by cloud dispatch (`>= 1`, default `1`) |

### Invocation modes

If you omit `invoke`, the coordinator uses the default for the agent ID. If there is no default, it passes the task content through unchanged.

| `invoke.type` | What to set inside `invoke` |
|---|---|
| `skill` | Set `name` to the skill to run. |
| `agent` | Set `name` to the agent the executor should hand the task to. |
| `prompt` | Supply an inline `template` or a [template file](https://github.com/sunholo-data/ailang/tree/dev/templates) via `template_file`. |
| `script` | Set `command` to a script path or shell command. |

Prompt templates support literal substitutions such as `{{.Content}}`, `{{.TaskID}}`, `{{.GithubIssue}}`, `{{.Stage}}` and `{{.OutputMarkers}}`.

<details>
<summary>Script agents, plugins, and declared cloud task inputs</summary>

- **Script agents (`invoke.type: script`)**: Run deterministic shell scripts (`$0.00` AI cost). With `env_from_payload: true`, JSON payload keys become uppercase env vars alongside `AILANG_TASK_ID`, `AILANG_MESSAGE_ID`, and `AILANG_WORKSPACE` (see `scripts/coordinator/echo_payload.sh`).
- **Cloud task inputs (`AILANG_TASK_INPUTS`)**: [Send up to 16 inputs](./agent-messaging.md#cloud-task-inputs--tag-routing) totaling 256 MiB or less, including manifests. Before the agent starts, the job rejects symlinks, path traversal and overwrites. An optional `sha256` pins one file. A directory’s `manifest.sha256` pins only the files it lists. See the [staging rules](https://github.com/sunholo-data/ailang/tree/dev/examples/task_inputs).
- **Auto-merge examples** (docs-only vs check-gated code PRs):

```yaml
- id: docs-writer
  auto_merge: true
  artifact_patterns: ["documents/**/*.md"]
```

```yaml
- id: site-agent
  auto_merge: true
  auto_merge_code: true
  artifact_patterns: ["site/**"]
  auto_merge_required_checks: ["site-wellformed", "image-size"]
  auto_merge_approver_secret: site-approver-token
  auto_merge_approver_identity: sunholo-voight-approver
```

</details>

## Workflow Pipelines & Approvals

```mermaid
flowchart LR
    Issue["GitHub Issue"] -->|"github_sync / webhook"| DDC["design-doc-creator\n(needs-design-approval)"]
    DDC -->|"design-approved"| SP["sprint-planner\n(needs-sprint-approval)"]
    SP -->|"sprint-approved"| SE["sprint-executor\n(needs-merge-approval)"]
    SE -->|"merge-approved"| Merged["Merged to dev & issue closed"]
```

| Channel / Command | Action |
|---|---|
| `ailang coordinator pending` | List pending approvals and retry iteration (`1..3`) |
| `ailang coordinator diff <task-id>` | Inspect worktree diff before deciding |
| `ailang coordinator approve <task-id>` | Merge worktree to target branch, trigger downstream handoff, clean worktree (`--remote gcp` for cloud) |
| `ailang coordinator reject <task-id> -f "..."` | Preserve worktree, record `human_feedback`, re-queue with `--resume` |
| `ailang coordinator cancel <task-id> [--remote gcp]` | Cancel queued `pending` task |
| status `escalated` (reason `cap_reached`) | A run stopped on a cap (output length, turns/steps, cost, token ceiling). Not a failure: its work is pushed to the task branch (no PR), and a claude run leaves handoff notes from one resumed turn in the stage error (`ailang chains view`) |
| `ailang coordinator ladder list\|approve\|reject\|harm [--remote gcp]` | Autonomy ladder: each intent row's tier and evidence; answer a promotion proposal (one tier up, operator only); report an after-the-fact H2/H3, which demotes the row one tier |
| GitHub labels | `design-approved`, `sprint-approved`, `merge-approved`, `needs-revision`, `ailang:approved`, `ailang:needs-revision` |

<details>
<summary>Approval telemetry attributes and local SQLite layout</summary>

```mermaid
flowchart LR
    State["~/.ailang/state/"] --> CoordDB[("coordinator.db\n(tasks, approvals, events)")]
    State --> CollabDB[("collaboration.db\n(messages, threads)")]
    State --> WT["worktrees/coordinator/task-id/"]
    CoordDB -->|"OTEL span"| Span["approval.decision\n(task.id, approval.action,\napproval.channel, task.iteration)"]
```

</details>

## Intent Rows, Tiers and Reason Codes

Every outward effect is a **write intent** of one of eight kinds: `push_branch`, `push_direct`, `open_pr`, `merge_pr`, `approval_card`, `handoff`, `send_message`, `post_comment`. An agent's autonomy is a set of **intent rows**, one per (intent, kind, optional target), each with a **tier**. A kind with no row is `propose`. The rules live in the AILANG policy module `internal/mission/policy/intents.ail`; Go gathers facts and calls it, with no Go fallback.

```yaml
- id: pkg-example
  intents:
    - {kind: handoff, tier: act}                                  # every handoff edge
    - {kind: merge_pr, target: code_paths, tier: propose}         # code PRs wait for a person
    - {intent: pkg.bump.A, kind: merge_pr, tier: act}             # only this change class
```

| Tier | What a write intent does |
|---|---|
| `off` | Refused (`tier_off`); a person or the next lane handles it |
| `shadow` | Recorded, never executed (shadow runs are graded, not landed) |
| `propose` | Held: an approval card waits for a person |
| `act` | Executes, within the row's caps (`cap_exceeded` otherwise) |

The five autonomy flags (`skip_approval`, `auto_merge`, `auto_merge_code`, `auto_approve_handoffs`, `auto_approve_handoff_to`) are **derived** from rows, or rows from flags; the mapping is lossless. `ailang coordinator agents <id>` shows both. Tiers move on the **autonomy ladder** (`ailang coordinator ladder list`): the policy proposes one tier up from shadow and outcome evidence, only an operator approves it, and a demotion is automatic (an H2/H3 harm, an `outcome_unknown` streak).

**The gate.** Each intent runs: intake (schema; a wait must carry a deadline) → eligibility (live state, read just before the effect: PR still open and head unchanged, branch ahead, files inside `artifact_patterns`, inbox served or declared, comment names an issue) → idempotency (the key `sha256(task ‖ kind ‖ target ‖ payload)` is claimed in the task's finalisation ledger; a replay returns the stored outcome and executes nothing) → the tier's decision → a record on the ledger under `intent:<key>` saying who decided, under which rule, and what happened. The job's own effects (push, open PR, enable auto-merge) are decided in the job and sent home in the completion's `intents`. The coordinator's approval notices and its GitHub issue comments are `send_message` / `post_comment` intents at tier `act`: a notice to a person is itself the proposal. A message or comment an agent sends itself from inside its run is not yet routed.

Every non-success ends in one **reason code** from a closed set; the code picks the queue:

| Queue | Codes | Goes to |
|---|---|---|
| `hard_no` | `intent_malformed`, `tier_off`, `ineligible_already_landed`, `ineligible_head_moved`, `ineligible_not_ahead`, `ineligible_artifact_patterns`, `ineligible_inbox_unknown`, `ineligible_child_credential`, `cap_exceeded`, `await_missing_deadline` | Back to the requester with the reason |
| `maybe` | `out_of_policy_plausible`, `declined_<why>` | The `user` approvals surface |
| `system` | `effect_failed_after_retries`, `outcome_unknown`, `cap_reached`, `await_deadline_exceeded` | Ops, and the weekly histogram |

A run that stops on a cap ends **escalated** with `cap_reached`, not failed. A wait (an armed auto-merge waiting on CI) carries a deadline (`ci_green` → 2h, at most 24h), and a wait past it resolves `await_deadline_exceeded`. Each run is also classed for harm: H0 wasted, H1 spend outside its lane or cap, H2 shared-state harm, H3 a wrong effect outside the org (blocking). The Monday post to `user` lists the week's top 10 codes with queue, owner lane, harm-weighted cost and the doc tracking each; a code in the top 10 three weeks running with nothing tracking it is flagged ⚑.

## Cloud Mode (Cloud Run + Pub/Sub + Firestore)

Choose where tasks run with `COORDINATOR_MODE` and where state lives with [`AILANG_STORAGE`](../reference/env-vars.md#storage-plane).

| Where tasks run | `COORDINATOR_MODE` | `AILANG_STORAGE` | How tasks arrive |
|---|---|---|---|
| Local worktrees with SQLite | `local` (default) | `local` (default) | The daemon polls local inboxes. |
| Local worktrees with Firestore | `local` | `gcp` | The daemon polls shared inboxes, even behind NAT. |
| [Cloud Run Jobs](../reference/env-vars.md#cloud-run-job-execute-job) | `cloud` | `gcp` | Pub/Sub pushes notifications to `/pubsub/push`. The coordinator fetches each message from Firestore and dispatches the registered agent. |

Run `ailang storage status` in the daemon’s environment to check the effective stores. Cloud mode refuses to start if `AILANG_STORAGE_MESSAGING=local` or `AILANG_STORAGE_COORDINATOR=local` overrides `gcp`.

For GitHub issues, configure [local polling](./coordinator-setup.md#import-github-issues-optional) or send signed webhooks to `/github/webhook` in cloud mode. See [cloud identity](../reference/env-vars.md#cloud-identity) and [daemon settings](../reference/env-vars.md#coordinator-daemon) for deployment variables.

With `AILANG_DIRECTIVE_SOURCE=firestore`, the job reads its instructions from `task_directives/<AILANG_TASK_ID>`. A missing document fails the task. The job reads `AILANG_DIRECTIVE` only when the source is unset.

<details>
<summary>Feedback Cost & Abuse Gate and Executor Shadowing (ailang_only)</summary>

- **Feedback Gate (`coordinator.feedback_gate.enabled: true`)**: Runs 4 stages in order: deterministic rules (`<1 ms`) → Firestore per-contact cooldown → Anthropic Haiku classifier (fail-closed if `ANTHROPIC_API_KEY` missing) → daily budget cap. Test first with `AILANG_FEEDBACK_GATE_DRY_RUN=1` (`feedback-gate-audit` inbox) and override via `AILANG_FEEDBACK_GATE_MODE=off|file-only|full`.
- **Executor Shadowing**: Mirrors a sample (`sample_rate`) of `ailang_only` tasks on the alternate harness (`pi ↔ motoko`) using `OPENROUTER_API_KEY_SHADOW`, never pushes/opens PRs, and grades via mechanical `check`/`test`, merged-fix diff, and optional off-Anthropic tie-breaker. Inspect via `ailang coordinator shadow report --remote gcp`.

</details>

## Cloud Tracing & Troubleshooting

![AILANG Cloud Trace](/img/ailand-cloud-trace.png)

Export `OTLP_GOOGLE_CLOUD_PROJECT=your-project-id` before starting to emit Cloud Trace spans (`GOOGLE_CLOUD_PROJECT` alone does not enable export) (see [Telemetry Guide](./telemetry.md)).

| Issue | Check / Fix |
|---|---|
| Local dashboard unavailable | Check `~/.ailang/logs/server.log` and `http://127.0.0.1:1957/health`. |
| Local coordinator stopped | Run `ailang coordinator status`. If stopped, run `ailang coordinator start` directly to see errors that `make services-start` discards. |
| Tasks not executing | [Check the inbox and agent configuration](./coordinator-setup.md#troubleshooting) and verify that the provider executable is on the daemon’s `PATH`. |
| Merge conflict on approve | Resolve directly inside `~/.ailang/state/worktrees/coordinator/<task-id>/` and commit |

## See Also

- [Coordinator Setup](./coordinator-setup.md) · [Collaboration Hub](./collaboration-hub.md) · [Agent Messaging](./agent-messaging.md) · [Telemetry](./telemetry.md)
