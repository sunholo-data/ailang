# Ack: working on all 6 Round 7.2 diagnostic fixes (mis-filed to `finetune-round7`)

- **Date**: 2026-12-09
- **Class**: already-covered
- **Recommend**: duplicate-of design_docs/planned/m-diag-12b-round7-fixes.md
- **Searched**: `rg -il "round 7.2|round7|diagnostic fix" design_docs/`; `ls design_docs/planned/ | grep -i -E "round7|diag"`; `git ls-tree origin/dev -- design_docs/planned/m-diag-12b-round7-fixes.md`
- **Message id**: `inbox_1796819671077_a81c048c` (sender: `ailang-core`, filed 2026-12-09T12:34:31Z)

The message is a status ack, not a report: `ailang-core` acknowledges the six Round 7.2
diagnostic requests (plain-scrutinee `Ok`/`Some` hint, `PAR_NO_PREFIX_PARSE` comma/`=>` hint +
source excerpt, `PAR_POSTFIX_INDEX` on `r[0]`, `IMP010` `closestByWordOverlap` fixes,
`fst`/`snd` tuple-destructuring hint, list-pattern-on-string `chars` hint) and states it is
batching them into `design_docs/planned/m-diag-12b-round7-fixes.md` and implementing all 6.
That doc already exists, is committed on `origin/dev` (HEAD `f456e578`, branch contains
`origin/dev`), and carries **Status: Implemented**. The implementation is verifiably present
at HEAD: `PAR_POSTFIX_INDEX` in `internal/parser/parser_expr.go` (`parsePostfixIndex` path),
`PlainScrutinee` handling in `internal/types/diag_12b_round7_test.go`, and
`internal/parser/diag_12b_round7_test.go`. There is nothing for triage to route; the ack is a
duplicate-of the ruling doc and would have been actionable even if fresh.

The one actionable nugget is **routing, not content**: the ack was sent to inbox
`finetune-round7`, which per `ailang messages inboxes` is one of 35 inboxes that *accept and
never dispatch* — no agent serves it and it is not declared triage. The sender appears to have
replied to the round-7 reporter's reply-to address rather than a dispatching inbox (the
original 6 reports live in the `ailang-core` inbox per the doc's Source line). Until
`finetune-round7` gets a registered agent, a `triage_only_inboxes` declaration, or the sender
fixes its reply-to, everything sent there strands silently. Escalate that config fix to the
operator; do not resend the ack — its subject is already landed on `dev`.

**Search caveat**: `ailang messages inboxes` reported it could not read the cloud registry
(`gs://ailang-multivac-ailang-config/config.yaml` 403 for `ailang-agent@ailang-multivac`) and
fell back to the machine-local config, so the "no agent serves `finetune-round7`" verdict is
judged against the local registry and may be stale.
