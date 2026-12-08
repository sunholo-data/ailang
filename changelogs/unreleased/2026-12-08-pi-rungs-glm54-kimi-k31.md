### Fixed — mission driver: registry rows for the upgraded pi rungs; executor-rung test follows Sonnet

- `pi-or-glm-5-4` and `pi-or-kimi-k3-1-pro` registry rows plus their canonical
  `tools/pi-extensions/models.mission.json` entries (`maxTokens` 65536, equal to the
  `or-` rows). The 2026-12-08 model upgrade put `pi:openrouter/z-ai/glm-5.4` and
  `pi:openrouter/moonshotai/kimi-k3.1-pro` in the driver's designer/planner fallback
  chains without them, so nothing held their output cap and
  `TestDriverPiOpenRouterRungsAreHeld` failed on every OS.
- `tools/launchd/test_codex_quota_admission.sh` now expects the executor's Anthropic rung
  `claude:claude-sonnet-5-5` (changed from Haiku 5.5 in the same upgrade); the driver
  comment records the change and how to restore Haiku.
