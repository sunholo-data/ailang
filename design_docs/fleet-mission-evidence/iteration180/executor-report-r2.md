# Fleet iteration 180 executor report — round 2

Branch `fleet/i180-late-kill-ff-attribution`, round 1 commit `37398143c`.

## Changes

- RA-g uses an author epoch of `1796609318` and a committer epoch of `1796609319` in a real disposable Git repository. The committer epoch equals the fire start. The arm checks the late-kill notice on both channels and the cleared crash episode marker.
- RU-1 through RU-9 call the extracted attribution function and check its exit status and exact stdout text. The canned output, including the `boundary` field and tab-prefixed heading, matches the output of `git blame --porcelain -L 2,2 -- mission-log.md` captured in a disposable repository. Each stubbed arm puts its own `git` executable first on `PATH`. RU-7 uses a log with no matching heading. RU-8 and RU-9 check the cutoff and the older-history diagnostic.
- The changelog explains when the crash notice goes out after a fast-forward or an attribution failure.

## Gates

| Command | Exact rc | Summary |
|---|---:|---|
| `/bin/bash tools/launchd/test_driver_notify.sh` | 0 | `==== 131 passed, 0 failed ====` |
| `/bin/bash -n tools/launchd/test_driver_notify.sh` | 0 | No output |
| `shellcheck -x -f json` on `109f11983` | 1 | 23 existing findings |
| `shellcheck -x -f json` on the round 2 suite | 1 | 23 findings |
| ShellCheck multiset comparison with `LC_ALL=C comm -13` | 0 | Empty output, zero new findings |
| `make check-changelog` | 0 | ✓ 1 changelog fragment(s) valid; changelogs/v0.32-current.md has '## [Unreleased]' |
| `make check-changelog` continued | 0 | ✓ CHANGELOG.md is index-only and links changelogs/v0.32-current.md |

The runs used Bash 3.2.57 and disposable HOME and TMPDIR values. An initial clean run hit the temporary 240-second watchdog. A full rerun with the standard environment and a 360-second watchdog passed. The optional process-list probe returned `operation not permitted: ps` and was **UNINFORMATIVE UNDER SANDBOX**. Read-only inspection of installed mission plists listed driver paths in other worktrees.

## Mutation gates

The unmodified suite took over four minutes with stock polling. To fit the 30-minute mission cap, the serial mutation runs used a disposable Bash startup file that let the two existing polling loops wake when the child exited or the existing deadline arrived. Later runs also elided the waits between fixture notifier retries and woke early after a terminated child exited, with the fixed grace preserved for the aggregate drain. The standard clean gate used stock timing. Both timing adapters also produced `==== 131 passed, 0 failed ====` with the unmodified driver.

Each mutant replaced exactly one line of `tools/launchd/mission-control.sh` in this worktree and passed Bash syntax checking with rc 0. After each full notice suite run, `cp` restored the original driver and `cmp` returned 0. The final `cmp` returned 0. M13 was left out as directed.

| Mutant | Driver line | Notice suite rc | Exact summary |
|---|---:|---:|---|
| M03a | 410 | 1 | `==== 127 passed, 4 failed ====` |
| M03c | 391 | 1 | `==== 130 passed, 1 failed ====` |
| M03e | 417 | 1 | `==== 130 passed, 1 failed ====` |
| M04 | 419 | 1 | `==== 130 passed, 1 failed ====` |
| M06 | 408 | 1 | `==== 130 passed, 1 failed ====` |
| M07 | 413 | 1 | `==== 128 passed, 3 failed ====` |
| M08 | 407 | 1 | `==== 130 passed, 1 failed ====` |
| M09 | 407 | 1 | `==== 130 passed, 1 failed ====` |
| m1 | 3064 | 1 | `==== 129 passed, 2 failed ====` |
| m2 | 420 | 1 | `==== 125 passed, 6 failed ====` |
| m3 | 403 | 1 | `==== 130 passed, 1 failed ====` |
| m4 | 419 | 1 | `==== 126 passed, 5 failed ====` |

### M03a

```diff
@@ -410 +410 @@
-    return 1
+    return 0
```

Notice suite rc 1.

```text
==== 127 passed, 4 failed ====
  FAIL: RU-1: malformed blame SHA fails attribution
  FAIL: RU-2: blame for a different line fails attribution
  FAIL: RU-3: blame span of two lines fails attribution
  FAIL: RU-4: different heading in blame fails attribution
```

### M03c

```diff
@@ -391 +391 @@
-    return 1
+    return 0
```

Notice suite rc 1.

```text
==== 130 passed, 1 failed ====
  FAIL: RU-7: heading absent from the log fails attribution
```

