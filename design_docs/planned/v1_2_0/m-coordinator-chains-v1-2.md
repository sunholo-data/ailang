# M-COORDINATOR-CHAINS-V1-2: Chains PR linkage, title & attended-session capture; per-dispatch `allowed_models`; blob task attachments & image-returning `ailang_read`

**Status**: Planned
**Target**: v1.2.0
**Priority**: P1 (High — unblocks Daneel routing, model selection, and multimodal plane inspection)
**Estimated**: 8–10 days (3 d chains schema/PR/title/attended-sessions + Firestore mirror; 1.5 d per-dispatch model + `allowed_models`; 3–4 d blob attachments + `models.yml` modality + pi `ailang_read` image block; 1–1.5 d gates, tests, docs)
**Dependencies**: Builds on [m-feature-provenance-chains.md](../m-feature-provenance-chains.md), existing git-repo `TaskInput` substrate (`internal/messaging/task_inputs.go`, `internal/coordinator/task_inputs.go`, schema v1.10.0), `internal/observatory/migrate_v21.go` (CurrentSchemaVersion=21), and `cmd/ailang/normalize_args.go`.
**Change class**: **Control-plane schema & security-boundary change** (`internal/observatory/`, `internal/storage/firestore/`, `internal/coordinator/`, `internal/messaging/`, `internal/policytool/`, `cmd/ailang/`). Quorum review recommended before sprint planning.

**Source**: GitHub issues `#2609`, `#2607`, and `#1307` (`sunholo-data/ailang`), filed by `daneel` maintainers. Cross-referenced triage rows:
- [chains-pr-linkage-status-title-attended-sessions.md](../ailang-core-triage/chains-pr-linkage-status-title-attended-sessions.md) (`#2609`)
- [task-input-attachments-and-image-read.md](../ailang-core-triage/task-input-attachments-and-image-read.md) (`#1307`)

## Problem Statement

Three `daneel` requests expose gaps across the Coordinator, Messaging, and Observatory/Chains control plane — **updated against HEAD `7de37dd72`**, where two related pieces from older triage notes have already landed:

1. **Issue `#2609` — Chains lack title, PR linkage, PR-driven status, and attended-session chains.**
   - `ExecutionChain` (`internal/observatory/models_chains.go:40-70`) and `execution_chains` (`internal/observatory/schema_chains.sql:6-33`, migrated through `CurrentSchemaVersion = 21` in `internal/observatory/migrate.go:19`) carry `github_repo` and `github_issue_number` only — **no** `title`, **no** PR number/URL, and **no** PR-derived status.
   - `internal/observatory/chain_reconcile.go` only abandons stranded chains (`AbandonChain` writes `status = 'abandoned'` and `reason`, added in `migrate_v19.go:20`); nothing links or reconciles a chain against its GitHub PR (unlike `internal/coordinator/pr_reconcile.go`, which maps task status → PR merge/close verdict).
   - Attended Claude Code sessions land in `sessions` / `session_tools` via `scripts/hooks/coordinator_hook.sh` and `internal/observatory/store_sessions.go:54-60` (with correlation IDs when `AILANG_*` env vars are set), **but** interactive sessions without an existing chain never create an `execution_chains` row, so they are invisible in `ailang chains list`.
   - **Already fixed on HEAD (not re-scoped here)**: The interspersed `--remote` flag drop described in the September triage row (`chains-pr-linkage-status-title-attended-sessions.md`) is **already resolved** via `parseNormalizedFlags` (`cmd/ailang/normalize_args.go:30,130`) across `chains.go`, `chains_chat.go`, `chains_diagnostics.go`, `chains_diff.go`, `chains_find.go`, `chains_import.go`, `chains_live.go`, `chains_post.go`, `chains_stats.go`, `chains_tree.go`, `eval_chains.go`, `eval_saturation.go`, and `eval_trend.go` (V4).

2. **Issue `#2607` — No per-dispatch model selection bounded by `allowed_models`.**
   - `AgentConfig` (`internal/coordinator/agent_registry.go:102-223`) supports a single pinned `model:` (`Model string`) or a `role:` resolved via `ResolveModelChain` (`internal/coordinator/retry_chain.go:115-144`), with `ResolveModel` (`internal/coordinator/model_resolution.go:38-51`) taking the head.
   - There is **no** `allowed_models` allowlist on `AgentConfig` and **no** per-message/per-dispatch `model` override field on `InboxMessage` (`internal/messaging/inbox.go:18-44`) or `TaskRecord` (`internal/coordinator/store.go:10-100`) (V5). Dispatchers must therefore either clone agent configs per model or run every task on one fixed model.

