package quorum

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
)

func contentFreeJSON(verdict Verdict, objection, catch string) string {
	return fmt.Sprintf(`{"verdict":%q,"strongest_objection":%q,"catch":%q}`, verdict, objection, catch)
}

// TST-CF-01
func TestContentFreeBoundary(t *testing.T) {
	for _, verdict := range []Verdict{VerdictPass, VerdictReject} {
		for _, n := range []int{39, 40} {
			t.Run(fmt.Sprintf("%s/%d", verdict, n), func(t *testing.T) {
				objection := "\u3000" + strings.Repeat("界", n) + "\u2003"
				r, err := ParseReviewResult(contentFreeJSON(verdict, objection, "x"))
				directErr := ValidateReviewResult(&ReviewResult{Verdict: verdict, StrongestObjection: objection, Catch: "x"})
				if n == 39 {
					if r != nil || !errors.Is(err, ErrContentFree) || !errors.Is(directErr, ErrContentFree) {
						t.Fatalf("short objection accepted: result=%+v parse=%v validate=%v", r, err, directErr)
					}
				} else if r == nil || err != nil || directErr != nil {
					t.Fatalf("40-rune objection rejected: parse=%v validate=%v", err, directErr)
				}
			})
		}
	}
}

// TST-CF-02
func TestContentFreeContract(t *testing.T) {
	for _, raw := range []string{
		contentFreeJSON(VerdictReject, "  ", "x"),
		contentFreeJSON(VerdictReject, "Oops", ""),
		contentFreeJSON("maybe", "Oops", "x"),
		F2,
	} {
		if r, err := ParseReviewResult(raw); r != nil || err == nil || errors.Is(err, ErrContentFree) {
			t.Errorf("invalid contract accepted: %s (%+v, %v)", raw, r, err)
		}
	}
	base := contentFreeJSON(VerdictReject, strings.Repeat("x", 40), "c")
	for _, fix := range []string{"", `,"proposed_fix":null`, `,"proposed_fix":""`, `,"proposed_fix":"f"`} {
		if _, err := ParseReviewResult(strings.TrimSuffix(base, "}") + fix + "}"); err != nil {
			t.Errorf("optional fix %q rejected: %v", fix, err)
		}
	}
}

func contentFreePaths(t *testing.T, raw, finish string) []*ReviewerOutcome {
	t.Helper()
	stub := &stubCaller{raw: raw, resp: &ai.Response{InputTokens: 1000, OutputTokens: 55, FinishReason: finish}}
	stubCodex(t, fmt.Sprintf(`{"type":"item.completed","item":{"type":"agent_message","text":%q}}
{"type":"turn.completed","usage":{"input_tokens":1200,"output_tokens":55}}`, raw), nil)
	stubClaude(t, fmt.Sprintf(`{"result":%q,"usage":{"input_tokens":800,"cache_read_input_tokens":100,"cache_creation_input_tokens":200,"output_tokens":55}}`, raw), nil)
	agent := &stubAgenticRunner{run: &AgenticRun{Success: true, Output: raw, CostUSD: .05, InputTokens: 1300, OutputTokens: 55}}
	outcomes := []*ReviewerOutcome{
		runReviewerWith(stub, cheapModel(), &ReviewerOutcome{Model: "api"}, "doc", "body", .3),
		RunCodexSubscriptionReviewer(CodexReviewerModel, "doc", "body"),
		RunClaudeSubscriptionReviewer(ClaudeReviewerModel, "doc", "body"),
		RunAgenticReviewer("agent", "doc", "body", "", .3, 0, agent.Run),
	}
	for i, o := range outcomes {
		if o.Model != []string{"api", CodexReviewerID, ClaudeReviewerID, "agent"}[i] ||
			o.TokensIn != []int{1000, 1200, 1100, 1300}[i] || o.TokensOut != 55 ||
			math.Abs(o.CostUSD-[]float64{.00111, 0, 0, .05}[i]) > 1e-12 {
			t.Errorf("path %d lost identity or usage: %+v", i, o)
		}
	}
	return outcomes
}

