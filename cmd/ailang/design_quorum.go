//go:build !ailang_lang

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/ops/mission"
	"github.com/sunholo-data/ailang/internal/ops/mission/quorum"
)

// runDesignQuorum implements `ailang design-quorum` (M-MISSION-FLEET-AB Phase B2):
// it runs N reviewers from different vendors in parallel into one quorum verdict,
// records a machine JSON artifact + an optional mission-log markdown block, and
// degrades gracefully to N-1 (naming any absent reviewer). The Claude
// controller's own review is IN-SESSION (not an API call) and can be folded in
// via flags.
//
// Reviewer POOL (Mark, attended 2026-09-25; OpenAI seat -> gpt6-1-sol 2026-09-30; Google seat -> gemini-4-argon 2026-10-13;
// OpenAI seat onto the codex subscription lane 2026-11-16, D-FLEET-20; 2026-11-25, Mark attended:
// "codex astra, gemini carbon, fable, glm 5-3, kimi"): codex:gpt-6.3-astra (OpenAI), gemini-4-carbon
// (Google), oc-glm-5-3 (Z-AI), oc-kimi-k3 (Moonshot) and claude-fable-5-2@claude-p
// (Anthropic, subscription); three seats per doc, rotated per doc, distinct
// vendors preferred, absent seats replaced from the pool. The AUTHOR'S vendor
// sits out: "if anthropic does the design, it doesn't review; if astra does the
// design, it's not on the quorum." It is recalled, labelled, only when nobody else
// answers. See quorum/seating.go. This retires the hand-applied "substitute gpt5-6-sol on
// astra's turn" workaround, which still had OpenAI reviewing OpenAI.
//
// History: OpenAI seat gpt5-6-sol -> gpt6-astra (2026-09-05) -> gpt6-1-sol (2026-09-30,
// Mark: "6.1 sol also replaces the quorum review slot") -> codex:gpt-6.1-sol (2026-11-16,
// D-FLEET-20 A: the gpt6-1-sol row bills the metered API, whose org has no credits, so the
// seat was ABSENT on every quorum; the same model now runs on the ChatGPT subscription via
// `codex exec`, as the mission roles do); Z-AI seat oc-glm-5-2 -> oc-glm-5-3 (2026-09-25).
func runDesignQuorum() {
	fs := flag.NewFlagSet("design-quorum", flag.ExitOnError)
	reviewers := fs.String("reviewers", defaultQuorumPool, "comma-separated reviewer POOL (models.yml ids, or "+quorum.ClaudeReviewerID+"); --seats of them review each doc")
	seats := fs.Int("seats", quorum.DefaultSeats, "independent reviewers per doc, drawn from the pool")
	author := fs.String("author", config.MissionDesignAuthor(), "model or lane that WROTE the doc (e.g. claude:claude-opus-5-6, codex:gpt-6.2-sol); its vendor sits out")
	maxCost := fs.Float64("max-cost-usd", quorum.DefaultMaxCostUSD, "per-reviewer budget cap in USD")
	artifactDir := fs.String("artifact-dir", quorum.ArtifactDir, "directory for the machine JSON artifact")
	logPath := fs.String("mission-log", "", "optional mission log path to append the markdown block")
	ctrlVerdict := fs.String("controller-verdict", "", "the Claude controller's IN-SESSION verdict (pass|reject); NOT an API call")
	ctrlNote := fs.String("controller-note", "", "the controller's in-session note (required if --controller-verdict set)")
	asJSON := fs.Bool("json", false, "print the full quorum result JSON to stdout")
	fs.Usage = func() { fmt.Fprint(os.Stderr, designQuorumHelp) }
	_ = parseNormalizedFlags(fs, os.Args[2:])

	docPath, docBody, err := readDoc(fs.Args())
	if err != nil {
		fmt.Fprintf(os.Stderr, "design-quorum: %v\n", err)
		os.Exit(1)
	}

	var controller *quorum.ControllerReview
	if *ctrlVerdict != "" {
		v := quorum.Verdict(strings.ToLower(*ctrlVerdict))
		if v != quorum.VerdictPass && v != quorum.VerdictReject {
			fmt.Fprintf(os.Stderr, "design-quorum: --controller-verdict must be pass or reject\n")
			os.Exit(2)
		}
		if strings.TrimSpace(*ctrlNote) == "" {
			fmt.Fprintf(os.Stderr, "design-quorum: --controller-note is required when --controller-verdict is set (no silent controller pass)\n")
			os.Exit(2)
		}
		controller = &quorum.ControllerReview{Verdict: v, Note: *ctrlNote}
	}

	models := splitCSV(*reviewers)
	if len(models) == 0 {
		fmt.Fprintln(os.Stderr, "design-quorum: no reviewers specified")
		os.Exit(2)
	}

	authorID := *author
	if authorID == "" {
		// The Claude controller is the usual author in an attended session; assume
		// it rather than let Anthropic review its own doc, and say so.
		authorID = "claude (assumed — pass --author)"
		fmt.Fprintln(os.Stderr, "design-quorum: no --author given; assuming a Claude author, so the Anthropic seat sits out")
	} else if quorum.VendorOf(authorID) == "" {
		fmt.Fprintf(os.Stderr, "design-quorum: author %q is not a recognised vendor — nobody sits out\n", authorID)
	}
	sel := quorum.SelectReviewers(models, authorID, docPath, *seats)
	fmt.Fprintf(os.Stderr, "design-quorum: author %s — seated %s; reserve %s; sitting out %s\n",
		authorID, csvOrNone(sel.Primary), csvOrNone(sel.Reserve), csvOrNone(sel.Benched))

	isoTS := time.Now().UTC().Format(time.RFC3339)
	result := quorum.RunSeatedQuorum(docPath, docBody, isoTS, sel, *seats, *maxCost, controller, quorumSeatRouter)
	for _, o := range result.Reviewers {
		if o.Tier == quorum.TierAuthorVendor {
			fmt.Fprintf(os.Stderr, "design-quorum: every independent reviewer was absent — recalled the author's vendor (%s), labelled same-vendor\n", o.Model)
		}
	}

	// Always write the machine artifact (seeds Phase E).
	artPath, aerr := quorum.WriteJSONArtifact(*artifactDir, result)
	if aerr != nil {
		fmt.Fprintf(os.Stderr, "design-quorum: %v\n", aerr)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "quorum artifact: %s\n", artPath)

	// LOUD, non-blocking: a reviewer billed with zero reported tokens leaves the
	// Gate-3 chain ledger unreconcilable, and a zero there reads exactly like a
	// free call. Name it rather than let it pass silently (#708). This never
	// changes the exit code — an unreconcilable reviewer must not wedge a
	// quorum the loop depends on.
	for _, gap := range result.TokenAccountingGaps() {
		fmt.Fprintf(os.Stderr, "design-quorum: TOKEN ACCOUNTING GAP — %s\n", gap)
	}

	// Optionally append the human markdown block to the mission log.
	if *logPath != "" {
		if _, lerr := quorum.AppendMarkdownToLog(*logPath, result); lerr != nil {
			fmt.Fprintf(os.Stderr, "design-quorum: %v\n", lerr)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "mission-log block appended: %s\n", *logPath)
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(result)
	} else {
		fmt.Print(quorum.MarkdownBlock(result))
	}

	// Exit code encodes the synthesis: proceed = 0, blocked = 3 (distinct from
	// usage/IO errors) so a caller can gate on it.
	if result.Synthesis.Verdict == quorum.SynthBlocked {
		os.Exit(3)
	}
}

