# Fleet iteration 176 — fingerprint nightly failures by target set

Base 9828199bc. Stapledon iterations 147–149 woke on new nightly comment IDs after record-only merges, even though the same targets failed. This is a Bash/jq change within fleet Authority using the existing helper and driver fixture.

## Design

For each open nightly-rig issue, consider its body and comments that start with `The nightly `, group by the first line with a trailing ` at <hex>.` stripped, and keep the highest comment ID in each kind, ranking the body below every comment. Emit `nightly issue:<issue>` and one row per kind, using `nightly targets:<issue>:<compact JSON [kind,sorted unique targets]>` when exactly one line matches `^Failing targets \(([0-9]+)\): (.+)$` and the space-separated token count agrees before deduplication, and otherwise using `nightly comment:<issue>:<id>` or `nightly body:<issue>`. JSON encodes the free-text kind and target strings unambiguously, escaping control characters so row text has no literal newline or tab before `sort | shasum`. Stapledon's recorded comment-ID fingerprint will differ on the first pre-check after deployment, causing one transition fire and allowing subsequent equivalent reports to match once the new hash is recorded. Repos with zero open nightly-rig issues produce the exact legacy fingerprint, which covers World, v1, motoko and docs based on the controller's iteration-145 reading of `[]` for ailang-world and ailang.

## Helper

In `tools/launchd/lib/idle-fingerprint.sh`, replace the comment above the nightly read with these lines. Keep the existing paginated API calls and error handling.

```bash
  # The rig can post red on an older SHA. Hash the open incident and the latest
  # report per kind by target set, with report identity for missing or invalid lists.
```

In the issue jq, replace the `then ... | @tsv` line with the following. Preserve issue-page/object validation, PR filtering, positive integer issue numbers, nonnegative integer comment counts, and null/string body validation.

```jq
      then "\(.number)\t\(.comments)\t\((.body // "") | tojson)"
```

Change the loop header and stage the JSON-encoded body. Direct jq interpolation avoids double escaping from `@tsv`, and staging keeps a long body out of process arguments.

```bash
  while IFS=$'\t' read -r issue comment_count opening_report; do
    printf '%s\n' "$opening_report" >"$tmp/nightly-opening.json" || die 'cannot stage nightly-rig issue body'
```

After the existing comments API call, replace its jq invocation with the following. Every failed API read, malformed JSON page or field, incomplete or duplicate comment list, and issue with zero reports still produces a diagnostic and exits nonzero with empty stdout. Missing or malformed target metadata on an otherwise readable report uses the identity row. Keep Bash 3.2 and BSD tool compatibility, the current environment and summary formats, and the fleet branch. This requires only the existing Bash and jq tooling.

```bash
    jq -rs --arg issue "$issue" --argjson expected "$comment_count" \
      --slurpfile opening "$tmp/nightly-opening.json" '
      def report_kind:
        .body | split("\n")[0] | sub(" at [0-9A-Fa-f]+\\.$"; "");
      def target_list:
        [.body | split("\n")[] | capture("^Failing targets \\((?<count>[0-9]+)\\): (?<names>.+)$")]
        | if length == 1 then
            .[0] | (.names | split(" ") | map(select(length > 0))) as $targets
            | if ($targets | length) == (.count | tonumber) then $targets else null end
          else null end;
      if length==0 or any(.[]; type!="array") then error("expected comment pages") else add end
      | if any(.[]; type!="object" or (.id|type)!="number" or (.id|.<=0 or .!=floor) or (.body|type)!="string")
        then error("invalid nightly comment fields") else . end
      | if length!=$expected or (map(.id)|unique|length)!=$expected
        then error("incomplete or changed comment list") else . end
      | map(select(.body | startswith("The nightly ")))
      | . + [$opening[0] | select(startswith("The nightly ")) | {id: 0, body: .}]
      | if length>0 then
          "nightly issue:\($issue)",
          (group_by(report_kind)[] | max_by(.id)
            | report_kind as $kind
            | target_list as $targets
            | if $targets != null then
                "nightly targets:\($issue):\([$kind, ($targets | unique)] | tojson)"
              elif .id == 0 then "nightly body:\($issue)"
              else "nightly comment:\($issue):\(.id)" end)
        else error("no report starts with The nightly ") end' \
      "$tmp/nightly-comments.json" 2>"$tmp/err" \
      || die "nightly-rig #$issue comments invalid: $(tail -1 "$tmp/err")"
```