### M03e

```diff
@@ -417 +417 @@
-    return 1
+    return 0
```

Notice suite rc 1.

```text
==== 130 passed, 1 failed ====
  FAIL: RU-5: missing committer-time fails attribution
```

### M04

```diff
@@ -419 +419 @@
-  if [[ $sha =~ ^0+$ ]]; then return 0; fi # uncommitted record
+  if [[ $sha =~ ^0+x$ ]]; then return 0; fi # uncommitted record
```

Notice suite rc 1.

```text
==== 130 passed, 1 failed ====
  FAIL: RU-6: all-zero SHA counts despite an older timestamp
```

### M06

```diff
@@ -408 +408 @@
-     [ "${MC_BOUNDED_OUT##*$'\n'}" != $'\t'"$heading" ]; then
+     false; then
```

Notice suite rc 1.

```text
==== 130 passed, 1 failed ====
  FAIL: RU-4: different heading in blame fails attribution
```

### M07

```diff
@@ -413 +413 @@
-    $1 == "committer-time" { n++; if (NF == 2 && $2 ~ /^[0-9]+$/) stamp=$2 }
+    $1 == "author-time" { n++; if (NF == 2 && $2 ~ /^[0-9]+$/) stamp=$2 }
```

Notice suite rc 1.

```text
==== 128 passed, 3 failed ====
  FAIL: RA-g: older author date with current committer date sends the late-kill notice
  FAIL: RU-5: missing committer-time fails attribution
  FAIL: RU-8: valid blame at fire start counts
```

### M08

```diff
@@ -407 +407 @@
-     [ "$blamed_line" != "$line" ] || [ "$span" != 1 ] || [ -n "$extra" ] ||
+     [ "$blamed_line" != "$line" ] || [ -n "$extra" ] ||
```

Notice suite rc 1.

```text
==== 130 passed, 1 failed ====
  FAIL: RU-3: blame span of two lines fails attribution
```

### M09

```diff
@@ -407 +407 @@
-     [ "$blamed_line" != "$line" ] || [ "$span" != 1 ] || [ -n "$extra" ] ||
+     [ "$span" != 1 ] || [ -n "$extra" ] ||
```

Notice suite rc 1.

```text
==== 130 passed, 1 failed ====
  FAIL: RU-2: blame for a different line fails attribution
```

### m1

```diff
@@ -3064 +3064 @@
-    if record_reason=$(_mc_record_written_this_fire "$MISSION_LOG_FILE" "$post_last_record" "$START_EPOCH"); then
+    if :; then
```

Notice suite rc 1.

```text
==== 129 passed, 2 failed ====
  FAIL: RA-a: fast-forwarded older record sends the crash notice
  FAIL: RA-d: heading outside Git sends the crash notice
```

### m2

```diff
@@ -420 +420 @@
-  if [ "$at" -ge "$start_epoch" ] 2>/dev/null; then return 0; fi # record age cutoff
+  if [ "$at" -lt "$start_epoch" ] 2>/dev/null; then return 0; fi # record age cutoff
```

Notice suite rc 1.

```text
==== 125 passed, 6 failed ====
  FAIL: RA-a: fast-forwarded older record sends the crash notice
  FAIL: RA-b: record committed at fire start sends the late-kill notice
  FAIL: RA-e: last literal heading is blamed without shell evaluation
  FAIL: RA-g: older author date with current committer date sends the late-kill notice
  FAIL: RU-8: valid blame at fire start counts
  FAIL: RU-9: valid older blame reports existing history
```

### m3

```diff
@@ -403 +403 @@
-    return 1 # record blame unavailable
+    return 0 # record blame unavailable
```

Notice suite rc 1.

```text
==== 130 passed, 1 failed ====
  FAIL: RA-d: heading outside Git sends the crash notice
```

### m4

```diff
@@ -419 +419 @@
-  if [[ $sha =~ ^0+$ ]]; then return 0; fi # uncommitted record
+  if [[ $sha =~ ^0+$ ]]; then return 1; fi # uncommitted record
```

Notice suite rc 1.

```text
==== 126 passed, 5 failed ====
  FAIL: E2: late-kill path returns inside the bound with both channels hung
  FAIL: E5: late-kill title + GH body, exit 143, rc-fail episode cleared
  FAIL: E7b: late-kill send is store-scoped to gcp and its failure reason is logged
  FAIL: RA-c: uncommitted record sends the late-kill notice
  FAIL: RU-6: all-zero SHA counts despite an older timestamp
```

The final working-tree changes are the notice suite, the changelog fragment, and this uncommitted report.
