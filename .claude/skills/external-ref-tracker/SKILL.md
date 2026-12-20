---
name: external-ref-tracker
description: Run, inspect, tune, and troubleshoot AILANG's daily external GitHub reference tracker (`tools/track_external_refs.py` + `dev.ailang.external-refs` launchd job). Use when the user asks who is mentioning or linking to AILANG on GitHub, wants to run a manual check for external references, wants to mute/ignore a repo or org, wants to re-seed the seen-state baseline, asks where the external reference tracker lives, or wants to check why the daily 08:30 digest did or did not fire.
---

# External GitHub Reference Tracker

Tracks new external GitHub references to `sunholo-data/ailang` across three sources and sends a single concise digest to the canonical `user` inbox (`ailang-multivac` prod Firestore) only when genuinely new references appear.

## Where Everything Lives

| Component | Path |
| --- | --- |
| Tracker script | `tools/track_external_refs.py` |
| Unit tests | `tools/test_track_external_refs.py` |
| Versioned `launchd` plist | `tools/launchd/dev.ailang.external-refs.plist` |
| Installed `launchd` agent | `~/Library/LaunchAgents/dev.ailang.external-refs.plist` (runs daily at 08:30) |
| Seen-state JSON | `~/.ailang/state/external_refs_seen.json` |
| Private local ignore/mute list | `~/.ailang/state/external_refs_ignore.json` (never committed to git) |
| Logs | `/tmp/ailang-external-refs.stdout` and `/tmp/ailang-external-refs.stderr` |

## What It Checks

1. **Cross-reference timeline events (GraphQL)** on the 50 most recently updated issues and 25 most recently updated PRs in `sunholo-data/ailang` (`CROSS_REFERENCED_EVENT`). Catches external *"mentioned this issue in..."* links immediately without GitHub search-index lag.
2. **External issue/PR search** (`gh api search/issues`) for `"sunholo-data/ailang"` and `"ailang.sunholo.com"`, excluding `sunholo-data` and `sunholo-voight-kampff`.
3. **External code/docs search** (`gh api search/code`), grouped **one entry per external repository** (with up to 3 sample paths) so multi-file repos don't spam the digest.

## Common Operations

### Run a manual check without changing state or notifying
```bash
python3 tools/track_external_refs.py --dry-run
```

### Run live now (notifies `user` inbox only if new items exist)
```bash
AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=ailang-multivac \
  python3 tools/track_external_refs.py --notify-inbox user
```

### Seed baseline (mark all currently found refs seen without notifying)
```bash
python3 tools/track_external_refs.py --seed
```

### Mute a repo or org privately (never commit opt-outs to git)
Edit `~/.ailang/state/external_refs_ignore.json`:
```json
{
  "ignore_orgs": [],
  "ignore_repos": ["owner/repo"]
}
```
Default repo-wide ignores (`sunholo-data`, `sunholo-voight-kampff`, and known skill/nix mirrors) live in `DEFAULT_IGNORE_ORGS` / `DEFAULT_IGNORE_REPOS` inside `tools/track_external_refs.py`.

### Check, trigger, or reinstall the `launchd` job
```bash
# Check status
launchctl list | grep dev.ailang.external-refs

# Trigger immediately for testing
launchctl kickstart "gui/$(id -u)/dev.ailang.external-refs"

# Reinstall after editing tools/launchd/dev.ailang.external-refs.plist
plutil -lint tools/launchd/dev.ailang.external-refs.plist
cp tools/launchd/dev.ailang.external-refs.plist ~/Library/LaunchAgents/
launchctl unload ~/Library/LaunchAgents/dev.ailang.external-refs.plist 2>/dev/null || true
launchctl load ~/Library/LaunchAgents/dev.ailang.external-refs.plist

# Tail logs
tail -n 50 /tmp/ailang-external-refs.stdout /tmp/ailang-external-refs.stderr
```

### Run unit tests
```bash
python3 -m unittest -v tools/test_track_external_refs.py
```

## Etiquette & Landscape Workflow

- **Always honour opt-outs:** If a maintainer asks not to be tracked, add their repo to `~/.ailang/state/external_refs_ignore.json` (private local file, never committed to git) and remove any public reference from `design_docs/ai-language-landscape.md`.
- **Adding newly discovered languages to `design_docs/ai-language-landscape.md`:** Check the project's own repository/README and license first (confirm no anti-AI or no-tracking clause), fill E1/E2/E3/Contracts strictly from primary docs, and ask the user before making external comments or PRs.
