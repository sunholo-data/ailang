---
tier: internal
reviewed: 2027-01-01
reviewBy: 2027-04-01
---

# Setting Up the Coordinator for External Projects

## Configure the agent

[Install `ailang-ops`](./agent-messaging.md) and check the `Ops:` line in `ailang version`. Authenticate Claude Code and confirm that the target Git checkout contains `.claude/skills/design-doc-creator/SKILL.md`.

Append this agent to `coordinator.agents` in `~/.ailang/config.yaml` or the file selected by `AILANG_CONFIG`. Use the checkout’s absolute path and an existing branch. If you omit `merge_branch`, the agent inherits `coordinator.merge_branch` (default `dev`).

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

See [invocation modes](./coordinator.md#invocation-modes) to run a different skill, prompt or script.

## Start and verify

Check the file before starting the daemon. Lint catches missing handoff targets in `trigger_on_complete`. Inspect the agent’s effective inbox, workspace, branch and skill.

```bash
registry="${AILANG_CONFIG:-$HOME/.ailang/config.yaml}"
ailang coordinator lint --registry "$registry"
ailang coordinator agents --registry "$registry" my-project-design-doc
```

These checks read the file even when the daemon is stopped. Once they pass, run `ailang coordinator start`. In another terminal with the same environment, check the daemon and send a task to the configured `inbox`.

```bash
ailang coordinator status
ailang messages send my-project-design-doc "Create design doc for auth" --title "Feature: Auth" --from "test"
```

After the next poll, look for the task in `ailang coordinator list`. Use [`ailang coordinator pending`](./coordinator.md#workflow-pipelines--approvals) to review work awaiting approval.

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
| `go-sqlite3 requires cgo` | Install an `ailang-ops` build with CGO enabled for local SQLite. Registry checks can pass without opening the database. |
| Agent ignores messages | Verify `ailang messages list --inbox <inbox>`, `ailang coordinator status`, and the `inbox` in the file you checked |
| Skill not found | Ensure `<workspace>/.claude/skills/<skill-name>/SKILL.md` exists (with optional `scripts/` subdir) |
| `fatal: not a valid object name: 'dev'` | Set the agent’s `merge_branch` to an existing branch |
| GitHub sync failing | Check `gh auth status` and `owner/repo` spelling |
