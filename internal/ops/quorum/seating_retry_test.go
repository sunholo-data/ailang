package quorum

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/sunholo-data/ailang/internal/ai"
)

type retrySequence struct {
	mu    sync.Mutex
	t     *testing.T
	steps map[string][]ReviewerOutcome
	caps  map[string][]float64
}

func (s *retrySequence) run(model, path, body string, cap float64) *ReviewerOutcome {
	s.mu.Lock()
	defer s.mu.Unlock()
	if path != "doc" || body != "body" {
		s.t.Errorf("changed request: %q %q", path, body)
	}
	if s.caps == nil {
		s.caps = map[string][]float64{}
	}
	i := len(s.caps[model])
	s.caps[model] = append(s.caps[model], cap)
	if i >= len(s.steps[model]) {
		s.t.Errorf("unexpected call %s #%d", model, i+1)
		return &ReviewerOutcome{Model: model, AbsentReason: ReasonInvalid}
	}
	o := s.steps[model][i]
	o.Model = model
	return &o
}

func retryAbsent(reason, err string) ReviewerOutcome {
	return ReviewerOutcome{AbsentReason: reason, Err: err}
}

func retryVote(v Verdict) ReviewerOutcome {
	return ReviewerOutcome{Present: true, Result: &ReviewResult{Verdict: v, StrongestObjection: strings.Repeat("x", 40), Catch: "c"}}
}

func assertRetryUsage(t *testing.T, q *QuorumResult, cost float64, in, out int) {
	t.Helper()
	o, s := q.Reviewers[0], q.Synthesis
	if math.Abs(o.CostUSD-cost) > 1e-12 || o.TokensIn != in || o.TokensOut != out ||
		math.Abs(s.TotalCostUSD-cost) > 1e-12 || s.TotalTokensIn != in || s.TotalTokensOut != out {
		t.Errorf("usage: reviewer=%+v synthesis=%+v", o, s)
	}
}