## Fixture and observations

Check in `tools/launchd/idle-fingerprint-nightly-392.json` using the captured API page arrays. Preserve each selected body verbatim as a JSON string and keep only the fields used by the nightly parser. The five source IDs are distinct and each occurs once.

```bash
jq -s 'add
  | map(select(.id == 6731400466 or .id == 6752091715 or .id == 7210499888
               or .id == 7427131313 or .id == 7452115521) | {id, body})
  | if length == 5 and (map(.id) | unique | length) == 5 then .
    else error("missing or duplicate issue 392 fixture IDs") end' \
  /tmp/fleet_i176/c392.json >tools/launchd/idle-fingerprint-nightly-392.json
```

Insert the real-body arms after the existing nightly validation arms and before the record-exclusion commits. In `tools/launchd/test_mission_idle_fingerprint.sh`, load each comment with `jq -ce --argjson id "$id" '.[] | select(.id == $id)' "$HERE/idle-fingerprint-nightly-392.json"`. Stage each case through the existing `gh` stubs and use `hash` with an explicit success check before comparing hashes. The staging function can take compact JSON comment objects as arguments and write a consistent issue and comments page.

```bash
  jq -nc --argjson count "$#" '[{number:392, comments:$count, body:null}]' \
    >"$S/nightly-issues" || fail 'stage real nightly issue'
  jq -nc '$ARGS.positional' --jsonargs "$@" \
    >"$S/nightly-comments" || fail 'stage real nightly comments'
```

Use untouched 7427131313 alone as the full-suite reference and use 7452115521 as the newer full-suite report. Generate deliberate variants in memory via jq from the checked-in objects. For body edits use `split("\n")` and `join("\n")` so the edits affect only the designated lines.

| Arm | Stage and observe | Exact assertion failure |
|---|---|---|
| a | Prepend untouched 7452115521 ahead of 7427131313. Same hash despite new ID and SHA. | `FAIL repeated nightly target set moved hash` |
| a, ordering | Repeat a with the two tokens reversed on 7452115521's target line and the count preserved. Same hash. | `FAIL reordered nightly target set moved hash` |
| b | Prepend the verbatim seven-target body of 7210499888 with synthetic ID 7452115522 ahead of both full-suite reports. Different hash despite the higher ID being first. | `FAIL changed nightly target set did not move hash` |
| c, append | Append ID 7452115522 derived from 7452115521 by replacing only its first line with the first line of the real golden report 6731400466. The target set matches the full suite. Starting from 7452115521 alone, the extra kind moves the hash. | `FAIL new nightly report kind did not move hash` |
| c, isolate kind | Compare that same golden variant alone with 7452115521 alone. Different hash even with the same row count and same target set. | `FAIL different nightly kind with same targets did not move hash` |
| d | Append the targetless body of 6752091715 with ID 7452115522 to 7452115521. Compare first to the full-suite reference, then append the same targetless body with ID 7452115523 and compare to the first fallback. Both comparisons differ. | `FAIL latest targetless nightly report did not move hash` / `FAIL repeated targetless nightly report did not move hash` |
| e | Append ID 7452115522 derived from 7452115521 by changing only the target count from 2 to 3, retaining both names. Compare to 7452115521 alone. The fallback moves the hash. | `FAIL mismatched nightly target count did not move hash` |

Also compare arm e's hash with arm d's first fallback. Both use the same kind and ID, so the hashes must match. Derive two more variants from 7452115521. Repeating one target and declaring 3 must give the same hash as the original two-target report. Repeating the entire matching line with ID 7452115522 must match the arm d fallback. Stage 7427131313's verbatim body as the issue body with zero comments via jq, then add 7452115521. Both hashes must match the single full-suite comment reference, observing both opening-body parsing and replacement by a later comment. Call `reset_stub` after the new arms so the record-exclusion tests start with the pre-nightly inputs again.

