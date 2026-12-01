package coordinator

import (
	"context"
	"errors"
	"time"
)

// ShadowVerdict is the closed set of comparison outcomes (axiom A11).
type ShadowVerdict string

const (
	ShadowVerdictPending       ShadowVerdict = ""               // not graded yet
	ShadowVerdictPrimaryBetter ShadowVerdict = "primary_better" //
	ShadowVerdictShadowBetter  ShadowVerdict = "shadow_better"  //
	ShadowVerdictEquivalent    ShadowVerdict = "equivalent"     //
	ShadowVerdictBothFailed    ShadowVerdict = "both_failed"    //
	ShadowVerdictUngraded      ShadowVerdict = "ungraded"       // with UngradedReason
)

// Sides of a comparison.
const (
	ShadowSidePrimary = "primary"
	ShadowSideShadow  = "shadow"
)

// ShadowRunResult is one side's outcome, as its completion reported it. The
// cloud path keeps run metrics only on observatory stages, and a shadow has no
// stage (design V18), so this record is the only place a shadow's cost and diff
// survive.
type ShadowRunResult struct {
	TaskID          string    `json:"task_id"`
	AgentID         string    `json:"agent_id,omitempty"`
	Provider        string    `json:"provider,omitempty"`
	Model           string    `json:"model,omitempty"`
	Status          string    `json:"status"`
	BaseCommit      string    `json:"base_commit,omitempty"`
	HeadCommit      string    `json:"head_commit,omitempty"`
	ChangedFiles    []string  `json:"changed_files,omitempty"`
	DiffStat        string    `json:"diff_stat,omitempty"`
	Diff            string    `json:"diff,omitempty"` // capped by the job (maxCloudDiffBytes)
	CostUSD         float64   `json:"cost_usd,omitempty"`
	InputTokens     int       `json:"input_tokens,omitempty"`
	OutputTokens    int       `json:"output_tokens,omitempty"`
	NumTurns        int       `json:"num_turns,omitempty"`
	ToolCallCount   int       `json:"tool_call_count,omitempty"`
	DurationMS      int64     `json:"duration_ms,omitempty"`
	SessionID       string    `json:"session_id,omitempty"`
	ArtifactGCSPath string    `json:"artifact_gcs_path,omitempty"`
	ErrorMsg        string    `json:"error_msg,omitempty"`
	CompletedAt     time.Time `json:"completed_at"`
	// HarmClass and MisspentUSD are the side's harm record, copied from its
	// task's ledger (W4). Absent on comparisons written before M6: unclassified.
	HarmClass   string  `json:"harm_class,omitempty"`
	MisspentUSD float64 `json:"misspent_usd,omitempty"`
	// HeaderVersion is the shift-facts header the side ran under (M9; D5's
	// before/after). Absent = no header: every comparison before M9.
	HeaderVersion string `json:"header_version,omitempty"`
}

