### Fixed — coordinator handoffs no longer read as "redo the previous stage"

- A handoff now says, before quoting it, that the chain's original request is background and that earlier stages have already done what it asked. The request is now the last thing in the envelope. Before this, an imperative re-plan request reached sprint-executor as its only instruction; on 2026-11-30 the executor re-planned in 4 minutes, wrote no code, and handed the non-sprint to the evaluator (task-6d614744).
- `rootRequestOf` strips the old "Previous work has been approved. Please continue." trailer, which had been re-quoted into the root request at every stage.