Existing assertions and the synthetic `report`, `golden` and `replacement` fixtures need zero changes. They exercise ID fallback and the opening marker, including continued ignore of triage (f), exact restoration on closure (g), and equivalence to the explicitly reconstructed legacy hash for empty issues (h). Keep the failed-read and private-state observations as written. All test writes run in the disposable fixture, including its private HOME and Git origin. Avoid real `$HOME/.ailang/state` for all gates.

## Mutations

Append these five names to the existing mutation list and add matching branches. The `sed` anchors are on the code above, and each `expected_fail` must be the first failure.

```bash
        nightly-targets-use-id)
          sed 's/if \$targets != null then/if false then/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL repeated nightly target set moved hash'
          ;;
        nightly-targets-omit-set)
          sed 's/(\$targets | unique)/[]/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL changed nightly target set did not move hash'
          ;;
        nightly-targets-omit-kind)
          sed 's/\[\$kind, (\$targets | unique)\]/[($targets | unique)]/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL different nightly kind with same targets did not move hash'
          ;;
        nightly-targets-ignore-count)
          sed 's/if (\$targets | length) == (.count | tonumber) then/if true then/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL mismatched nightly target count did not move hash'
          ;;
        nightly-targets-unsorted)
          sed 's/(\$targets | unique)/($targets | reduce .[] as $t ([]; if index($t) == null then . + [$t] else . end))/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL reordered nightly target set moved hash'
          ;;
```

Run the table in order, followed by the extra observations. All 29 existing `sed`/awk anchors still apply. In particular, keep the exact `map(select(.body | startswith("The nightly ")))` stage for `nightly-all-comments`, `widen` and `narrow`, and the `"nightly comment:\($issue):\(.id)"` fallback for `idonly`. Expect 34 kills.

## Prose and changelog

- Update `.claude/skills/mission-control/resources/gate-5-retro.md:32–33` and its identical `.agents/skills/mission-control/resources/gate-5-retro.md:32–33` mirror. Replace “open nightly-rig issues and their failure reports” with “open nightly-rig issues and the latest failure per report kind (failing target set, or report identity when the target list is missing or invalid)”.
- Keep `.claude/skills/mission-control/resources/gate-0-preflight.md:55,59,95` and its `.agents` mirror. Those hits describe the separate eval nightly bot and inbox.
- The nightly-input search found zero matches under `docs/**`. Keep `design_docs/fleet-mission.md:199` and `:370` as controller-owned historical records (iteration 154 wake and iteration 146 comment-ID behavior).

Add `changelogs/unreleased/2026-12-06-idle-fingerprint-nightly-target-set.md` with this content.

```markdown
### Fixed — Repeated nightly failures keep mission idle fingerprints stable (2026-12-06)

Nightly rig reports on new commits could repeatedly wake a product mission even when the failing targets stayed the same. The idle check now uses the latest report's failing target set per report kind and falls back to report identity when the list is missing or invalid. [Stapledon nightly issue #392](https://github.com/sunholo-data/stapledons-godot/issues/392)

This fixes ticket idle-fingerprint:own-record-merge-rewakes-nightly.
```

## Executor gates

| Command | Expected result |
|---|---|
| `/bin/bash tools/launchd/test_mission_idle_fingerprint.sh` | rc 0, three PASS lines including the helper observations |
| `/bin/bash tools/launchd/test_mission_idle_fingerprint.sh --mutations` | rc 0, all 34 mutants KILLED |
| `shellcheck -x -s bash tools/launchd/lib/idle-fingerprint.sh tools/launchd/test_mission_idle_fingerprint.sh` | rc 0 |
| `make check-changelog` | rc 0 |

Controller runs `make test-launchd-drivers` and mission dry-runs outside the sandbox. Report permission or socket denials as UNINFORMATIVE UNDER SANDBOX. The executor observes hashes, statuses and diagnostics from the disposable fixture.