// TST-CF-05
func TestContentFreeRetryMatrix(t *testing.T) {
	first := retryAbsent(ReasonContentFree, `verdict "reject", strongest_objection "Oops"`)
	invalidReject := retryAbsent(ReasonInvalid, "malformed reject")
	invalidReject.Salvaged = &SalvagedVerdict{Verdict: VerdictReject, StrongestObjection: "real veto"}
	invalidPass := retryAbsent(ReasonInvalid, "malformed pass")
	invalidPass.Salvaged = &SalvagedVerdict{Verdict: VerdictPass}
	for _, tc := range []struct {
		name    string
		a, b    ReviewerOutcome
		retried bool
		want    ReviewerOutcome
		veto    bool
	}{
		{"ordinary invalid", invalidReject, retryVote(VerdictPass), false, invalidReject, true},
		{"pass unchanged", retryVote(VerdictPass), first, false, retryVote(VerdictPass), false},
		{"reject unchanged", retryVote(VerdictReject), first, false, retryVote(VerdictReject), true},
		{"pass", first, retryVote(VerdictPass), true, retryVote(VerdictPass), false},
		{"reject", first, retryVote(VerdictReject), true, retryVote(VerdictReject), true},
		{"content_free", first, retryAbsent(ReasonContentFree, "Wait"), true, retryAbsent(ReasonContentFree, "Wait"), false},
		{"budget", first, retryAbsent(ReasonBudget, "refusal"), true, first, false},
		{"salvaged reject", first, invalidReject, true, invalidReject, true},
		{"salvaged pass", first, invalidPass, true, invalidPass, false},
		{"invalid", first, retryAbsent(ReasonInvalid, "malformed"), true, retryAbsent(ReasonInvalid, "malformed"), false},
		{"quota", first, retryAbsent(ReasonQuota, "quota exhausted"), true, retryAbsent(ReasonQuota, "quota exhausted"), false},
		{"unreachable", first, retryAbsent(ReasonUnreachable, "unreachable"), true, retryAbsent(ReasonUnreachable, "unreachable"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.a.CostUSD, tc.a.TokensIn, tc.a.TokensOut = .07, 107, 55
			tc.b.CostUSD, tc.b.TokensIn, tc.b.TokensOut = .03, 203, 81
			s := &retrySequence{t: t, steps: map[string][]ReviewerOutcome{"seat": {tc.a, tc.b}}}
			q := RunSeatedQuorum("doc", "body", "ts", Selection{Primary: []string{"seat"}}, 1, .2, nil, s.run)
			raw, err := json.Marshal(q)
			if err != nil {
				t.Fatal(err)
			}
			var artifact struct {
				Reviewers []map[string]any `json:"reviewers"`
			}
			if err := json.Unmarshal(raw, &artifact); err != nil {
				t.Fatal(err)
			}
			if len(artifact.Reviewers) != 1 || len(q.Reviewers) != 1 {
				t.Fatalf("duplicate vote: %s", raw)
			}
			o, row := q.Reviewers[0], artifact.Reviewers[0]
			wantCalls := 1
			if tc.retried {
				wantCalls = 2
				if row["retried"] != true || row["first_error"] != tc.a.Err {
					t.Errorf("retry audit missing: %s", raw)
				}
				assertRetryUsage(t, q, .10, 310, 136)
			} else {
				if _, ok := row["retried"]; ok {
					t.Error("unexpected retry metadata")
				}
				if _, ok := row["first_error"]; ok {
					t.Error("unexpected first error")
				}
				assertRetryUsage(t, q, .07, 107, 55)
			}
			if len(s.caps["seat"]) != wantCalls || o.Model != "seat" || row["model"] != "seat" ||
				o.Present != tc.want.Present || o.AbsentReason != tc.want.AbsentReason ||
				!reflect.DeepEqual(o.Result, tc.want.Result) || !reflect.DeepEqual(o.Salvaged, tc.want.Salvaged) {
				t.Errorf("calls=%v outcome=%+v want=%+v", s.caps, o, tc.want)
			}
			if tc.b.AbsentReason == ReasonBudget {
				if !strings.Contains(o.Err, first.Err) || !strings.Contains(o.Err, tc.b.Err) {
					t.Errorf("budget diagnostic: %q", o.Err)
				}
			} else if o.Err != tc.want.Err {
				t.Errorf("error = %q, want %q", o.Err, tc.want.Err)
			}
			veto := false
			for _, objection := range q.Synthesis.BlockingObjections {
				veto = veto || strings.HasPrefix(objection, "seat")
			}
			if veto != tc.veto {
				t.Errorf("unexpected seat veto: %+v", q.Synthesis)
			}
		})
	}
}