3. **Issue `#1307` — No blob task attachments, no model vision modality, and text-only `ailang_read`.**
   - **Already shipped for Git inputs (not duplicated)**: Schema v1.10.0 (`internal/messaging/schema_task_inputs.go:10-29`) and `TaskInput` (`internal/messaging/task_inputs.go:19-25`, `internal/coordinator/task_inputs.go:12-36`, `cmd/ailang/messages_task_inputs.go:9-22`, `--inputs-file` at `cmd/ailang/messages_send.go:27`) already support **git repo/branch/path** inputs bounded by `AgentConfig.InputsAllow` (cloud-only, enforced at `internal/coordinator/daemon_tasks_exec.go:181-188`).
   - **Still missing**:
     - No file/blob attachment flag (`--attach`) on `ailang messages send` (`cmd/ailang/messages_send.go`); the legacy SQLite `attachments` table was dropped in schema v1.6.0 (`internal/messaging/schema.go:14,69,228-230`). `internal/messaging/image_extractor.go` only handles GitHub-URL images in issue markdown.
     - No structured `input_modalities` / `vision` field in `modelreg.ModelConfig` (`internal/modelreg/models.go:17-43`) or `internal/modelreg/models.yml` (vision only appears in free-text `description`/`notes`, V8).
     - `ailang_read` (`cmd/ailang/pi_assets/ailang-exec.ts:303-305,375-395`, mirrored at `internal/executor/pi/profile_assets/ailang-exec.ts:390`) and `internal/policytool/fs_ops.go:36` return `{type: "text", text: JSON.stringify(payload)}` only — image bytes cannot be inspected as an image content block in pi's `ailang_only` lane.

## Goals

1. **Readable, PR-linked chains (`#2609`)**: Every chain carries optional `title`, `repo` (reusing `github_repo`), and PR links (supporting 0..N PRs across retries/stacked PRs), with deterministic PR-status reconciliation that never rewrites historical `abandoned` verdicts silently.
2. **Opt-in attended session capture (`#2609`)**: Interactive Claude Code sessions create `source_type = "attended_session"` chains cleanly without flooding default `ailang chains list` views.
3. **Bounded per-dispatch model selection (`#2607`)**: Callers can request a model per message/dispatch, enforced fail-loud against the target agent's trusted `allowed_models` registry grant.
4. **Safe, bounded blob attachments & vision inspection (`#1307`)**: Callers can attach images/PDFs (`--attach`), stored as content-addressed artifact refs (not bloated Firestore docs), materialized read-only outside the git tree, gated against model `input_modalities` at dispatch, and returned as image content blocks by pi's `ailang_read`.

## Non-Goals

- Re-fixing interspersed `--remote` CLI flags (already shipped via `parseNormalizedFlags`).
- Replacing git-based `TaskInput` (`--inputs-file`, `inputs_allow`); blob attachments complement it as a separate field.
- Backfilling fake `title`, PR, or `completed`/`failed` verdicts onto historical stranded chains.
- Allowing external/untrusted senders (`public-feedback` / unauthenticated API) to push arbitrary blob attachments into privileged agents without explicit agent opt-in.

## Design Options

### Part A — `#2609` PR linkage & status

| Option | Approach | Pros | Cons | Verdict |
|---|---|---|---|---|
| A1 | Single `github_pr_number` / `github_pr_url` column pair on `execution_chains` | Simple query | Cannot represent retries or stacked PRs from one chain | Rejected as sole store |
| A2 | **Denormalized primary PR columns on `execution_chains` (`github_pr_number`, `github_pr_url`, `github_pr_state`) + `chain_prs` link table (SQLite v22 + Firestore subcollection/array)** | Fast list reads (no join) **and** lossless 1:N PR history for retries/stacked PRs | Slightly more write logic | **Recommended** |

