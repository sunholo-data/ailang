### Fixed — VM parity check no longer calls paid services

- `scripts/verify_bytecode_parity.go` drops API keys and tokens before running examples. `decide_jev.ail` used to make a live OpenRouter call on each run, which also showed up as a false difference between engines.