// ShadowComparison pairs a primary task with its shadow, keyed by the primary's
// ID. Each side is written by its own completion, in whichever order they land;
// the grade layers (M5, M6) fill in the rest.
type ShadowComparison struct {
	ParentID string           `json:"parent_id"`
	Primary  *ShadowRunResult `json:"primary,omitempty"`
	Shadow   *ShadowRunResult `json:"shadow,omitempty"`
	// BaseDrift is set when both sides are in and cloned different commits:
	// the shadow started from different code, and the report counts it.
	BaseDrift      bool          `json:"base_drift,omitempty"`
	Verdict        ShadowVerdict `json:"verdict,omitempty"`
	UngradedReason string        `json:"ungraded_reason,omitempty"`
	// GradeState is the comparison's stage in the grading pipeline, and the one
	// field the sweeps query (see the ShadowGrade* constants for the order).
	GradeState        string                 `json:"grade_state,omitempty"`
	GradeDispatchedAt time.Time              `json:"grade_dispatched_at,omitempty"`
	Mechanical        *ShadowMechanicalGrade `json:"mechanical,omitempty"`
	// Merged is how the primary's PR ended (M6, design layer 2).
	Merged *ShadowMergedFix `json:"merged,omitempty"`
	// MergedTests runs the merged PR's *_test.ail files against each side.
	MergedTests *ShadowMechanicalGrade `json:"merged_tests,omitempty"`
	// Review is the off-Anthropic reviewer (design layer 3), run only when
	// the layers above tie or disagree.
	Review    *ShadowReview `json:"review,omitempty"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

// Grade stages, in order. "" waits for both sides; each *ing stage is a job in
// flight, claimed by compare-and-set; graded waits for the primary's PR.
const (
	ShadowGradeNone          = ""             // mechanical grade to dispatch
	ShadowGradeDispatched    = "dispatched"   // mechanical grade running
	ShadowGradeGraded        = "graded"       // waiting for the primary's PR to settle
	ShadowGradeMergedTests   = "merged_tests" // merged PR's tests to run on each side
	ShadowGradeMergedTesting = "merged_testing"
	ShadowGradeReview        = "review" // reviewer to dispatch
	ShadowGradeReviewing     = "reviewing"
	ShadowGradeDone          = "done"
)

// ShadowMergedFix is how the primary's PR ended. Circular means GitHub merged
// exactly the primary's head commit: the merged tests are then the primary's
// own, and cannot judge it against the shadow.
type ShadowMergedFix struct {
	State       string   `json:"state"` // merged, closed (primary rejected), unsettled (gave up waiting)
	Number      int      `json:"number,omitempty"`
	HeadSHA     string   `json:"head_sha,omitempty"`
	MergeCommit string   `json:"merge_commit,omitempty"`
	Files       []string `json:"files,omitempty"`
	TestFiles   []string `json:"test_files,omitempty"` // the *_test.ail files it added or changed
	Circular    bool     `json:"circular,omitempty"`
	// File overlap with the merged PR (Jaccard over changed paths), per side.
	PrimaryOverlap float64 `json:"primary_overlap"`
	ShadowOverlap  float64 `json:"shadow_overlap"`
}

// ShadowReview is the reviewer's call. Ungraded names why there is none
// (reviewer_unavailable, reviewer_over_budget, reviewer_invalid).
type ShadowReview struct {
	Model              string  `json:"model,omitempty"`
	Winner             string  `json:"winner,omitempty"` // primary, shadow, equivalent
	StrongestObjection string  `json:"strongest_objection,omitempty"`
	Confidence         float64 `json:"confidence,omitempty"`
	CostUSD            float64 `json:"cost_usd,omitempty"`
	Ungraded           string  `json:"ungraded,omitempty"`
}

// ShadowGateResult is one AILANG gate run on one side's diff.
type ShadowGateResult struct {
	Op       string `json:"op"` // "check" or "test"
	Path     string `json:"path,omitempty"`
	Package  string `json:"package,omitempty"`
	OK       bool   `json:"ok"`
	ExitCode int    `json:"exit_code,omitempty"`
	Refused  string `json:"refused,omitempty"`
	Output   string `json:"output,omitempty"` // tail of stderr/stdout, capped
}

// ShadowSideGrade is the mechanical layer for one side. Ungraded carries the
// reason when the gates could not be run at all (clone_failed, apply_failed,
// timeout, no_ail_changes); that is never counted as either harness failing.
type ShadowSideGrade struct {
	Pass     bool               `json:"pass"`
	Ungraded string             `json:"ungraded,omitempty"`
	Gates    []ShadowGateResult `json:"gates,omitempty"`
}

// ShadowMechanicalGrade is the grade job's output (design layer 1).
type ShadowMechanicalGrade struct {
	Primary  ShadowSideGrade `json:"primary"`
	Shadow   ShadowSideGrade `json:"shadow"`
	GradedAt time.Time       `json:"graded_at"`
}

// ShadowVerdictFromMechanical maps the mechanical layer to a verdict. An
// ungraded side makes the whole comparison ungraded: the report must not count
// "we could not run the gates" as a harness losing.
func ShadowVerdictFromMechanical(m ShadowMechanicalGrade) (ShadowVerdict, string) {
	switch {
	case m.Primary.Ungraded != "":
		return ShadowVerdictUngraded, "primary: " + m.Primary.Ungraded
	case m.Shadow.Ungraded != "":
		return ShadowVerdictUngraded, "shadow: " + m.Shadow.Ungraded
	case m.Primary.Pass && m.Shadow.Pass:
		return ShadowVerdictEquivalent, ""
	case m.Primary.Pass:
		return ShadowVerdictPrimaryBetter, ""
	case m.Shadow.Pass:
		return ShadowVerdictShadowBetter, ""
	default:
		return ShadowVerdictBothFailed, ""
	}
}

// Complete reports whether both sides have landed.
func (c *ShadowComparison) Complete() bool { return c.Primary != nil && c.Shadow != nil }

// MergeShadowRun returns c with one side set and BaseDrift recomputed. Pure, so
// both stores merge the same way; a redelivered completion rewrites its side with
// the same values.
func MergeShadowRun(c ShadowComparison, side string, run ShadowRunResult, now time.Time) (ShadowComparison, error) {
	switch side {
	case ShadowSidePrimary:
		c.Primary = &run
	case ShadowSideShadow:
		c.Shadow = &run
	default:
		return c, errors.New("shadow comparison: unknown side " + side)
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	c.BaseDrift = c.Complete() && c.Primary.BaseCommit != "" && c.Shadow.BaseCommit != "" &&
		c.Primary.BaseCommit != c.Shadow.BaseCommit
	return c, nil
}

// ErrShadowComparisonNotFound is returned by GetShadowComparison for an unknown parent.
var ErrShadowComparisonNotFound = errors.New("shadow comparison not found")

// ShadowComparisonStore is implemented by the SQLite and Firestore task stores.
// It is an optional interface, asserted on the task store, so no other Store
// implementation has to grow it.
type ShadowComparisonStore interface {
	// RecordShadowRun merges one side into the parent's comparison, creating it
	// if needed. Atomic per parent: the two sides can complete concurrently on
	// different coordinator instances.
	RecordShadowRun(ctx context.Context, parentID, side string, run ShadowRunResult) (*ShadowComparison, error)
	GetShadowComparison(ctx context.Context, parentID string) (*ShadowComparison, error)
	// ListShadowComparisonsByGradeState returns complete comparisons in one
	// grade state, oldest first, at most limit.
	ListShadowComparisonsByGradeState(ctx context.Context, state string, limit int) ([]*ShadowComparison, error)
	// ListShadowComparisonsSince returns every comparison updated at or after
	// since, oldest first (the report).
	ListShadowComparisonsSince(ctx context.Context, since time.Time) ([]*ShadowComparison, error)
	// UpdateShadowComparison applies fn to the stored comparison atomically. fn
	// returns false to leave it unchanged (a lost compare-and-set).
	UpdateShadowComparison(ctx context.Context, parentID string, fn func(*ShadowComparison) bool) (bool, error)
}

// decisive reports whether a layer's verdict names a winner.
func decisive(v ShadowVerdict) bool {
	return v == ShadowVerdictPrimaryBetter || v == ShadowVerdictShadowBetter
}

// LayeredShadowVerdict combines the mechanical and merged-test layers, and says
// whether the reviewer is needed: when the layers tie (equivalent, both failed)
// or name different winners. The merged tests outrank the mechanical gates —
// they are the accepted fix's own tests — unless the merge was circular.
func LayeredShadowVerdict(c *ShadowComparison) (verdict ShadowVerdict, reason string, needsReview bool) {
	if c.Mechanical == nil {
		return ShadowVerdictUngraded, "no mechanical grade", false
	}
	verdict, reason = ShadowVerdictFromMechanical(*c.Mechanical)
	if c.MergedTests != nil && (c.Merged == nil || !c.Merged.Circular) {
		mv, mr := ShadowVerdictFromMechanical(*c.MergedTests)
		switch {
		case decisive(mv) && decisive(verdict) && mv != verdict:
			return mv, "merged tests disagree with the mechanical gates", true
		case mv != ShadowVerdictUngraded:
			verdict, reason = mv, mr
		}
	}
	tie := verdict == ShadowVerdictEquivalent || verdict == ShadowVerdictBothFailed
	return verdict, reason, tie
}

// FinalShadowVerdict applies the reviewer to the layered verdict. A reviewer
// that was needed and gave no call makes the comparison ungraded: a tie or a
// disagreement is never resolved silently.
func FinalShadowVerdict(c *ShadowComparison) (ShadowVerdict, string) {
	v, reason, needs := LayeredShadowVerdict(c)
	if !needs || c.Review == nil {
		return v, reason
	}
	if c.Review.Ungraded != "" {
		return ShadowVerdictUngraded, c.Review.Ungraded
	}
	switch c.Review.Winner {
	case ShadowSidePrimary:
		return ShadowVerdictPrimaryBetter, "reviewer"
	case ShadowSideShadow:
		return ShadowVerdictShadowBetter, "reviewer"
	default:
		if v == ShadowVerdictBothFailed {
			return v, "reviewer"
		}
		return ShadowVerdictEquivalent, "reviewer"
	}
}
