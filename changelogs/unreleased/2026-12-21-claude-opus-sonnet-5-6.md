### Added — Claude Opus 5.6 and Claude Sonnet 5.6 in the model registry (2026-12-21)

`claude-opus-5-6` ($4/$20 per 1M) and `claude-sonnet-5-6` ($2/$10) are registered for standard
evals and the claude CLI agent lane. Both passed smoke 23/23 (standard and agent) and the hard
tiers 35/35, anchored ELO 2918.4 each — a floor, not a ranking between them. Thinking cannot be
turned off on either. Suites, role chains and mission lanes are unchanged.

### Fixed — Claude Sonnet 5.5 cache reads were priced at twice the vendor rate (2026-12-21)

The registry declared $0.20 per 1M cached input tokens; Anthropic bills $0.10 (0.05x input).
Banked `cost_usd` for cache-heavy Sonnet 5.5 runs before this change is overstated.
