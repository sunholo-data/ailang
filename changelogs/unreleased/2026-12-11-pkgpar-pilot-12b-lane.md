### Added — swarm pilot: local AILANG 12B worker lane (`pi:<ollama-model>`)

`tools/pkgpar_swarm/pilot.sh` takes `pi:<model>` lanes, so AILANG 12B can be a package-agent
tier (e.g. `PILOT_LADDER="pi:marked/ailang-gemma-4-12b claude:claude-haiku-5-5 claude:claude-opus-5-5"`).
The lane is the one the model was trained and evaluated on: the lean pi system prompt (read from
`internal/executor/pi/lean.go`), tools `read,bash,edit,write`, no skills/context files/extensions,
and the `ft-compact-v1` teaching prompt in the message instead of "run `ailang prompt`" (27k
tokens, more than a 16k context). pi reads a private `models.json` (`PI_CODING_AGENT_DIR`), so
`~/.pi` is never edited. A pi lane takes the rig lock for the run (`PILOT_RIG_LOCK=wait|nowait`)
and passes its lease to the rig gate; a model Ollama does not have is refused before any work.
A pi attempt is capped at `PILOT_PI_SECS` (300 s) so a cheap tier fails fast and escalates;
`PILOT_TIER_SECS` sets a cap per ladder tier. Receipts parse pi's JSON events and record the
provider/model that actually served each run (`served`).
