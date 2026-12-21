# ADR-003: Open-Source vs. Closed-Source Boundary (Open-Core Architecture)

**Status**: Proposed (for Mark's review; attribution hygiene applied immediately)
**Date**: 2026-12-21
**Owner**: Mark Edmondson / Holosun ApS
**Related**: [m-platform-split.md](../planned/v1_1_0/m-platform-split.md), [PROGRAM.md](../PROGRAM.md), [LICENSE](../../LICENSE), [NOTICE](../../NOTICE)

---

## Context

Today `sunholo-data/ailang` is a single public Apache-2.0 monorepo holding both the **AILANG programming language** and the **operational platform, cloud control plane, autonomous fleet, and R&D workflows** built around it.

Measured in [m-platform-split.md](../planned/v1_1_0/m-platform-split.md) and a repository file survey on 2026-12-21:

- **Language side (`L`, ~248k prod LOC, 105 packages):** compiler, type checker, row-polymorphic effects & budgets, tree-walking evaluator, bytecode VM, Z3 SMT verifier, WASM runtime, formatter, REPL, LSP, `pkg` client, local `serve-api`, `std/`, `examples/`, `prompts/`, and website docs.
- **Internal / operational tier (`T` + `X`, ~166k–186k prod LOC, 36–40% of the binary, +120k test LOC):** coordinator daemon, cloud observatory/OTel ingestion, multi-agent executors, mission loops, OAuth/secret-approval gateways, credit guards, Firestore/PubSub message plane, Cloud Run Dockerfiles (`docker/`, `deploy/`, `executor_oauth/`), `missions/`, and `tools/launchd/`.
- **Internal R&D and diaries:** `design_docs/` (~5,266 files, including mission bookkeeping diaries, internal triage logs, and competitive notes) and `tools/finetune/` (dataset mix scripts, on-policy distillation pipelines).

Putting everything in one public Apache-2.0 repo creates three problems:

1. **Missing attribution hook:** Until this ADR, `sunholo-data/ailang` had no root `NOTICE` file (Apache-2.0 §4(d)), and `LICENSE` still carried bracketed boilerplate (`Copyright [2025] [Holosun ApS]`). Without `NOTICE`, derivative commercial redistributions have minimal attribution visibility.
2. **No commercial boundary:** Enterprise value-add — hosted multi-tenant execution, approval/governance controls, credit/policy enforcement, fleet orchestration, and confined agent workspaces — is currently entangled in the public language repo instead of sitting cleanly in commercial repositories (**AILANG Cloud** / **AILANG World**).
3. **Unnecessary R&D exposure & contributor noise:** Exposing 186k LOC of internal fleet ops, 5,000+ operational diaries, and fine-tuning recipes adds zero adoption value for language users while inflating binary dependencies (91 vs. ≤45 Go modules), Dependabot noise, and the surface area for third parties to mine internal operational work.

This is not urgent while external adoption is still early, but setting the boundary now prevents further entanglement and ensures new commercial/enterprise features land in the right repository from day one.

---

## Decision

Adopt an **Open-Core** model with two clear tiers:

1. **Keep the AILANG language & local developer toolchain permissively open source (Apache-2.0 + root `NOTICE`):**
   - Do **not** switch the language itself to AGPL, BSL, or a non-commercial license. Early language adoption requires zero legal friction for developers, enterprises, and benchmark harnesses.
   - Maintain a root `NOTICE` file (Apache-2.0 §4(d)) and trademark notice so derivative works must retain Holosun ApS / AILANG attribution.

2. **Place enterprise control-plane, hosted execution, autonomous fleet ops, and proprietary R&D pipelines in private commercial repositories:**
   - **AILANG Cloud** (proposed new private Go repo: `sunholo-data/ailang-cloud`, alongside existing private Terraform infra in `sunholo-data/ailang-multivac`): hosted multi-tenant executor & MCP gateway, OAuth/secret-approval flows (`executor_oauth/`, `deploy/claude-credit-gateway`), coordinator daemon, Firestore/PubSub control plane, Observatory/OTel analytics, cloud registry validator/cascade, and enterprise audit/RBAC.
   - **Internal Ops & R&D** (either inside `sunholo-data/ailang-cloud` or a dedicated private `sunholo-data/ailang-ops` repo): autonomous mission loops (`missions/`, `tools/launchd/`), internal mission diaries/triage bookkeeping, competitive landscape notes, and proprietary fine-tuning training pipelines (`tools/finetune/`). Public language RFCs, model cards, published weights, and reproducible benchmark methodologies remain public when they drive adoption.

3. **Keep `sunholo-data/ailang-world` under an explicit open-core boundary (decision pending):**
   - `ailang-world` is currently public as a local-first semantic operating environment. Two viable options once it approaches enterprise readiness:
     - **Option W1 (Recommended — Open-Core World):** Keep the local single-user World kernel open source (drives AILANG transaction-language adoption), and put multi-tenant team governance, cloud-hosted confined episodes, SSO/RBAC, and enterprise compliance trails into private `ailang-cloud`.
     - **Option W2 (Commercial World):** Keep `ailang-world` itself private/commercial while `ailang` stays Apache-2.0.

---

## Four-Bucket Placement Rubric

Use this table whenever deciding where a new package, tool, or doc belongs:

| Bucket | Examples | License / Repo | Rationale |
| --- | --- | --- | --- |
| **1. Language core & local DX** | Parser, types, effects/budgets, evaluator, bytecode VM, Z3 verifier, WASM, LSP, formatter, REPL, `pkg` client, local `serve-api`, `std/`, `examples/`, `prompts/`, website docs | **Public Apache-2.0** (`sunholo-data/ailang`) | Core adoption engine; must be frictionless to install, embed, and benchmark. |
| **2. Public benchmarks & showcases** | Benchmark methodology, third-party benchmark converters, published leaderboards, `ailang-packages`, `ailang-parse`, `ailang-demos`, `ailang_bootstrap`, `stapledons-godot` | **Public Apache-2.0** (respective public repos) | Differentiator and proof of value; keep raw internal fleet transcripts out of the main repo. |
| **3. Enterprise / Cloud / Fleet Ops** | Hosted executor MCP, OAuth & secret approvals, credit gateways, multi-tenant Observatory, Firestore/PubSub coordinator, cloud registry cascade, `docker/`, `deploy/`, `missions/`, `tools/launchd/` | **Private / Commercial** (`sunholo-data/ailang-cloud` + `ailang-multivac`) | Enterprise value-add and operational moat; imports public `ailang` as a library/binary dependency. |
| **4. Internal R&D & Strategy** | Operational mission diaries (`fleet-mission*.md`, `symbiosis-mission*.md`), internal triage/strategy notes, proprietary dataset-mix & distillation scripts (`tools/finetune/`) | **Private** (private ops/R&D repo) | Protects R&D edge and keeps the public repo clean and legible for external contributors. |

---

## Migration Path (Non-Disruptive)

> **Legal note:** Code already published in public git history under Apache-2.0 remains Apache-2.0 at those historical commits. This boundary governs **new work immediately** and cleanly migrates the existing ops tier once the technical seam is cut — without trying to retroactively re-license historical commits.

1. **Phase 0 — Attribution hygiene (done in this commit):**
   - Add root [NOTICE](../../NOTICE) for Apache-2.0 §4(d) attribution.
   - Clean up placeholder brackets in [LICENSE](../../LICENSE).
2. **Phase 1 — Stop adding new private-tier work to `sunholo-data/ailang` (zero migration cost):**
   - Create private `sunholo-data/ailang-cloud` when the next Cloud/enterprise feature starts (or stage new private ops/R&D work there).
   - Keep new mission diaries, strategy memos, and fine-tuning recipes out of the public repo; keep public language RFCs in `design_docs/planned/`.
3. **Phase 2 — Cut the technical seam (`m-platform-split.md` M0–M3):**
   - Cut the 4 package edges (`ai/openai → riglock`, `ai/ollama → riglock`, `docsearch → messaging`, `apiserver → feedback`) and 8 `cmd/ailang` imports identified in [m-platform-split.md](../planned/v1_1_0/m-platform-split.md).
   - Consolidate the D-64 Internal tier behind `internal/ops/` and gate the language-only binary (`-tags ailang_lang`, ≤45 third-party Go modules).
4. **Phase 3 — Extract `internal/ops/` to private `sunholo-data/ailang-cloud`:**
   - Move `internal/ops/`, `deploy/`, `docker/`, `executor_oauth/`, `missions/`, and `tools/launchd/` into `sunholo-data/ailang-cloud`, importing public `github.com/sunholo-data/ailang` via its stable public/CLI/embed boundaries (`internal/embed` or `ailang` binary).
   - Keep `sunholo-data/ailang-multivac` as the private GCP/Terraform deployment repository consuming `ailang-cloud` images.

---

## Consequences

- **Positive:** Clear, enforceable attribution via Apache-2.0 `NOTICE`; clean open-core commercial path for AILANG Cloud and AILANG World; smaller language binary and dependency tree once `m-platform-split` lands; far less internal noise in the public repo.
- **Trade-offs:** Cross-repo coordination between `ailang` and `ailang-cloud` once Phase 3 lands (mitigated by keeping the seam narrow — CLI + `pkg/embed` — as already designed in `m-platform-split.md`).
- **Open decision for Mark:** Confirm **Option W1 vs. Option W2** for `sunholo-data/ailang-world`, and whether to create `sunholo-data/ailang-cloud` now or wait until Phase 2 (`m-platform-split` M0–M3) lands.