const designQuorumHelp = `ailang design-quorum — N-reviewer quorum verdict on a design doc (fleet Phase B)

USAGE:
  ailang design-quorum <doc.md> [flags]
  ailang design-quorum --author codex:gpt-6.3-astra < doc.md

FLAGS:
  --reviewers <csv>          reviewer POOL (default codex:gpt-6.3-astra,gemini-4-neon,oc-glm-5-4,
                             oc-kimi-k3-1-pro,claude-fable-5-2@claude-p)
  --seats <n>                reviewers per doc, drawn from the pool (default 3)
  --max-cost-usd <n>         per-reviewer budget cap in USD (default 0.30)
  --author <model>           the doc's author; its vendor sits out (see below)
  --artifact-dir <dir>       machine JSON artifact dir (default .ailang/state/mission-quorum)
  --mission-log <path>       append the human markdown block to this mission log
  --controller-verdict <v>   the Claude controller's IN-SESSION verdict (pass|reject) — NOT an API call
  --controller-note <text>   the controller's in-session note (required with --controller-verdict)
  --json                     print the full quorum result JSON to stdout

BEHAVIOR:
  Runs the reviewers IN PARALLEL (reject-by-default). Synthesis: any present
  reviewer (or the controller) rejects → BLOCKED (objection returns to author);
  all present pass → PROCEED. An unreachable/over-budget/mis-auth reviewer is
  recorded by NAME with its reason and the quorum degrades to N-1 — never a
  silent pass. Always writes a machine JSON artifact; optionally appends a
  mission-log markdown block.

  SEATING: --seats reviewers (default 3) are drawn from the --reviewers pool,
  rotated per doc (the same doc gets the same seats every round) and preferring
  distinct vendors; an absent seat is replaced from the rest of the pool.
  AUTHOR'S VENDOR SITS OUT: pass --author (or MISSION_DESIGN_AUTHOR) with the
  model that wrote the doc. Reviewers from that vendor are benched, and come
  back — labelled same-vendor — only if nobody else in the pool answers. With no
  author given, a Claude author is assumed. The OpenAI seat (codex:gpt-6.3-astra)
  runs "codex exec" on the ChatGPT subscription, never the API key, read-only
  in an empty directory; it is absent (quota) when the Codex bucket is blocked.
  A "codex:<model>" pool entry takes that lane. The Anthropic seat
  (claude-fable-5-2@claude-p) runs "claude -p" on the subscription, never the
  API key, with tools, settings and MCP off; it is absent (quota) when the
  Anthropic bucket is measurably over its mission ration, and still runs when
  the quota cannot be read (an unreadable quota is not an exhausted one).

EXIT CODES:
  0 = proceed   3 = blocked   1/2 = IO or usage error

SEE ALSO:
  ailang design-review — a single reviewer verdict.
`

