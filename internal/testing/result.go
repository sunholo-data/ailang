package testing

import (
	"fmt"
	"time"
)

// TestStatus represents the outcome of a test execution.
type TestStatus string

const (
	StatusPass TestStatus = "pass"
	StatusFail TestStatus = "fail"
	StatusSkip TestStatus = "skip"
)

const (
	SkipKindNoGenerator   = "no_generator"
	SkipKindUnsupported   = "unsupported"
	SkipKindOutOfContract = "out_of_contract"
	// SkipKindEffectful: a contract property on a function that needs a
	// capability. Test properties run pure, so it could never pass (#2588).
	SkipKindEffectful = "effectful"
)

// Contract property draw-discard-retry bounds shared by requires and ensures paths.
const (
	requiredAccepted = 100
	maxAttempts      = 1000
)

// QualifiedTestID returns the module-qualified identifier "<module>.<name>"
// when module is non-empty, or the bare name otherwise.
func QualifiedTestID(module, name string) string {
	if module == "" {
		return name
	}
	return module + "." + name
}

// TestResult represents the outcome of a single test execution.
type TestResult struct {
	Module   string        // Canonical module identity (e.g., "world/quotas")
	Name     string        // Test name
	Status   TestStatus    // Pass/fail/skip
	Duration time.Duration // Execution time
	Error    string        // Error message (if failed)
	Location string        // Source location (file:line:col)
}

// ID returns the module-qualified identifier for this test result.
func (r TestResult) ID() string {
	return QualifiedTestID(r.Module, r.Name)
}

// PropertyResult represents the outcome of a property-based test.
type PropertyResult struct {
	Module          string        // Canonical module identity (e.g., "world/quotas")
	Name            string        // Property name
	Status          TestStatus    // Pass/fail/skip
	Duration        time.Duration // Total execution time
	TestsRun        int           // Number of test cases generated
	GeneratedInputs int           // Number of input tuples generated
	DiscardedInputs int           // Number of generated tuples rejected by requires
	FailingInput    string        // Minimal failing input (if failed)
	Error           string        // Error message (if failed)
	Location        string        // Source location
	SkipKind        string        // Machine-readable reason when StatusSkip
	Seed            int64         // Derived seed used for this property's RNG stream
}

// ID returns the module-qualified identifier for this property result.
func (r PropertyResult) ID() string {
	return QualifiedTestID(r.Module, r.Name)
}

// SuiteResult aggregates results from all tests in a test suite.
type SuiteResult struct {
	ModulePath     string           // Module path
	ReplayTarget   string           // Shell-safe CLI arg tail that reproduces this run (empty = unknown)
	Tests          []TestResult     // All test results
	Properties     []PropertyResult // All property results
	TotalTests     int              // Total number of tests
	PassedTests    int              // Number of passing tests
	FailedTests    int              // Number of failing tests
	SkippedTests   int              // Number of skipped tests
	VacuousSkips   int              // Skipped properties that executed no meaningful cases
	TotalDuration  time.Duration    // Total execution time
	SeedMode       SeedMode         // Derived or master seed policy
	MasterSeed     int64            // Master seed (0 in derived mode)
	SeedDerivation string           // Seed derivation contract tag
	// TimedOut: a test passed TestConfig.Timeout and the run stopped at it. Its
	// goroutine may still be running, so the process should exit soon.
	TimedOut bool
	// Engine says where named-test bodies ran under --bytecode. Not reported:
	// outcomes are engine-independent; the CLI prints it on stderr.
	Engine EngineStats
	// NamedBatchFailures lists files whose named tests could not share one
	// compile (named_batch.go). Reported on stderr and in --json; never silent.
	NamedBatchFailures []BatchFailure
}

// NewSuiteResult creates a new empty suite result.
func NewSuiteResult(modulePath string) *SuiteResult {
	return &SuiteResult{
		ModulePath:    modulePath,
		Tests:         []TestResult{},
		Properties:    []PropertyResult{},
		TotalTests:    0,
		PassedTests:   0,
		FailedTests:   0,
		SkippedTests:  0,
		TotalDuration: 0,
	}
}

// AddTestResult adds a test result and updates counters.
func (sr *SuiteResult) AddTestResult(result TestResult) {
	sr.Tests = append(sr.Tests, result)
	sr.TotalTests++
	sr.TotalDuration += result.Duration

	switch result.Status {
	case StatusPass:
		sr.PassedTests++
	case StatusFail:
		sr.FailedTests++
	case StatusSkip:
		sr.SkippedTests++
	}
}

// SetSeedMetadata copies the seed-relevant fields of cfg onto the suite result.
// Both CLI aggregates call this; it is the single mutator so they cannot drift.
func (sr *SuiteResult) SetSeedMetadata(cfg TestConfig) {
	sr.SeedMode = cfg.SeedMode
	sr.MasterSeed = cfg.MasterSeed
	sr.SeedDerivation = SeedDerivationV1
	sr.ReplayTarget = cfg.ReplayTarget
}

// AddPropertyResult adds a property result and updates counters.
func (sr *SuiteResult) AddPropertyResult(result PropertyResult) {
	sr.Properties = append(sr.Properties, result)
	sr.TotalTests++
	sr.TotalDuration += result.Duration

	switch result.Status {
	case StatusPass:
		sr.PassedTests++
	case StatusFail:
		sr.FailedTests++
	case StatusSkip:
		sr.SkippedTests++
		// A skip that executed zero in-contract cases tested nothing, whatever
		// its skip_kind (no generator, unsupported contract, effectful, or an
		// unreachable requires domain). D-TRIAGE-25 ruling: B-refined.
		if result.TestsRun == 0 {
			sr.VacuousSkips++
		}
	}
}

// Success returns true if tests ran and none failed.
// An all-skipped suite (run==0, skipped>0) is NOT success — it exits non-zero.
func (sr *SuiteResult) Success() bool {
	ran := sr.PassedTests + sr.FailedTests
	return ran > 0 && sr.FailedTests == 0 && sr.VacuousSkips == 0
}

// AllSkipped returns true when every recorded test was skipped and at least
// one test was collected. This is the "NO TESTS RAN" sentinel.
func (sr *SuiteResult) AllSkipped() bool {
	return sr.SkippedTests > 0 && sr.PassedTests == 0 && sr.FailedTests == 0
}

// SuccessAllowingSkips returns true when there are no failures, even if all
// tests were skipped. Used when --allow-skips is passed.
func (sr *SuiteResult) SuccessAllowingSkips() bool {
	return sr.FailedTests == 0
}

// Summary returns a human-readable summary of the results.
func (sr *SuiteResult) Summary() string {
	if sr.TotalTests == 0 {
		return "No tests found"
	}

	return fmt.Sprintf("%d tests: %d passed, %d failed, %d skipped (%v)",
		sr.TotalTests, sr.PassedTests, sr.FailedTests, sr.SkippedTests, sr.TotalDuration)
}
