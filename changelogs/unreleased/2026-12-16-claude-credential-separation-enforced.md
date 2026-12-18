### Fixed — mission quota no longer runs the Claude CLI on the personal login

- The Anthropic quota reader's `claude -p /usage` fallback is removed. Since 2026-12-08 it
  stripped `CLAUDE_CODE_OAUTH_TOKEN` and ran the CLI on Mark's interactive login from launchd
  mission fires, where a refresh rotates the token his sessions share. That is the likely cause
  of the blanked `~/.claude/.credentials.json` on 2026-12-16. Subscription usage now reads
  `unknown` when the HTTP endpoint cannot answer, instead of borrowing the personal login.

### Added — credential separation is a test, not a note

- `TestNoMissionCodeRunsClaudeOnTheLogin` (`internal/mission/credential_separation_test.go`) fails
  if any code in `cmd/`, `internal/`, `tools/`, `scripts/` or `.claude/{hooks,skills}` removes
  `CLAUDE_CODE_OAUTH_TOKEN` from a child environment or runs `claude -p /usage`. Mutation-tested
  with a Go and a shell mutant (all three patterns caught).