// defaultQuorumPool is the reviewer pool, one model per vendor. --seats of them
// review each doc; the author's vendor sits out. Extend the pool here.
const defaultQuorumPool = quorum.CodexReviewerID + ",gemini-4-neon,oc-glm-5-4,oc-kimi-k3-1-pro," + quorum.ClaudeReviewerID

// quorumSeatRunner runs one seat: the Anthropic seat over the subscription (unless
// the Anthropic bucket is measurably over its mission ration — the ration is what
// keeps attended sessions' headroom), every other seat through models.yml.
func quorumSeatRunner(model, docPath, docBody string, maxCostUSD float64) *quorum.ReviewerOutcome {
	if !strings.HasSuffix(model, quorum.ClaudeReviewerSuffix) {
		return quorum.RunReviewer(model, docPath, docBody, maxCostUSD)
	}
	if a := mission.ObserveAnthropicQuota(time.Now()); anthropicSeatRefused(a) {
		return &quorum.ReviewerOutcome{
			Model:        model,
			AbsentReason: quorum.ReasonQuota,
			Err:          "Anthropic bucket blocked by the mission ration: " + a.Reason,
		}
	}
	return quorum.RunClaudeSubscriptionReviewer(strings.TrimSuffix(model, quorum.ClaudeReviewerSuffix), docPath, docBody)
}

// anthropicSeatRefused reports whether the Anthropic seat sits out on this quota reading.
//
// AN UNREADABLE QUOTA IS NOT AN EXHAUSTED ONE (D-FLEET-28, Mark, attended 2026-11-16).
// Blocked() is true for "unknown" as well as "over"; with the usage endpoint answering
// 429 and the `claude -p /usage` fallback dead, gating on Blocked() kept the seat absent
// on every quorum. The driver's tested rule is the opposite (tools/launchd/lib/
// lane-probe.sh, test_anthropic_quota_admission.sh): "unknown" runs, because a
// subscription call costs nothing metered and a genuinely exhausted bucket fails the
// call itself, which records the seat absent anyway. Every MEASURED refusal still
// refuses: "over", and "expired" (a stale window, which the driver also refuses).
// Blocked() itself is unchanged — it drives admission and `mission quota --over` (HD-2a).
func anthropicSeatRefused(a mission.AnthropicQuotaObservation) bool {
	return a.Blocked() && a.State != "unknown"
}

func csvOrNone(xs []string) string {
	if len(xs) == 0 {
		return "none"
	}
	return strings.Join(xs, ",")
}
