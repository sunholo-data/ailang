# std/env getEnv results are traced verbatim — env secrets leak into traces despite a documented on-by-default redaction

- **Date**: 2026-12-06
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `grep -ril "redact" design_docs/`, `grep -il "TRACE_VALUES" design_docs/ docs/`, `grep -il "string<secret>" design_docs/ docs/`, `grep -rn "getEnv" design_docs/`, `grep -rln "getSecretEnv|secret.*allowlist" design_docs/ docs/`; closest hits `m-trace-label-aware`, `m-secret-effect-*`, triage `gcp-project-ambient-trace-export.md` — none rules on this
- **Estimate**: n/a (design-doc)

**Verified independently** on a different HEAD (local binary `v1.0.0-rc.4`, commit `a3572ea`; report was `bc34dd7b4`): the repro leaks 1 verbatim copy of `REPRO_TOKEN=canary-1234567` at the default tier via `--emit-trace jsonl`, in the event `{"effect":"Env","op":"getEnv","args":["REPRO_TOKEN"],"result":"Ok(\"canary-1234567\")"}`. The `string<secret>` binding annotation does not help because it labels the binding, not the producer: the M-TRACE-LABEL-AWARE mechanism (`internal/types/ifc_trace_sites.go`, `noteTraceSite`) marks call sites whose argument/result *types* carry labels, and `getEnvOr` returns plain `string` — the label arrives one line later, at the `let`.

**The finding that escalates this from "missing feature" to "broken documented guarantee":** the redaction machinery already exists and is claimed to be on by default, but is dead code. `internal/effects/redact.go` has `RedactEnvValue`/`RedactErrorMessage` (name-pattern based: key/secret/token/password/credential), `redactionEnabled = config.RedactEnv()` defaults on, `std/env.ail`'s `getEnv` doc comment says "Redaction enabled by default (AILANG_REDACT_ENV=off to disable)", and `docs/docs/reference/env-vars.md:64` repeats it — yet `grep` for any of those functions across `internal/` and `cmd/` finds **zero call sites outside `redact.go` and its tests**. `envGetEnv` (`internal/effects/env.go`) returns the raw value; `internal/effects/ops.go` records it via `RenderTraceValue` with a single special case, `effectName == "Secret"` → `redactedSecretMarker`. This is the same pattern m-trace-label-aware documented for `std/secret.ail` (P0: a user following the documentation exactly still writes their credential to the trace), except here the false claim is in `std/env.ail` itself.

Partially answers the report's "not verified" item: `internal/runner/run.go` (the `!noTrace && emitTrace == "" && telemetry.OTLPTracesEnabled()` branch) attaches a trace collector when OTLP export is configured even without `--emit-trace`, so on fleet machines (this one exports `OTEL_EXPORTER_OTLP_ENDPOINT`) the leak surface extends to default runs. The OTEL *span-attribute* surface is separate and already has a triage row (`gcp-project-ambient-trace-export.md`).

Three acceptable remedies, none dominant — hence design-doc, not direct-fix:
1. **Wire the existing pattern-based `RedactEnvValue` into the trace path** (either in `envGetEnv` or next to the `Secret` special case in `ops.go`). Smallest change; makes the existing doc claim true; but name-pattern heuristics miss innocently-named vars carrying secrets.
2. **A labelled read (`getSecretEnv -> string<secret>`)** reusing the shipped M-TRACE-LABEL-AWARE label scope — principled and consistent with `std/secret`, but requires programs to opt in, so the false default-tier claim still needs fixing.
3. **Redact all Env results by default with an allowlist for non-sensitive names** — safest default, but changes what traces show for ordinary config vars (`HOME`, `PATH`), a semantics/observability trade.

Regardless of which remedy, an M0-style immediate doc correction (as m-trace-label-aware did for `std/secret.ail`) should ship first: `std/env.ail` and `env-vars.md` currently state a guarantee the runtime does not provide.

**Impact confirmed**: the PLE long-horizon harness (`design_docs/planned/v1_1_0/m-eval-long-horizon-ple.md`, sunholo/mcp_client PR #222) reads a World session token from env; long-running agents are exactly whose traces get kept and shipped. Workaround `AILANG_TRACE_VALUES=off` works but also destroys all trace observability.
