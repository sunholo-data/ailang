---
tier: internal
reviewed: 2026-11-26
reviewBy: 2027-02-26
---

# Setting Up the Coordinator for External Projects

Start with one local agent in a Git checkout. Once it handles a test message, you can import GitHub issues into the same inbox.

## Configure the agent

Install AILANG, authenticate Claude Code, and check that the target repository contains `.claude/skills/design-doc-creator/SKILL.md`. Substitute your own skill name if needed.

Edit `~/.ailang/config.yaml` (or the file selected by `AILANG_CONFIG`). If you already have a `coordinator.agents` list, append the agent to it. Replace the absolute checkout path and set `merge_branch` to an existing branch in that repository.

```yaml
coordinator:
  agents:
    - id: my-project-design-doc
      inbox: my-project-design-doc
      workspace: /absolute/path/to/my-project
      merge_branch: main
      provider: claude
      invoke:
        type: skill
        name: design-doc-creator
      auto_merge: false
```

An agent without `merge_branch` inherits `coordinator.merge_branch`, which defaults to `dev`. For [workflow handoffs](./coordinator.md), define the downstream agent before adding its ID to `trigger_on_complete`.

| Key Field | Required | Notes |
|---|---|---|
| `id` / `inbox` / `workspace` | Yes | `workspace` must be an **absolute path** to a git repo |
| `merge_branch` | If not `dev` | Base branch for worktrees and PR merges |
| `invoke.type` | Yes | `skill`, `script`, or `prompt` (`invoke.template` or `invoke.template_file` with `{{.TaskID}}`, `{{.GithubIssue}}`, `{{.Content}}`, `{{.Stage}}`, `{{.OutputMarkers}}`) |
| `trigger_on_complete` | No | Agent IDs chained after approval |
| `auth_mode` | No | `"oauth"` (default) or `"apikey"` with `credit_account` |
| `inputs_allow` | Cloud inputs | Exact `owner/repo` list (no wildcards) for `--inputs-file` / `AILANG_TASK_INPUTS` |
| `coordinator.max_worktrees` | No | Max concurrent worktrees per local-lane agent (`>= 1`, default `3`; overridden by `--max-worktrees`) |
| `coordinator.cloud_dispatch_batch` | No | Max pending tasks fetched per cloud dispatch tick (`>= 1`, default `5`) |
| `max_concurrent_tasks` | No | Per-agent in-flight concurrency cap enforced by cloud dispatch (`>= 1`, default `1`) |

For a prompt-based agent, use `invoke.type: prompt` and point `invoke.template_file` at a [prompt template](https://github.com/sunholo-data/ailang/tree/dev/templates).

## Start and verify

```bash
ailang coordinator start
```

In another terminal, confirm that the registry lists `my-project-design-doc` before sending a task. The message recipient must match the agent’s `inbox`.

```bash
ailang coordinator status
ailang coordinator agents --registry "${AILANG_CONFIG:-$HOME/.ailang/config.yaml}" my-project-design-doc
ailang messages send my-project-design-doc "Create design doc for auth" --title "Feature: Auth" --from "test"
```

After the agent finishes, use `ailang coordinator pending` to check for work awaiting approval.

## Import GitHub issues (optional)

For local polling, add `github_sync` alongside `agents` in the same `coordinator` block. Enable polling **both globally and for each repository**. Replace `owner/my-project` with a repository you trust to supply tasks.

```yaml
coordinator:
  # Retain your existing agents list.
  github_sync:
    enabled: true
    repos:
      - repo: owner/my-project
        enabled: true
        target_inbox: my-project-design-doc
```

Restart the coordinator to load the changes. Add one entry per repository under `repos`. Each entry defaults to a 300-second polling interval and the `coordinator` inbox. Set `target_inbox` explicitly when using a custom agent.

For label-based rerouting, set `resync_labels: true` under `github_sync` and add a `label_routing` list to the repository entry. Each rule maps a `label_prefix` to a `target` inbox.

## Troubleshooting

| Symptom | Fix |
|---|---|
| Agent ignores messages | Verify `ailang messages list --inbox <inbox>`, `ailang coordinator status`, and matching `inbox:` in `~/.ailang/config.yaml` |
| Skill not found | Ensure `<workspace>/.claude/skills/<skill-name>/SKILL.md` exists (with optional `scripts/` subdir) |
| `fatal: not a valid object name: 'dev'` | Set the agent’s `merge_branch` to an existing branch |
| GitHub sync failing | Check `gh auth status` and `owner/repo` spelling |

## Related Documentation

- [Coordinator Guide](./coordinator.md) · [Telemetry & Tracing](./telemetry.md) · [Agent Messaging](./agent-messaging.md) · [Collaboration Hub](./collaboration-hub.md) · [Debugging Guide](./debugging.md)
