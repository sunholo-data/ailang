package main

import (
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
)

// The check child's memory budget, and the refusal a publisher reads when it is
// exceeded (M-VALIDATOR-CHECK-BUDGET-PARITY).

// goMemLimitMargin is what GOMEMLIMIT leaves under the RSS cap for memory Go's
// garbage collector does not manage.
const goMemLimitMargin uint64 = 64 << 20

const checkCommand = "ailang check --package ."

// checkBudget is the memory budget of one check, derived once at startup.
type checkBudget struct {
	rssCap        uint64 // the watchdog kills above this
	goMemLimit    uint64 // the child's garbage collector aims to stay under this
	instanceLimit uint64 // 0: unknown
	source        string // where the limit came from
}

// budget is set once in main from newCheckBudget, before serving.
var budget = checkBudget{
	rssCap:     fallbackRSSCap,
	goMemLimit: fallbackRSSCap - goMemLimitMargin,
	source:     noLimitSource,
}

// newCheckBudget derives the budget from the instance's memory limit. It fails
// when the cap leaves the check less than the margin itself.
func newCheckBudget(readFile func(string) ([]byte, error)) (checkBudget, error) {
	limit, _, _ := instanceMemLimit(readFile)
	rssCap, source := instanceRSSCap(readFile)
	if rssCap < 2*goMemLimitMargin {
		return checkBudget{}, fmt.Errorf("check memory cap %s (%s) is too small to run a check in: at least %s is needed",
			mib(rssCap), source, mib(2*goMemLimitMargin))
	}
	return checkBudget{rssCap: rssCap, goMemLimit: rssCap - goMemLimitMargin, instanceLimit: limit, source: source}, nil
}

// goMemLimitText writes a limit the way the Go runtime reads it.
func goMemLimitText(b uint64) string { return fmt.Sprintf("%dMiB", b>>20) }

// childEnv returns environ with GOMEMLIMIT set to goMemLimit. A limit meant for
// the validator itself must not reach the child.
func childEnv(environ []string, goMemLimit uint64) []string {
	const key = config.EnvGOMEMLIMIT + "="
	out := make([]string, 0, len(environ)+1)
	for _, kv := range environ {
		if !strings.HasPrefix(kv, key) {
			out = append(out, kv)
		}
	}
	return append(out, key+goMemLimitText(goMemLimit))
}

// checkSpec bounds and paces an `ailang check` child.
func checkSpec(dir string, wall time.Duration) boundedSpec {
	return boundedSpec{
		dir: dir, wall: wall, rssCap: budget.rssCap, readRSS: limits.readRSS,
		env: childEnv(os.Environ(), budget.goMemLimit), combined: true,
	}
}

// checkHost is where the check ran. The child inherits the validator's CPU
// limit and GOMAXPROCS, so the validator's own value is the child's.
type checkHost struct {
	goos, goarch string
	gomaxprocs   int
	version      string
}

func thisHost() checkHost {
	return checkHost{goos: runtime.GOOS, goarch: runtime.GOARCH, gomaxprocs: runtime.GOMAXPROCS(0), version: validatorBuildVersion}
}

// checkRefusal is a budgetError with what a publisher needs to judge it: the
// budget, what was measured, where, and how to run the same check. Peak memory
// on a many-core laptop does not predict it here (sunholo/celestial@0.6.0: 241
// MB locally, over 384 MiB on the validator).
type checkRefusal struct {
	*budgetError
	budget checkBudget
	host   checkHost
}

func (r *checkRefusal) Unwrap() error { return r.budgetError }

func (r *checkRefusal) Error() string {
	limit, peak := "instance limit unknown", "peak RSS not sampled"
	if r.budget.instanceLimit > 0 {
		limit = "instance limit " + mib(r.budget.instanceLimit)
	}
	if r.stats.peakRSS > 0 {
		peak = fmt.Sprintf("peak RSS %s, sampled every %s", mib(r.stats.peakRSS), rssPollEvery)
	}
	var b strings.Builder
	fmt.Fprintln(&b, r.budgetError.Error())
	fmt.Fprintf(&b, "Budget: memory cap %s (%s), %s, GOMEMLIMIT=%s, time cap %s.\n",
		mib(r.budget.rssCap), r.budget.source, limit, goMemLimitText(r.budget.goMemLimit), limits.check)
	fmt.Fprintf(&b, "Measured: %s; wall %s.\n", peak, r.stats.wall.Round(100*time.Millisecond))
	fmt.Fprintf(&b, "Environment: %s/%s, GOMAXPROCS=%d, validator %q.\n", r.host.goos, r.host.goarch, r.host.gomaxprocs, r.host.version)
	b.WriteString(r.reproduction())
	b.WriteString("What each line means, and what to trim: https://ailang.sunholo.com/docs/guides/package-publishing#check-budgets")
	return b.String()
}

// validatorImage is the image the validator is deployed from.
const validatorImage = "europe-west1-docker.pkg.dev/ailang-registry/ailang-registry/validator"

var releaseTag = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// reproduction gives the command for the same check under the same limits, or
// says why there is none.
func (r *checkRefusal) reproduction() string {
	const report = "send this whole message to AILANG core"
	switch {
	case !releaseTag.MatchString(r.host.version):
		return fmt.Sprintf("No command to reproduce this: validator version %q is not a release, so it names no image. Please %s.\n", r.host.version, report)
	case r.budget.instanceLimit == 0:
		return fmt.Sprintf("No command to reproduce this: the instance's memory limit is unknown. Please %s.\n", report)
	}
	return fmt.Sprintf(`The package itself may be valid, and a check on another machine does not compare. In the package directory, run:
  docker run --rm --platform %s/%s --cpus %d --memory %dm -e GOMEMLIMIT=%s -e AILANG_NO_CACHE=1 \
    -v "$PWD":/src:ro --entrypoint sh %s:%s \
    -c 'cp -R /src /tmp/pkg && cd /tmp/pkg && ailang lock && %s'
Exit status 137 means it ran out of memory there too. If it passes, or the image cannot be pulled, %s.
`,
		r.host.goos, r.host.goarch, r.host.gomaxprocs, r.budget.instanceLimit>>20, goMemLimitText(r.budget.goMemLimit),
		validatorImage, r.host.version, checkCommand, report)
}