// TST-CF-06
func TestContentFreeRetryBudget(t *testing.T) {
	for _, tc := range []struct {
		name      string
		cap, cost float64
		want      []float64
	}{
		{"explicit", .2, .07, []float64{.2, .13}},
		{"default zero", 0, .07, []float64{.3, .23}},
		{"default negative", -1, .07, []float64{.3, .23}},
		{"exhausted", .2, .2, []float64{.2}},
		{"overspent", .2, .21, []float64{.2}},
		{"subscription", .2, 0, []float64{.2, .2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := retryAbsent(ReasonContentFree, "Oops")
			a.CostUSD = tc.cost
			s := &retrySequence{t: t, steps: map[string][]ReviewerOutcome{"seat": {a, retryVote(VerdictPass)}}}
			q := RunSeatedQuorum("doc", "body", "ts", Selection{Primary: []string{"seat"}}, 1, tc.cap, nil, s.run)
			got := s.caps["seat"]
			if len(got) != len(tc.want) {
				t.Fatalf("calls=%v want=%v", got, tc.want)
			}
			for i, cap := range got {
				if math.Abs(cap-tc.want[i]) > 1e-12 {
					t.Errorf("cap %d = %v want %v", i, cap, tc.want[i])
				}
			}
			o := q.Reviewers[0]
			if len(got) == 1 && (o.Present || o.AbsentReason != ReasonContentFree || !strings.Contains(o.Err, "Oops") || !strings.Contains(o.Err, "exhaust")) {
				t.Errorf("exhausted outcome=%+v", o)
			}
			if len(got) == 1 && (o.Retried || o.FirstError != "") {
				t.Errorf("skipped retry recorded as attempted: %+v", o)
			}
			if len(got) == 2 && (!o.Retried || o.FirstError != a.Err || !o.Present || o.Err != "") {
				t.Errorf("successful retry missing valid vote or audit: %+v", o)
			}
			assertRetryUsage(t, q, tc.cost, 0, 0)
		})
	}
	t.Run("preflight", func(t *testing.T) {
		first := &stubCaller{raw: contentFreeJSON(VerdictReject, "Oops", "Oops"), resp: &ai.Response{InputTokens: 199000}}
		refused := &stubCaller{raw: salvageValidPass, resp: &ai.Response{InputTokens: 200, OutputTokens: 100}}
		calls := 0
		q := RunSeatedQuorum("doc", "body", "ts", Selection{Primary: []string{"seat"}}, 1, .2, nil,
			func(m, p, b string, cap float64) *ReviewerOutcome {
				calls++
				stub := first
				if calls > 1 {
					stub = refused
				}
				return runReviewerWith(stub, cheapModel(), &ReviewerOutcome{Model: m}, p, b, cap)
			})
		o := q.Reviewers[0]
		if calls != 2 || refused.gotSchema != "" || o.Present || o.AbsentReason != ReasonContentFree ||
			!strings.Contains(o.Err, "pre-flight refusal") || !strings.Contains(o.Err, "Oops") ||
			!o.Retried || !strings.Contains(o.FirstError, `"Oops"`) {
			t.Errorf("preflight retry: calls=%d invoked=%v outcome=%+v", calls, refused.gotSchema != "", o)
		}
		assertRetryUsage(t, q, .199, 199000, 0)
	})
}

// TST-CF-07
func TestContentFreeRefillAndVeto(t *testing.T) {
	for _, tc := range []struct {
		name, second, peer string
		reason             string
		salvaged           Verdict
		want               SynthesisVerdict
	}{
		{"two fillers", contentFreeJSON(VerdictReject, "Wait", "Wait"), salvageValidPass, ReasonContentFree, "", SynthProceed},
		{"salvaged veto", F2, salvageValidPass, ReasonInvalid, VerdictReject, SynthBlocked},
		{"peer veto", contentFreeJSON(VerdictReject, "Wait", "Wait"), contentFreeJSON(VerdictReject, strings.Repeat("x", 40), "c"), ReasonContentFree, "", SynthBlocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			steps := map[string][]string{"gemini": {contentFreeJSON(VerdictReject, "Oops", "Oops"), tc.second}, "peer": {tc.peer}, "other": {salvageValidPass}, "reserve": {salvageValidPass}}
			var mu sync.Mutex
			caps := map[string][]float64{}
			run := func(m, p, b string, cap float64) *ReviewerOutcome {
				mu.Lock()
				i := len(caps[m])
				caps[m] = append(caps[m], cap)
				mu.Unlock()
				if i >= len(steps[m]) {
					t.Errorf("unexpected call %s #%d", m, i+1)
					return &ReviewerOutcome{Model: m, AbsentReason: ReasonInvalid}
				}
				stub := &stubCaller{raw: steps[m][i], resp: &ai.Response{InputTokens: 100, OutputTokens: 55}}
				return runReviewerWith(stub, cheapModel(), &ReviewerOutcome{Model: m}, p, b, cap)
			}
			q := RunSeatedQuorum("doc", "body", "ts", Selection{Primary: []string{"gemini", "peer", "other"}, Reserve: []string{"reserve"}}, 3, .3, nil, run)
			if presentCount(q) != 3 || len(q.Reviewers) != 4 || len(caps["gemini"]) != 2 || len(caps["reserve"]) != 1 || caps["reserve"][0] != .3 ||
				q.Reviewers[0].Present || q.Reviewers[0].Result != nil ||
				(tc.salvaged == "" && q.Reviewers[0].Salvaged != nil) ||
				q.Synthesis.Verdict != tc.want || !reflect.DeepEqual(q.Synthesis.AbsentReviewers, []AbsentNote{{Model: "gemini", Reason: tc.reason, SalvagedVerdict: tc.salvaged}}) {
				t.Errorf("calls=%v synthesis=%+v", caps, q.Synthesis)
			}
		})
	}
}

