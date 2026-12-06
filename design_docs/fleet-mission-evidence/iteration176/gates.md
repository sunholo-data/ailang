# Iteration 176 — gates 0–2 (controller, outside any sandbox)

- Fire `fleet-1796536683-84001`, attempt 1. Pin = origin/dev `9828199bce9e204a4f16bfb3569de8907f0414bb` (drift 0). Gate 1 base `9828199bc…`@2026-12-06T05:59:11Z.
- Skill: SKILL.md and all 13 `resources/*.md` byte-identical to origin/dev, read from the resolved symlink target.
- Kill switch armed (`mission-fleet.disabled` absent); gh `sunholo-voight-kampff`; billing tripwire CLEAN.
- Directives: #2504, 0 allowlisted of 32 comments (watermark file absent → whole issue read).
- Self-notices: rc 0, verdict "1 crash notice" = #2504 12-05 17:29Z rc=143, already credited by iteration 175 (log line 1264). Two transcript-scan notices on #2445 (`fleet-1795741616-87106`, `fleet-1795874975-65601`), the same pair as 156–175; key names only in the private controlplane notice.
- Tickets: 14 open; diff vs iteration 175's 13 = one new signature, `idle-fingerprint:own-record-merge-rewakes-nightly` (stapledon 149, 12-06 02:13Z, 1 slot, blocking none). See `tickets.json`, `ticket-diff.txt`.
- Ledger: `mission_decisions.sh --check` valid, 52 rows; OPEN D-FLEET-44, 45, 52, 53 (unchanged).
- Dev `9828199bc` check-runs: 18; NOT-GREEN = SonarCloud (failure), `test-windows` (failure), `Build windows-latest` (failure) — all non-required and the same reds as 174/175 (row 80, row 79).
- Died-mid-flight traces: no open `fleet/` PR; plan/exec slots acquired clean.
- Repro of the ticket (first-party): sunholo-data/stapledons-godot #392, open, 59 comments, 50 starting `The nightly `. The last four reports (7427131313, 7432523493, 7447604795, 7452115521) are on four heads (80fee1a40, 2de0ad91f, 303866391, 252ccfefd) and each carries exactly `Failing targets (2): ui-theme-check basis-gate`. Generator: `tools/rig_nightly.sh` (stapledons-godot) emits the line from `rig_check.sh`'s `rig-check: failed targets (n): …`. 45/50 reports carry it; 4 older make-test reports and 1 make-golden report do not.
- Gate list baseline on pristine `9828199bc`: `test_mission_idle_fingerprint.sh` rc 0 (14 s); `--mutations` rc 0, 29 KILLED (153 s); `shellcheck -s bash` rc 1 (SC1091 info only) → `shellcheck -x -s bash` rc 0, so the directive uses `-x`; `make check-changelog` rc 0.
- Admissibility: `tools/launchd/**` is in fleet Authority; the fix changes the idle-skip input set, not routing/lane order/quota/billing, so not HD-2a policy class (same class as rows 76 and 77, landed autonomously at 143/146).
