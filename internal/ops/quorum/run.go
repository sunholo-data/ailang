package quorum

import (
	"errors"
	"fmt"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/ops/eval_harness"
)

// DefaultMaxCostUSD is the per-reviewer budget cap. The cap is a guardrail
// against a runaway (e.g. a reviewer that echoes the whole doc back), not an
// expected-cost estimate.
//
// It was $0.10 until 2026-09-25, sized when docs were a few thousand tokens.
// World's docs grew to ~9-13k tokens, which prices gpt6-astra ($10/$50 per 1M)
// at $0.14-0.19 per review, so the pre-flight refused it on EVERY quorum from
// 2026-09-24 21:46Z on — the reviewer that finds real objections, silently
// reduced to N-1 (Mark, attended: raise it). $0.30 admits astra up to a ~25k
// token doc.
const DefaultMaxCostUSD = 0.30

// expectedOutputTokens is the pre-flight output estimate for the budget-cap
// PRE-check. The review output is a small structured JSON object; this is a
// generous headroom for reasoning models. Input tokens are estimated from the
// ACTUAL prompt size (see estimateInputTokens) so the cap scales with the doc
// rather than assuming a fixed worst case.
const expectedOutputTokens = 1024

// charsPerToken is a coarse tokens≈chars/4 heuristic for the pre-flight
// estimate only. The POST-check uses the provider's real token counts.
const charsPerToken = 4

// estimateInputTokens estimates prompt tokens from the built prompt + the
// reviewer system prompt, using the chars/4 heuristic with a small floor so a
// trivially short doc still reserves some budget.
func estimateInputTokens(prompt string) int {
	chars := len(prompt) + len(systemPrompt)
	tokens := chars / charsPerToken
	if tokens < 256 {
		tokens = 256
	}
	return tokens
}

// ReviewerOutcome is the full record of one reviewer seat, including the
// verdict (when present), the cost, and — when the reviewer could not run —
// an explicit absence reason. A missing reviewer is NEVER a silent pass
// (Critical Principle 2): Present=false with a non-empty AbsentReason.
type ReviewerOutcome struct {
	Model   string  `json:"model"`
	CostUSD float64 `json:"cost_usd"`

	// TokensIn/TokensOut are the provider's OWN reported token counts for this
	// reviewer seat (including any retry). They are recorded alongside CostUSD because the
	// mission-control Gate-3 chain ledger requires every metered stage to post
	// tokens_in/tokens_out, and a quorum stage could previously only supply
	// zeros: the counts were read (to derive cost) and then discarded (#708).
	// A zero here is indistinguishable from a free call, so it is a REPORTABLE
	// gap rather than a default — see TokenAccountingGaps.
	TokensIn  int `json:"tokens_in"`
	TokensOut int `json:"tokens_out"`

	// Present is true iff the reviewer ran and returned a valid verdict.
	Present bool `json:"present"`
	// AbsentReason is populated iff Present is false: one of "unreachable",
	// "budget", "auth", "unknown-model", "not-allowlisted", "invalid"
	// (malformed/gate-violating response), or "content_free" (short objection).
	AbsentReason string `json:"absent_reason,omitempty"`
	// Err carries the underlying error text for an absent reviewer (audit).
	Err string `json:"error,omitempty"`

	// Retry audit is populated only when a second invocation was attempted.
	Retried    bool   `json:"retried,omitempty"`
	FirstError string `json:"first_error,omitempty"`

	// Result is the parsed verdict when Present is true; nil otherwise.
	Result *ReviewResult `json:"result,omitempty"`

	// Salvaged is audit plus a possible veto, never a present verdict.
	Salvaged *SalvagedVerdict `json:"salvaged,omitempty"`

	// Landed seeds the catch-rate hook (design doc's "drop a reviewer whose
	// objections never land"): the doc author/evaluator later flips this to
	// true/false once they act (or don't) on the objection. null = not yet
	// adjudicated.
	Landed *bool `json:"landed"`

	// Tier labels which review pass produced this outcome: "" (empty) for the
	// Tier-1 text quorum (preserving the shipped artifact shape byte-for-byte
	// for existing Phase E consumers), "tier2" for an escalated agentic
	// verification. Additive + omitempty — a Tier-1 outcome marshals identically
	// to before.
	Tier string `json:"tier,omitempty"`
}

// TierAgentic is the Tier label for an escalated agentic-verification outcome.
const TierAgentic = "tier2"

// AbsentReason values.
const (
	ReasonUnreachable    = "unreachable"
	ReasonBudget         = "budget"
	ReasonAuth           = "auth"
	ReasonUnknownModel   = "unknown-model"
	ReasonInvalid        = "invalid"
	ReasonContentFree    = "content_free"
	ReasonNotAllowlisted = "not-allowlisted"
)

// recordContentFree records an unusable verdict without salvaging it.
func recordContentFree(out *ReviewerOutcome, err error) bool {
	if !errors.Is(err, ErrContentFree) {
		return false
	}
	out.AbsentReason = ReasonContentFree
	out.Err = err.Error()
	out.Present = false
	out.Result = nil
	out.Salvaged = nil
	return true
}

