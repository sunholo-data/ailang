package main

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
)

// What the check child runs under, and how a refusal reports it
// (M-VALIDATOR-CHECK-BUDGET-PARITY).

// checkGCMargin is how far below the kill cap the child's GOMEMLIMIT sits. Go's
// collector then works to stay under the budget instead of the process being
// killed at it. The limit is soft and does not cover all of RSS, so the
// watchdog in runBounded stays the authority.
const checkGCMargin uint64 = 64 << 20

// validatorImage is the deployed image, tagged with the release version.
const validatorImage = "europe-west1-docker.pkg.dev/ailang-registry/ailang-registry/validator"

// Set once in main, with checkRSSCap, before serving.
var (
	checkCapSource     = "default; no memory limit was read"
	checkInstanceLimit uint64 // 0: unknown
)

// checkRSSReader is procRSS except in tests.
var checkRSSReader rssReader = procRSS

// checkStats is what one bounded run cost. peakRSS is the highest sample, 0 when
// there was none (the child was too quick, or the platform has no /proc).
type checkStats struct {
	peakRSS uint64
	wall    time.Duration
}

// checkEnv returns base with GOMEMLIMIT set to pace a child under rssCap, and
// the limit itself. A cap too small to pace under is an error.
func checkEnv(base []string, rssCap uint64) ([]string, string, error) {
	if rssCap < 2*checkGCMargin {
		return nil, "", fmt.Errorf("check memory cap %s is too small: the validator needs at least %s", mib(rssCap), mib(2*checkGCMargin))
	}
	limit := fmt.Sprintf("%dMiB", (rssCap-checkGCMargin)>>20)
	env := make([]string, 0, len(base)+1)
	for _, kv := range base {
		if !strings.HasPrefix(kv, config.EnvGOMEMLIMIT+"=") {
			env = append(env, kv)
		}
	}
	return append(env, config.EnvGOMEMLIMIT+"="+limit), limit, nil
}

// budgetContext is the environment a refused check ran in.
type budgetContext struct {
	rssCap        uint64
	capSource     string
	instanceLimit uint64 // 0: unknown
	platform      string
	gomaxprocs    int // the validator's; the child derives its own the same way
	gcLimit       string
	build         string
}

func currentBudgetContext(gcLimit string) budgetContext {
	return budgetContext{
		rssCap:        checkRSSCap,
		capSource:     checkCapSource,
		instanceLimit: checkInstanceLimit,
		platform:      runtime.GOOS + "/" + runtime.GOARCH,
		gomaxprocs:    runtime.GOMAXPROCS(0),
		gcLimit:       gcLimit,
		build:         validatorBuildVersion,
	}
}

func (c budgetContext) describe(s checkStats) string {
	instance := "instance limit unavailable"
	if c.instanceLimit > 0 {
		instance = "instance limit " + mib(c.instanceLimit)
	}
	peak := "peak not sampled"
	if s.peakRSS > 0 {
		peak = "sampled peak " + mib(s.peakRSS)
	}
	return fmt.Sprintf("Memory cap %s (from %s; %s); %s, RSS read every %s; wall %s of %s; %s, GOMAXPROCS=%d, GOMEMLIMIT=%s.",
		mib(c.rssCap), c.capSource, instance, peak, rssPollEvery, s.wall.Round(100*time.Millisecond), checkWallCap,
		c.platform, c.gomaxprocs, c.gcLimit)
}

var releaseTag = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// reproduce is the command that runs the same check in the validator's image.
// It works on a copy because `ailang lock` writes to the package. `ailang
// publish` shows this text JSON-encoded, so it has no double quote, ampersand,
// angle bracket or newline.
func (c budgetContext) reproduce() string {
	memory := c.instanceLimit
	if memory == 0 {
		memory = c.rssCap + checkRSSHeadroom
	}
	image, note := validatorImage+":"+c.build, ""
	if !releaseTag.MatchString(c.build) {
		image = "IMAGE"
		note = fmt.Sprintf(" (IMAGE is %s with the tag of the deployed release; build %s is not a release)", validatorImage, c.build)
	}
	return fmt.Sprintf("docker run --rm --platform linux/amd64 --cpus %d --memory %dm -e %s=%s -e %s=1 -v ./:/src:ro --entrypoint sh %s "+
		"-c 'set -e; cp -R /src /tmp/pkg; cd /tmp/pkg; ailang lock; ailang check --package .'%s",
		c.gomaxprocs, memory>>20, config.EnvGOMEMLIMIT, c.gcLimit, config.EnvNoCache, image, note)
}
