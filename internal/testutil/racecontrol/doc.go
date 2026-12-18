// Package racecontrol holds a deliberate data race, compiled only with
// -tags racecontrol. tools/ci/race_control.sh runs it under -race and requires
// the run to FAIL with a race report: that proves a job's race detector is on,
// so a job that silently lost -race cannot pass as race-free
// (m-v1-release-gates §6).
package racecontrol