PR-status reconciliation choice:
- **Reconcile sweep (extending `chain_reconcile.go`)**, not poll-on-read: reads stay fast/offline and never hit GitHub rate limits. When a linked PR merges or closes, record `github_pr_state` (`open`/`merged`/`closed`) and `pr_merged_at`. For chains currently `active`/`pending_approval`, advance to `completed` (on `merged`) or `failed` (on `closed` with no other open/merged PR). For chains already `abandoned`, **preserve `status = 'abandoned'`** and record `github_pr_state = 'merged'` + a `reconciliation_note` (preserving `abandoned`'s invariant at `models_chains.go:20-25` while letting Daneel query PR-landed outcomes!).

### Part B — `#2607` Per-dispatch model selection

| Option | Approach | Pros | Cons | Verdict |
|---|---|---|---|---|
| B1 | Let message payload specify any model string | Flexible | Violates Explicit Authority / cost governance; arbitrary expensive model injection | Rejected |
| B2 | **Trusted `AgentConfig.AllowedModels []string` allowlist + optional `requested_model` on `InboxMessage` / `TaskRecord` / `messages send --model`** | Strict registry-enforced allowlist; empty `allowed_models` means only the pinned/role model is allowed (default-deny); recorded on task & stage | Requires one config field on agents that opt into multi-model dispatch | **Recommended** |

### Part C — `#1307` Blob attachment storage

| Option | Approach | Pros | Cons | Verdict |
|---|---|---|---|---|
| C1 | Re-enable SQLite `attachments` table with inline BLOBs (and inline Firestore docs) | Zero external storage | Hits Firestore 1 MiB doc limit; bloats `collaboration.db` | Rejected |
| C2 | **Content-addressed artifact blobs (GCS `gs://...` in cloud, `~/.ailang/state/attachments/<sha256>` locally) + lightweight `TaskAttachment` refs JSON array on `InboxMessage` / `TaskRecord`** | Keeps SQLite/Firestore tiny; matches existing cloud GCS artifact flow; deduplicates by SHA-256 | Requires GCS bucket permission in cloud dispatcher | **Recommended** |

## Solution Design

### 1. Data Model Changes

#### A. Observatory Chains — Schema v22 (`internal/observatory/migrate.go`, new `migrate_v22.go`, `schema_chains.sql`, `models_chains.go`)

Bump `CurrentSchemaVersion` from `21` to `22`. Additive SQLite DDL:

```sql
-- Title & primary PR projection on execution_chains (github_repo already exists)
ALTER TABLE execution_chains ADD COLUMN title TEXT DEFAULT '';
ALTER TABLE execution_chains ADD COLUMN github_pr_number INTEGER;
ALTER TABLE execution_chains ADD COLUMN github_pr_url TEXT DEFAULT '';
ALTER TABLE execution_chains ADD COLUMN github_pr_state TEXT DEFAULT ''; -- 'open' | 'merged' | 'closed' | ''

-- 1:N PR linkage (supports retries and stacked PRs)
CREATE TABLE IF NOT EXISTS chain_prs (
    chain_id TEXT NOT NULL REFERENCES execution_chains(id) ON DELETE CASCADE,
    stage_id TEXT REFERENCES chain_stages(id) ON DELETE SET NULL,
    github_repo TEXT NOT NULL,
    pr_number INTEGER NOT NULL,
    pr_url TEXT NOT NULL,
    pr_state TEXT NOT NULL DEFAULT 'open', -- 'open' | 'merged' | 'closed'
    is_primary INTEGER NOT NULL DEFAULT 0,
    linked_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP,
    PRIMARY KEY (chain_id, github_repo, pr_number)
);
CREATE INDEX IF NOT EXISTS idx_chain_prs_repo_num ON chain_prs(github_repo, pr_number);
```

Go struct additions (`internal/observatory/models_chains.go`):
- New source constant: `ChainSourceAttendedSession ChainSourceType = "attended_session"`.
- `ExecutionChain`, `ChainSummary`, `ChainCreateRequest`: add `Title string`, `GitHubPRNumber int`, `GitHubPRURL string`, `GitHubPRState string` (all `omitempty`).
- `ExecutionChain`: add `PRs []*ChainPR` (populated on read when stages/full details requested).
- Note on `title` source precedence (resolves triage ask (e)):
  1. Explicit `--title` / `ChainCreateRequest.Title`.
  2. Linked GitHub issue/PR title.
  3. Linked inbox message `Title`.
  4. First non-empty line of task/prompt content, rune-truncated to 120 chars.
- Note on `repo`: reuse existing `ExecutionChain.GitHubRepo`; for `attended_session`, populate from `git remote get-url origin` normalized to `owner/repo` (empty if no git remote — never guessed).
- Firestore mirror (`internal/storage/firestore/observatory_chains.go`, `observatory_chain_reads.go`, `observatory_chains_helpers.go`, `observatory_chains_reconcile.go`): mirror `title`, `github_pr_number`, `github_pr_url`, `github_pr_state`, and `prs` slice/subcollection on every converter (hand-written Firestore converters silently drop unlisted fields).

#### B. Coordinator Per-Dispatch Model — `#2607` (`internal/coordinator/`, `internal/messaging/`, `internal/storage/firestore/`)

- `AgentConfig` (`internal/coordinator/agent_registry.go`):
  ```go
  // AllowedModels bounds per-dispatch requested_model overrides.
  // Empty = no override permitted (only Model / Role chain allowed).
  AllowedModels []string `yaml:"allowed_models,omitempty" json:"allowed_models,omitempty"`
  ```
- `InboxMessage` (`internal/messaging/inbox.go`) and SQLite migration (v1.11.0 in `internal/messaging/schema_migrations.go`):
  - `RequestedModel string` (`json:"requested_model,omitempty"`, column `requested_model TEXT DEFAULT ''`).
- `TaskRecord` (`internal/coordinator/store.go`) and Firestore converters (`internal/storage/firestore/coordinator_convert.go`, `messaging_convert.go`):
  - `RequestedModel string` (`json:"requested_model,omitempty"`).
- `ResolveDispatchModel(agent *AgentConfig, requested string) ([]string, error)` (alongside `ResolveModel` / `ResolveModelChain` in `internal/coordinator/model_resolution.go` / `retry_chain.go`):
  1. `requested == ""` → delegate to existing `ResolveModelChain(agent)` verbatim (100% back-compat).
  2. `requested != ""` → validate `requested` against trusted `agent.AllowedModels` (matching either exact entry or canonical `modelreg` key/alias).
  3. Empty `AllowedModels` or not in list → return `ErrDispatchPermanent` naming `agent.ID`, `requested`, and `allowed_models` (fail-loud, never silently falls back to default model).
  4. Allowed → return `[]string{requested}` (single-element chain; no silent fallback to another model on transient failure when caller explicitly asked for one).

#### C. Task Input Attachments & Vision Read — `#1307` (`internal/messaging/`, `internal/coordinator/`, `internal/modelreg/`, `internal/policytool/`, `cmd/ailang/pi_assets/`)

- New canonical ref type in `internal/messaging/task_inputs.go` (alongside existing git `TaskInput`, **not** altering `TaskInput`):
  ```go
  type TaskAttachment struct {
      Name   string `json:"name"`             // sanitized basename only (no path separators)
      MIME   string `json:"mime"`             // verified MIME from allowlist
      Size   int64  `json:"size"`             // exact byte length
      SHA256 string `json:"sha256"`           // 64 lowercase hex chars
      URI    string `json:"uri"`              // gs://bucket/path or local file ref
  }
  ```
- SQLite `inbox_messages` (v1.11.0): `attachments TEXT DEFAULT '[]'`. Firestore converters mirror `attachments` (`[]TaskAttachment`).
- Model registry (`internal/modelreg/models.go` + `models.yml`):
  ```go
  InputModalities []string `yaml:"input_modalities,omitempty"` // e.g. ["text", "image"]; empty = ["text"] (safe default)
  ```
  - Helper `ModelConfig.SupportsVision() bool` returns true iff `"image"` is in `InputModalities`.
- Materialization (cloud & local parity):
  - Before agent start, verify SHA-256 and copy each attachment into `<workspace-parent>/inputs/<task-id>/<name>` (or read-only `.inputs/` outside git index, `0444`), never inside the tracked git tree so it cannot be accidentally committed.
  - Inject a compact manifest section in the task prompt listing each materialized path, MIME, and byte size.
- `policytool` & pi `ailang_read` (`internal/policytool/fs_ops.go`, `cmd/ailang/pi_assets/ailang-exec.ts`, `internal/executor/pi/profile_assets/ailang-exec.ts`):
  - For image MIME types (`image/png`, `image/jpeg`, `image/webp`, `image/gif`) within size cap, `policytool` `read` returns `{ok: true, content_type: "image", mime_type, base64, size_bytes}` (with existing `text` path untouched for non-images).
  - `ailang-exec.ts` emits `{ type: "image", data: res.base64, mimeType: res.mime_type }` in `content[]` when `res.content_type === "image"`, and keeps `{ type: "text", text: JSON.stringify(payload) }` for all other files.

### 2. CLI Surface Changes

- `ailang chains`:
  - `list`: add `--source attended_session` (default list **excludes** `attended_session` unless `--source attended_session` or `--include-attended` is passed, preventing interactive noise); add `--pr <num>` and `--repo <owner/repo>` filters; show `TITLE` and `PR` columns.
  - `view` / `tree`: display `title`, `github_repo`, primary PR, and all linked `chain_prs`.
  - `reconcile`: add `--prs` mode to sweep open/linked PRs via GitHub API and update `github_pr_state` (and advance non-abandoned chains).
  - New `ailang chains link-pr <chain-id> <pr-number|url> [--stage <stage-id>] [--primary]` to attach a PR manually or from coordinator completion / `gh pr create` hooks.
  - All subcommands already use `parseNormalizedFlags` (`cmd/ailang/normalize_args.go`), so interspersed `--remote` works automatically.
- `ailang coordinator`:
  - `agents list` (`cmd/ailang/coordinator_agents_list.go`): print `allowed_models` and `attachments_allow`.
- `ailang messages send` (`cmd/ailang/messages_send.go`):
  - `--model <name>`: sets `InboxMessage.RequestedModel`.
  - `--attach <path>` (repeatable): validates MIME/size/count, uploads blob (GCS in cloud mode, local content-addressed store in local mode), attaches `TaskAttachment` ref.

### 3. Security Boundaries

| Boundary | Rule (Fail-Closed / Default-Deny) |
|---|---|
| `allowed_models` (`#2607`) | Trusted config in `AgentConfig` (`agent_registry.go`) only — never writable via message payload. Empty `allowed_models` rejects **all** `requested_model` overrides with `ErrDispatchPermanent`. Unknown/unregistered model names in `allowed_models` fail config validation. |
| Attachment ingress (`#1307`) | Untrusted/external sources (`public-feedback`, unauthenticated feedback API) are **rejected** by default unless the target agent explicitly sets `attachments_allow: true` in trusted config. |
| Attachment size & count (`#1307`) | Max **8** attachments per message/task; max **10 MiB** per file; max **25 MiB** total per task. Excess fails loudly at ingress and again at dispatch. |
| Attachment MIME allowlist (`#1307`) | Sniffed magic bytes (not extension alone) must match `image/png`, `image/jpeg`, `image/webp`, `image/gif`, or `application/pdf`. SVG (`image/svg+xml`) and executables are rejected. |
| Attachment path safety (`#1307`) | `Name` is sanitized to basename matching `^[A-Za-z0-9._-]+$` (rejects `/`, `\`, `..`, NUL). SHA-256 verified before materialization; file written `0444` outside the git working tree (`O_NOFOLLOW` / no symlink traversal). |
| Vision dispatch gate (`#1307`) | When a task carries any `image/*` attachment and the resolved model has `!SupportsVision()` in `models.yml`, dispatch refuses with `ErrDispatchPermanent` ("task carries image attachment(s) but resolved model lacks image input modality") rather than silently dropping images. |
| `ailang_read` image cap (`#1307`) | `policytool` caps returned raw image payload at **5 MiB** (refuses larger with readable reason naming byte size); existing FS sandbox & symlink checks in `internal/policytool/fs_ops.go` apply unchanged. |
| Attended-session capture (`#2609`) | Hook continues writing locally via `scripts/hooks/coordinator_hook.sh` with explicit `source_type = "attended_session"`; `ailang_chain_id` env var continues to link into existing chains rather than spawning duplicates. |

## Implementation Plan

- **Phase 1 — `#2609`: Chains schema v22, PR linkage, title, attended sessions (3 d)**
  - Add `migrate_v22.go` and bump `CurrentSchemaVersion = 22` in `internal/observatory/migrate.go`; update `internal/observatory/schema_chains.sql`, `models_chains.go`, `store_chains.go`, `chain_reconcile.go`.
  - Mirror all new fields and `chain_prs` in `internal/storage/firestore/observatory_chains*.go` and `observatory_chain_reads.go`.
  - Add `ailang chains link-pr`, `--prs` reconcile flag, `--source` / `--include-attended` / `--pr` list filters, and `title`/`PR` display in `cmd/ailang/chains*.go`.
  - Wire coordinator completion & `scripts/hooks/coordinator_hook.sh` (`internal/observatory/api_sessions.go` / `store_sessions.go`) to create `attended_session` chains with normalized `github_repo` and truncated prompt title.
- **Phase 2 — `#2607`: `allowed_models` + per-dispatch `requested_model` (1.5 d)**
  - Add `AllowedModels` to `AgentConfig` (`internal/coordinator/agent_registry.go`) with config validation against `modelreg`.
  - Add `RequestedModel` to `InboxMessage`, `TaskRecord`, SQLite migration v1.11.0, and Firestore converters (`coordinator_convert.go`, `messaging_convert.go`).
  - Add `ResolveDispatchModel` in `internal/coordinator/model_resolution.go` / `retry_chain.go`; call from `internal/coordinator/daemon_tasks_exec.go`; add `--model` to `cmd/ailang/messages_send.go` and print `allowed_models` in `cmd/ailang/coordinator_agents_list.go`.
- **Phase 3 — `#1307`: Blob attachments, model vision modality, & image `ailang_read` (3–4 d)**
  - Add `TaskAttachment`, validators (count/size/MIME-sniff/basename/SHA-256), and SQLite `attachments` column (v1.11.0) in `internal/messaging/` + Firestore mirror.
  - Add `--attach` upload/ref plumbing in `cmd/ailang/messages_send.go` (GCS + local content-addressed store).
  - Add `InputModalities` + `SupportsVision()` in `internal/modelreg/models.go` and populate verified vision models in `internal/modelreg/models.yml`.
  - Add dispatch gate (`attachments_allow`, limits, vision check) in `internal/coordinator/daemon_tasks_exec.go` and read-only materialization in `cmd/ailang/coordinator_cloud.go` and local runner.
  - Extend `internal/policytool/fs_ops.go` (`read`) and both `ailang-exec.ts` assets (`cmd/ailang/pi_assets/ailang-exec.ts`, `internal/executor/pi/profile_assets/ailang-exec.ts`) to return pi image content blocks.
- **Phase 4 — Tests & verification (1–1.5 d)**
  - SQLite v21→v22 migration test; Firestore round-trip tests ensuring zero dropped fields.
  - `ResolveDispatchModel` allowlist / default-deny tests.
  - Attachment security tests: spoofed MIME, path traversal, oversized file, external-sender refusal, SHA-256 mismatch, text-only model refusal, `ailang_read` image block emission.

## Acceptance Criteria

- [ ] Migrating a v21 observatory DB to v22 adds `title`, `github_pr_number`, `github_pr_url`, `github_pr_state`, and `chain_prs` idempotently; existing chains keep their statuses and metrics.
- [ ] `ailang chains link-pr` links 1..N PRs to a chain (and optional stage); `ailang chains reconcile --prs` updates `github_pr_state` and advances `active`/`pending_approval` chains on merge without rewriting `abandoned` to `completed`.
- [ ] An interactive Claude Code session without `AILANG_CHAIN_ID` creates an `attended_session` chain with `github_repo` and `title`; default `ailang chains list` hides it unless `--include-attended` or `--source attended_session` is passed.
- [ ] `ailang messages send <inbox> --model <m>` succeeds iff `<m>` is in the target agent's `allowed_models`; empty `allowed_models` or disallowed `<m>` fails with `ErrDispatchPermanent` and zero execution.
- [ ] `ailang messages send <inbox> --attach shot.png` stores a SHA-256-addressed blob ref, materializes it read-only outside the git tree in both cloud and local executors, and refuses text-only models at dispatch.
- [ ] `ailang_read` on a PNG/JPEG ≤ 5 MiB inside the sandbox returns a pi `{type: "image", data, mimeType}` block; files > 5 MiB or outside the sandbox fail with a readable refusal.
- [ ] All Firestore converters round-trip `title`, `github_pr_*`, `chain_prs`, `requested_model`, and `attachments` without silent drops.

## Risks

| Risk | Impact | Mitigation |
|---|---|---|
| Hand-written Firestore converters silently drop new fields (`store.go:45-48`) | High | Add explicit Firestore round-trip tests for every new field in `observatory_chains_test.go` and `task_inputs_test.go`. |
| Attended sessions flood `ailang chains list` | Medium | Filter out `attended_session` by default; expose `--include-attended` and `--source attended_session`. |
| `chain_prs` reconcile hits GitHub rate limits | Medium | Reconcile only `open` PRs on chains updated within a bounded window; respect conditional ETags / `gh` backoff. |
| Duplicated `ailang-exec.ts` assets drift (`cmd/ailang/pi_assets/` vs `internal/executor/pi/profile_assets/`) | Medium | Update both copies in the same commit and assert byte equality in tests. |
| `models.yml` `input_modalities` missing on a vision model causes false dispatch refusal | Medium | Backfill `input_modalities: [text, image]` for verified vision models during Phase 3; empty safely defaults to `[text]` (fail-closed beats silent image drop). |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Allowlist check, SHA-256 verification, and PR status transitions are deterministic and auditable |
| A2: Replayability | +1 | `chain_prs`, `title`, `requested_model`, and content-addressed `TaskAttachment` refs make runs reproducible |
| A3: Effect Legibility | 0 | No language effect changes |
| A4: Explicit Authority | +2 | Default-deny `allowed_models`, opt-in `attachments_allow`, and sandboxed read-only materialization |
| A5: Bounded Verification | +1 | Hard count/size/MIME caps, magic-byte sniffing, and `models.yml` modality gate |
| A6: Safe Concurrency | 0 | Conditional SQL/CAS updates preserve existing reconciliation safety |
| A7: Machines First | +1 | Structured `chain_prs`, PR states, `requested_model`, and native image content blocks for agents |
| A8: Minimal Syntax | 0 | Zero language syntax changes |
| A9: Cost Visibility | +1 | Per-dispatch model recorded; `attended_session` chains surface previously hidden interactive spend |
| A10: Composability | +1 | Complements existing git `TaskInput` and reuses `parseNormalizedFlags` |
| A11: Structured Failure | +1 | Fail-loud `ErrDispatchPermanent` on disallowed model, unsafe attachment, or text-only vision mismatch |
| A12: System Boundary | +1 | Read-only materialization outside git tree; magic-byte check at ingress boundary |

**Net Score: +10** ✅ Proceed to quorum/sprint planning.

### Hard Violation Check

- [x] A1 (Determinism): content-addressed attachments and explicit PR reconcile rules
- [x] A3 (Effects): no language effect-system changes
- [x] A4 (Authority): trusted registry owns `allowed_models` and `attachments_allow`
- [x] A7 (Machines First): machine-readable PR linkage, titles, and image content blocks

## References

- **Issues**: `#2609` (chains PR linkage/status/title/attended sessions), `#2607` (per-dispatch model + `allowed_models`), `#1307` (task attachments + image read).
- **Triage rows**: [chains-pr-linkage-status-title-attended-sessions.md](../ailang-core-triage/chains-pr-linkage-status-title-attended-sessions.md), [task-input-attachments-and-image-read.md](../ailang-core-triage/task-input-attachments-and-image-read.md).
- **Prior chains doc**: [m-feature-provenance-chains.md](../m-feature-provenance-chains.md).
- **Observatory & Firestore**: `internal/observatory/models_chains.go`, `internal/observatory/schema_chains.sql`, `internal/observatory/store_chains.go`, `internal/observatory/store_sessions.go`, `internal/observatory/chain_reconcile.go`, `internal/observatory/migrate.go`, `internal/observatory/migrate_v19.go`, `internal/observatory/migrate_v21.go`, `internal/storage/firestore/observatory_chains.go`, `internal/storage/firestore/observatory_chain_reads.go`, `internal/storage/firestore/observatory_chains_helpers.go`, `internal/storage/firestore/observatory_chains_reconcile.go`.
- **Coordinator & Messaging**: `internal/coordinator/agent_config.go`, `internal/coordinator/agent_registry.go`, `internal/coordinator/model_resolution.go`, `internal/coordinator/retry_chain.go`, `internal/coordinator/daemon_tasks_exec.go`, `internal/coordinator/store.go`, `internal/coordinator/task_inputs.go`, `internal/coordinator/pr_reconcile.go`, `internal/messaging/schema.go`, `internal/messaging/schema_task_inputs.go`, `internal/messaging/task_inputs.go`, `internal/messaging/inbox.go`, `internal/messaging/image_extractor.go`, `internal/storage/firestore/coordinator_convert.go`, `internal/storage/firestore/messaging_convert.go`, `internal/storage/firestore/task_inputs.go`.
- **Registry & Policy Tool**: `internal/modelreg/models.go`, `internal/modelreg/models.yml`, `internal/policytool/policytool.go`, `internal/policytool/fs_ops.go`, `cmd/ailang/pi_assets/ailang-exec.ts`, `internal/executor/pi/profile_assets/ailang-exec.ts`.
- **CLI & Hooks**: `cmd/ailang/chains.go`, `cmd/ailang/normalize_args.go`, `cmd/ailang/messages_send.go`, `cmd/ailang/messages_task_inputs.go`, `cmd/ailang/coordinator_cloud.go`, `cmd/ailang/coordinator_agents_list.go`, `scripts/hooks/coordinator_hook.sh`.

## Verification Log

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | `ExecutionChain` and `schema_chains.sql` have no `title` or PR number/URL/state columns | Read `internal/observatory/models_chains.go:40-70`, `internal/observatory/schema_chains.sql:6-33`; grep `github_pr\|pr_number\|pr_url\|title` across `models_chains.go`, `schema_chains.sql`, `store_chains.go` | **Confirmed** — 0 hits |
| V2 | Latest observatory schema version is `21`; `execution_chains.reason` was added in `migrate_v19.go` | Read `internal/observatory/migrate.go:19`, `internal/observatory/migrate_v21.go:1-34`, grep `ALTER TABLE execution_chains` | **Confirmed** — v22 is the next free migration number |
| V3 | `ChainSourceType` has `github_issue`, `message`, `manual`, `eval_suite` — no `attended_session` | Read `internal/observatory/models_chains.go:29-36` | **Confirmed** |
| V4 | Interspersed `--remote` flag bug from triage row is **already fixed** on HEAD | Grep `parseNormalizedFlags` / `normalizeArgsForFlags` in `cmd/ailang/` | **Confirmed** — adopted in `chains.go`, `chains_chat.go`, `chains_diagnostics.go`, `chains_diff.go`, `chains_find.go`, `chains_import.go`, `chains_live.go`, `chains_post.go`, `chains_stats.go`, `chains_tree.go`, `eval_chains.go`, `eval_saturation.go`, `eval_trend.go` |
| V5 | No `allowed_models` / `model_override` / `requested_model` exists in `AgentConfig`, `InboxMessage`, or `TaskRecord` | Read `internal/coordinator/agent_registry.go:102-223`, `internal/messaging/inbox.go:18-44`, `internal/coordinator/store.go:10-100`; grep `allowed_models\|AllowedModels\|model_override` | **Confirmed** — only `Model` + `Role` exist (`retry_chain.go:115`) |
| V6 | Git-based `TaskInput` (`--inputs-file`, `inputs_allow`, schema v1.10.0) **already exists** on HEAD; blob attachments do not | Read `internal/messaging/task_inputs.go:19-25`, `internal/messaging/schema_task_inputs.go:10-29`, `internal/coordinator/task_inputs.go:12-36`, `cmd/ailang/messages_send.go:27` | **Confirmed** — legacy `attachments` table dropped in v1.6.0 (`internal/messaging/schema.go:14,69`) |
| V7 | `ailang_read` returns text-only JSON (`{type: "text", text: JSON.stringify(payload)}`) in both `pi_assets` copies | Read `cmd/ailang/pi_assets/ailang-exec.ts:303-305,375-395`, grep `case "read":` in `internal/policytool/policytool.go:153` and `internal/policytool/fs_ops.go:36` | **Confirmed** — both `cmd/ailang/pi_assets/ailang-exec.ts` and `internal/executor/pi/profile_assets/ailang-exec.ts` exist |
| V8 | `modelreg.ModelConfig` has no `vision` or `input_modalities` field | Read `internal/modelreg/models.go:17-43`; grep `vision\|input_modalities` in `internal/modelreg/` | **Confirmed** — vision appears only in free-text `description`/`notes` in `models.yml` |
| V9 | Existing `pr_reconcile.go` maps task status → PR merge/close verdict (not PR state → chain status) | Read `internal/coordinator/pr_reconcile.go:18-60` | **Confirmed** |
| V10 | `scripts/hooks/coordinator_hook.sh` and `internal/observatory/store_sessions.go` track sessions with optional `AILANG_*` correlation, not standalone chains | Read `internal/observatory/store_sessions.go:13-60`, `design_docs/planned/m-feature-provenance-chains.md:17-30` | **Confirmed** |

## Open Questions (for quorum / sprint planning)

1. For `chain_prs` reconciliation, should we reuse the existing GitHub App token / `gh` runner inside the coordinator Cloud Run job, or expose a daemon-side periodic sweep only?
2. For `allowed_models`, should matching accept models.yml friendly names, provider wire IDs (`vendor/model`), or canonicalize both via `modelreg.Resolve`? (Recommended: canonicalize both to `modelreg` key when known, exact string otherwise.)
3. Should local-mode `ailang messages send --attach` store blobs under `~/.ailang/state/attachments/<sha256>` directly, or require GCS when targeting a cloud inbox? (Recommended: GCS for cloud-lane targets, local store for local-lane targets; reject local `file://` refs on cloud dispatch.)
4. Do any non-pi executors (Claude CLI, Codex CLI) need an `ailang_read`-style image bridge? Current answer: no — both read image files natively from disk once materialized into the inputs directory.