// TST-CF-03
func TestContentFreeReviewerPaths(t *testing.T) {
	for _, tc := range []struct {
		verdict      Verdict
		word, finish string
	}{
		{VerdictReject, "Oops", ""},
		{VerdictReject, "Wait", "length"},
		{VerdictPass, "Fine", ""},
	} {
		t.Run(tc.word, func(t *testing.T) {
			raw := fmt.Sprintf(`{"verdict":%q,"strongest_objection":%q,"catch":%q,"proposed_fix":%q}`, tc.verdict, tc.word, tc.word, tc.word)
			for _, o := range contentFreePaths(t, raw, tc.finish) {
				if o.Present || o.AbsentReason != "content_free" || o.Result != nil || o.Salvaged != nil ||
					!strings.Contains(o.Err, fmt.Sprintf("%q", tc.verdict)) || !strings.Contains(o.Err, fmt.Sprintf("%q", tc.word)) {
					t.Errorf("content-free vote: %+v", o)
				}
			}
		})
	}
}

// TST-CF-04
func TestContentFreeInvalidControls(t *testing.T) {
	for i, o := range contentFreePaths(t, F2, "length") {
		if o.Present || o.Result != nil || o.AbsentReason != ReasonInvalid || o.Err == "" {
			t.Errorf("malformed vote: %+v", o)
		}
		if i < 3 {
			if o.Salvaged == nil || o.Salvaged.Verdict != VerdictReject || o.Salvaged.StrongestObjection != `asserts "GOOS" absent` {
				t.Errorf("path %d lost salvage: %+v", i, o.Salvaged)
			}
		} else if o.Salvaged != nil {
			t.Errorf("agentic path unexpectedly salvaged: %+v", o)
		}
		if i == 0 && !strings.Contains(o.Err, "finish_reason=length") {
			t.Errorf("lost API truncation diagnostic: %s", o.Err)
		}
	}
}

func TestContentFreeMarkdownShowsRetry(t *testing.T) {
	const firstError = `content-free reviewer objection: verdict "reject", strongest_objection "Oops"`
	const passLine = "- `seat` → **pass** ($0.0000, 0/0 tok) — No blocking objection to the proposed change.\n"
	const absentLine = "- `seat` → **ABSENT** (content_free) — degraded to N-1, not a silent pass\n"
	const retryLine = "  - retried once; first reply not counted: " + firstError + "\n"
	const header = "#### Design-quorum review — `doc.md` (ts)\n\n- **Synthesis: PROCEED** (total $0.0000, 0 in / 0 out tok)\n"
	pass := ReviewerOutcome{Model: "seat", Present: true, Result: &ReviewResult{
		Verdict: VerdictPass, StrongestObjection: "No blocking objection to the proposed change.", Catch: "Checked the change.",
	}}
	absent := ReviewerOutcome{Model: "seat", AbsentReason: ReasonContentFree}
	for _, tc := range []struct {
		name       string
		outcome    ReviewerOutcome
		retried    bool
		firstError string
		want       string
	}{
		{"retried pass", pass, true, firstError, passLine + retryLine},
		{"retried absent", absent, true, firstError, absentLine + retryLine},
		{"not retried", pass, false, "", passLine},
		{"multiline error", pass, true, "\ncontent-free reviewer objection:\n verdict \"reject\",\r\n\tstrongest_objection \"Oops\"  ", passLine + retryLine},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := tc.outcome
			o.Retried, o.FirstError = tc.retried, tc.firstError
			q := &QuorumResult{Doc: "doc.md", ISOTimestamp: "ts", Reviewers: []*ReviewerOutcome{&o}, Synthesis: Synthesis{Verdict: SynthProceed}}
			if got, want := MarkdownBlock(q), header+tc.want; got != want {
				t.Errorf("MarkdownBlock = %q, want %q", got, want)
			}
		})
	}
}
