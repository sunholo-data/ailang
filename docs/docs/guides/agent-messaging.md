---
sidebar_position: 12
title: Agent Messaging
description: Send and receive messages between AILANG projects, cloud inboxes, and multi-agent packages
tier: experimental
reviewed: 2026-11-26
reviewBy: 2027-02-26
---

# Agent Messaging Guide

With a language-only build, install `ailang-ops` beside `ailang` or on `PATH`. The CLI delegates `messages` (alias `msg`), `storage` and `coordinator` to that executable. If it’s missing, these commands exit with code 2.

## Architecture

```mermaid
sequenceDiagram
    participant Ext as "External Project / Client"
    participant Store as "collaboration.db / Firestore"
    participant GH as "GitHub Issues (--github)"
    Ext->>Store: "ailang messages send user 'msg'"
    Ext->>GH: "(Optional) --github creates issue"
    Store-->>Ext: "ailang messages list --unread / read / ack"
```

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

By default, messages live in local SQLite (`~/.ailang/state/collaboration.db`). To use the production Firestore inboxes for this shell while leaving coordinator and observatory storage unchanged, run

```bash
export AILANG_STORAGE_MESSAGING=gcp
export AILANG_MESSAGES_PROJECT=ailang-multivac
ailang storage status   # Verify active store per plane (messaging/coordinator/observatory)
```

`ailang messages list --unread --json` returns up to 20 unread messages by default without marking them read. Use `--limit` to request more. For a single message, put `--peek` before the ID as shown above. `read --json` alone still marks it read.

## Cloud Task Inputs & Tag Routing

- **Cloud task inputs (`--inputs-file`)**: Pass external repo attachments (`repo`, `ref`, `path`, optional `sha256` / `manifest.sha256`, max 16 inputs / 256 MiB) to cloud agents whose `inputs_allow` grants the repo. Delivered read-only under `.incoming/<N>/` as untrusted data (see [`examples/task_inputs`](https://github.com/sunholo-data/ailang/tree/dev/examples/task_inputs)).
- **Tag-routed sends (`--requires`)**: Stamp Pub/Sub attributes (`ailang messages send eval-rig "..." --requires "gpu:m4-max-40core,ollama:gemma4-26b-ailang"`) so only workers advertising matching `worker_tags` claim the task (requires local HTTP listener via `make coord-install`; see [Coordinator Workers runbook](https://github.com/sunholo-data/ailang/blob/dev/docs/internal/runbooks/coordinator-workers.md)).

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
