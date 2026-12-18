#!/usr/bin/env bash
# Prove the race detector is live (m-v1-release-gates §6): run a test with a
# deliberate data race under -race and require it to FAIL with a race report.
# A green race job means nothing unless this goes red in the same job.
set -u
out=$(go test -race -count=1 -tags racecontrol ./internal/testutil/racecontrol/ 2>&1)
rc=$?
if [ "$rc" -eq 0 ]; then
  echo "::error::race control PASSED: -race is not detecting races in this job (is CGO disabled, or -race dropped?)"
  echo "$out"
  exit 1
fi
if ! printf '%s\n' "$out" | grep -q 'WARNING: DATA RACE'; then
  echo "::error::race control failed without a race report (exit $rc): the job broke for another reason"
  echo "$out"
  exit 1
fi
echo "✓ race control: the deliberate race was reported, so -race is live"