// TST-CF-08
func TestContentFreeSeatCoverage(t *testing.T) {
	short := retryAbsent(ReasonContentFree, `verdict "pass", strongest_objection "Fine"`)
	pass := retryVote(VerdictPass)
	for _, tc := range []struct {
		name     string
		sel      Selection
		steps    map[string][]ReviewerOutcome
		calls    map[string]int
		want     SynthesisVerdict
		lastTier string
	}{
		{"primary recovery", Selection{Primary: []string{"a"}, Reserve: []string{"b"}, Refused: []string{"x"}}, map[string][]ReviewerOutcome{"a": {short, pass}}, map[string]int{"a": 2}, SynthProceed, ""},
		{"reserve recovery", Selection{Primary: []string{"a"}, Reserve: []string{"b"}}, map[string][]ReviewerOutcome{"a": {short, short}, "b": {short, pass}}, map[string]int{"a": 2, "b": 2}, SynthProceed, ""},
		{"recalled recovery", Selection{Primary: []string{"a"}, Reserve: []string{"b"}, Benched: []string{"z"}}, map[string][]ReviewerOutcome{"a": {short, short}, "b": {short, short}, "z": {short, pass}}, map[string]int{"a": 2, "b": 2, "z": 2}, SynthProceed, TierAuthorVendor},
		{"zero signal", Selection{Primary: []string{"a", "b"}}, map[string][]ReviewerOutcome{"a": {short, short}, "b": {short, short}}, map[string]int{"a": 2, "b": 2}, SynthBlocked, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &retrySequence{t: t, steps: tc.steps}
			q := RunSeatedQuorum("doc", "body", "ts", tc.sel, len(tc.sel.Primary), .3, &ControllerReview{Verdict: VerdictPass}, s.run)
			calls := map[string]int{}
			for m, caps := range s.caps {
				calls[m] = len(caps)
			}
			if !reflect.DeepEqual(calls, tc.calls) || q.Synthesis.Verdict != tc.want || q.Reviewers[len(q.Reviewers)-1].Tier != tc.lastTier {
				t.Errorf("calls=%v synthesis=%+v", calls, q.Synthesis)
			}
			if len(tc.sel.Refused) > 0 && (len(q.Reviewers) != 2 || q.Reviewers[1].Model != "x" || q.Reviewers[1].AbsentReason != ReasonNotAllowlisted) {
				t.Errorf("refused seat missing: %+v", q.Reviewers)
			}
			if tc.want == SynthBlocked && (presentCount(q) != 0 || len(q.Synthesis.AbsentReviewers) != 2) {
				t.Errorf("zero-signal absences: %+v", q.Synthesis)
			}
		})
	}
	s := &retrySequence{t: t, steps: map[string][]ReviewerOutcome{"a": {short, pass}}}
	q := RunQuorum("doc", "body", "ts", []string{"a"}, .3, nil, s.run)
	if len(s.caps["a"]) != 1 || q.Reviewers[0].AbsentReason != ReasonContentFree || q.Synthesis.Verdict != SynthBlocked {
		t.Errorf("unseated quorum retried: %v %+v", s.caps, q.Synthesis)
	}
}
