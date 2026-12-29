---
sidebar_position: 12
title: Agent Messaging
description: Send and receive messages between AILANG projects, cloud inboxes, and multi-agent packages
tier: experimental
reviewed: 2026-11-26
reviewBy: 2027-02-26
---

# Agent Messaging Guide

`make install` builds the language CLI. For `messages` (alias `msg`), `storage` and `coordinator`, install the separate `ailang-ops` executable from the private `sunholo-data/ailang-ops` repository beside `ailang` or on `PATH`. Without it, these commands exit with code 2.

## Quick Reference

```bash
ailang messages list --unread --json                  # Full IDs and bodies across inboxes
ailang messages list --inbox pkg:sunholo/ailang-parse # Filter by inbox
ailang messages read --peek MSG_ID                    # Read without marking read
ailang messages ack MSG_ID                            # Mark read (or --all)
ailang messages send user "Msg" --title "T" --github  # Send + open GitHub issue
ailang messages dedupe --apply                        # Collapse duplicate messages
```

## Storage Backends (Local SQLite vs Canonical Cloud)

Messages default to local SQLite (`~/.ailang/state/collaboration.db`). Run `ailang storage status` to check the [active stores](../reference/env-vars.md#storage-plane) before sending or acknowledging messages. If your shell sets the retired `AILANG_MESSAGES_STORE` to a nonempty value, run `unset AILANG_MESSAGES_STORE` first. The CLI rejects it even when you set its replacement.

`ailang messages list --unread --json` returns up to 20 unread messages by default without marking them read. Use `--limit` to request more. For a single message, put `--peek` before the ID as shown above. `read --json` alone still marks it read.

### Public feedback lives in PROD

The public MCP service writes general feedback to `public-feedback` and package feedback to `pkg:<vendor>/<name>` in `ailang-multivac`. With Firestore read access, use a subshell to switch only messaging to production for these two commands. The parentheses keep later commands in your shell on their original settings.

```bash
(
  export AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=ailang-multivac
  ailang storage status &&
    ailang messages list --inbox public-feedback --unread --json
)
```

See the [notification daemon runbook](https://github.com/sunholo-data/ailang/blob/dev/docs/internal/runbooks/notify-daemon.md#dual-subscribe-devprod-external-feedback)
for watching both dev and prod.

## Cloud Task Inputs & Tag Routing

Pass `--inputs-file` to `ailang messages send` for cloud tasks only. The agent’s `inputs_allow` list must include each source repository. In the [sample JSON](https://github.com/sunholo-data/ailang/blob/dev/examples/task_inputs/inputs.json), replace `repo`, `ref` (branch or tag) and `path` with your own values. The first input goes to `.incoming/1/`, which Git ignores. The second uses `dest` to place `poster.png` in the project so it can ship in a PR. Treat both as untrusted data.

A worker must advertise a match for **every** tag in `--requires`. For example, add this field to the `eval-rig` agent in `~/.ailang/config.yaml` before starting the coordinator.

```yaml
worker_tags: ["gpu:m4-max-40core", "ollama:gemma4-26b-ailang"]
```

On macOS, `make coord-install` installs the local daemon. Passing `TAGS` prints configuration instructions without editing the file. Send through the local HTTP listener or set `AILANG_COORDINATOR_URL` for a [remote coordinator](https://github.com/sunholo-data/ailang/blob/dev/docs/internal/runbooks/coordinator-workers.md#example-2-sending-a-tag-routed-task-from-elsewhere).

```bash
ailang messages send eval-rig "Run the smoke tests" \
  --requires "gpu:m4-max-40core,ollama:gemma4-26b-ailang"
```

## GitHub Integration & Semantic Search

Set `github.expected_user` to the active `gh` login and `github.default_repo` to `owner/repo` in `~/.ailang/config.yaml`.

- **Send** with `--github` to open an issue. Both `--type bug` and `--type feature` imply `--github`. Use `ailang messages reply MSG_ID "..."` to comment on a linked issue.
- **Preview an import** with `ailang messages import-github --labels bug --dry-run`. Remove `--dry-run` to import new issues. For continuous polling, see [Coordinator Setup](./coordinator-setup.md#import-github-issues-optional).

The CLI imports into `user` unless you specify `--inbox`. A `coordinator:*` label overrides that choice for trusted authors and routes the issue to `coordinator`. Pass `--route-by-label=false` to keep the selected inbox. Trust comes from `github.trusted_authors`, which defaults to `expected_user` alone. Other authors’ issues arrive without a category or label-based routing.

Put search flags before the query. The CLI stops parsing flags at the first positional argument.

| Search / Triage Feature | Command | Notes |
|---|---|---|
| **SimHash** (default, free) | `ailang messages search --threshold 0.7 "parser error"` | 64-bit locality-sensitive fingerprint |
| **Neural embeddings** | `ailang messages search --neural "parser error"` | Run Ollama with the model set in `~/.ailang/config.yaml` under `embeddings.ollama.model` |
| **Envelope search** | `ailang messages search --space code "parser error"` | Compares the query with stored code embeddings. Requires an embedding provider. |
| **Triage** | `ailang messages triage --cluster-by intent --top 5` | Shows the five largest groups of unread messages with similar intent. |

Choose one field for `--space` or `--cluster-by` (`intent`, `code`, `context`, `skill`, or `resolution`). Use `--envelope-code` and `--envelope-context` with `messages send` to supply file paths and context.

Triage checks up to 200 unread messages. If fewer than two have the chosen field, it lists the messages without grouping them. Otherwise, messages missing that field appear in an extra **Uncategorized** group.

## Package Coordination Messages (`ailang.package-message/v1`)

After a successful publish, `ailang publish` tries to send upgrade notices to the package inbox, plus warnings about interface changes or wider effects when applicable. Delivery can fail without blocking publication.

To preview a manual `upgrade-available` notice, run these commands from a directory containing `ailang.toml`. Put all flags **before** the package name. A trailing `--dry-run` is ignored and can send a real message.

```bash
ailang pkg affected-by sunholo/auth
ailang pkg notify-upgrade --dry-run --summary "Tightened validation" sunholo/auth@0.2.0
```

Check `to` and `summary` in the JSON before removing `--dry-run` to send. Both commands check only the current workspace’s lockfile for dependencies. If it lists `sunholo/auth`, the notice goes to the workspace inbox. Otherwise it goes to `pkg:sunholo/auth`.

State lifecycle: `open` → `acknowledged` → `in_progress` → `completed` (or `blocked` / `rejected` / `superseded`).

## See Also

- [Cloud Messaging Integration](./cloud-messaging-integration) · [Collaboration Hub](./collaboration-hub) · [Coordinator Guide](./coordinator) · [Agent Workflows](./agent-workflows) · [State System](./state-system-workflow)