// RunReviewer runs one reviewer end-to-end with a budget cap. It NEVER returns
// a nil outcome: on any failure it returns an outcome with Present=false and a
// named AbsentReason, so the caller (the orchestrator) can degrade gracefully
// and record the absence. The error return is non-nil only for programmer
// errors (e.g. empty model id), not for provider/auth/budget failures — those
// are data on the outcome.
func RunReviewer(modelID, docPath, docBody string, maxCostUSD float64) *ReviewerOutcome {
	out := &ReviewerOutcome{Model: modelID}
	if maxCostUSD <= 0 {
		maxCostUSD = DefaultMaxCostUSD
	}

	// Resolve provider + auth. A resolve failure is a named absence, not a
	// pass. An unknown model id gets its own semantically correct reason
	// ("unknown-model") rather than being mislabeled as "auth".
	caller, mc, err := ResolveCaller(modelID)
	if err != nil {
		if errors.Is(err, ErrUnknownModel) {
			out.AbsentReason = ReasonUnknownModel
		} else {
			out.AbsentReason = ReasonAuth
		}
		out.Err = err.Error()
		return out
	}
	return runReviewerWith(caller, mc, out, docPath, docBody, maxCostUSD)
}

// runReviewerWith is the resolver-independent core of RunReviewer: given an
// already-built caller + model config, it runs the budget-capped review. Split
// out so unit tests can inject a stub caller + a synthetic ModelConfig without
// touching real providers or auth.
func runReviewerWith(caller JSONCaller, mc *eval_harness.ModelConfig, out *ReviewerOutcome, docPath, docBody string, maxCostUSD float64) *ReviewerOutcome {
	prompt := BuildPrompt(docPath, docBody)

	// PRE-flight budget cap: refuse before spending if the estimate (scaled to
	// the ACTUAL doc size) already exceeds the cap. No silent fallback — a
	// structured refusal, zero spend.
	estCost := estimateCost(mc, estimateInputTokens(prompt), expectedOutputTokens)
	if estCost > maxCostUSD {
		out.AbsentReason = ReasonBudget
		out.Err = fmt.Sprintf("estimated cost $%.4f (doc ~%d input tok) exceeds cap $%.4f (pre-flight refusal, zero spend)", estCost, estimateInputTokens(prompt), maxCostUSD)
		return out
	}

	raw, resp, cerr := caller.CallJSON(systemPrompt, prompt, reviewSchema)
	if cerr != nil {
		out.AbsentReason = ReasonUnreachable
		out.Err = cerr.Error()
		return out
	}

	// POST-flight actual cost from token counts × models.yml pricing. The same
	// counts are RECORDED, not just consumed: cost alone cannot be reconciled
	// against a provider bill, and the chain ledger mandates both (#708).
	out.TokensIn, out.TokensOut = resp.InputTokens, resp.OutputTokens
	out.CostUSD = estimateCost(mc, resp.InputTokens, resp.OutputTokens)

	result, perr := ParseReviewResult(raw)
	if perr != nil {
		if recordContentFree(out, perr) {
			return out
		}
		recordInvalid(out, raw)
		// Explain failed parsing with reported truncation, or infer a cap hit
		// only when the provider omits its finish reason. A reported limit can
		// be below the declared budget; valid votes at the cap stay present.
		if hit, inferred := capHit(resp, mc.MaxOutputTokens); hit {
			how := "finish_reason=length, reported by provider"
			if inferred {
				how = fmt.Sprintf("finish_reason not reported; inferred from tokens_out %d >= max_output_tokens %d", resp.OutputTokens, mc.MaxOutputTokens)
			}
			out.Err = fmt.Sprintf("reviewer output truncated at %d tokens (%s) — %s. Parse error: %v", resp.OutputTokens, how, capLimitClause(resp.OutputTokens, mc.MaxOutputTokens, out.Model), perr)
		} else {
			out.Err = perr.Error()
		}
		return out
	}

	out.Present = true
	out.Result = result
	return out
}

func capHit(resp *ai.Response, budget int) (hit, inferred bool) {
	if resp.FinishReason == "length" {
		return true, false
	}
	hit = resp.FinishReason == "" && budget > 0 && resp.OutputTokens >= budget
	return hit, hit
}

func capLimitClause(n, budget int, model string) string {
	if budget > 0 && n >= budget {
		return fmt.Sprintf("the response consumed the declared max_output_tokens (%d) of models.yml entry %q", budget, model)
	}
	if budget > 0 {
		return fmt.Sprintf("provider reported finish_reason=length at %d tokens, below the declared max_output_tokens (%d) of models.yml entry %q — a provider-side or context-window limit", n, budget, model)
	}
	return fmt.Sprintf("provider reported finish_reason=length at %d tokens; models.yml entry %q declares no max_output_tokens — a provider-side or context-window limit", n, model)
}

// estimateCost computes USD cost from token counts and the model's registry
// pricing through modelreg.Pricing.Cost — the one formula (M-V1-SIMPLIFY-S3
// M2; this used to be a private input+output product). Used both for the
// pre-flight cap and post-flight accounting so the two cannot drift. The
// reviewer call reports no cache split, so cache tokens are 0 here.
func estimateCost(mc *eval_harness.ModelConfig, inputTokens, outputTokens int) float64 {
	return mc.Pricing.Cost(inputTokens, outputTokens, 0, 0)
}
