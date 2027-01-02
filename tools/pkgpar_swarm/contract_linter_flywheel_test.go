package pkgpar_swarm_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/embed"
)

func TestContractLinterFlywheelAndUplift(t *testing.T) {
	root := findRepoRoot(t)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir repo root: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(origWd)
	})

	eng := embed.New(root)
	t.Cleanup(func() {
		_ = eng.Close()
	})

	// 1. Load all 25 real sealed Held-Out + retired benchmark YAMLs (`benchmarks/{,retired/}*.yml`).
	docBytes, err := os.ReadFile(filepath.Join(root, "docs", "docs", "finetuning", "qwen4-35b-a3b.md"))
	if err != nil {
		t.Fatalf("read qwen4-35b-a3b.md: %v", err)
	}
	rowRe := regexp.MustCompile("(?m)^\\|\\s*`([a-z0-9_]+)`\\s*\\|\\s*(?:Core|Stretch)\\s*\\|")
	matches := rowRe.FindAllStringSubmatch(string(docBytes), -1)
	if len(matches) != 24 {
		t.Fatalf("expected 24 Held-Out benchmark rows in qwen4-35b-a3b.md, found %d", len(matches))
	}
	docSet := make(map[string]bool, 25)
	for _, m := range matches {
		docSet[m[1]] = true
	}
	docSet["run_length_encode"] = true

	idsVal, err := eng.Call("tools/pkgpar_swarm/clause2_selftrain_filter", "sealedHeldOutIds")
	if err != nil {
		t.Fatalf("sealedHeldOutIds: %v", err)
	}
	idsJSON, err := embed.ToJSON(idsVal)
	if err != nil {
		t.Fatalf("ToJSON(sealedHeldOutIds): %v", err)
	}
	var canonicalIDs []string
	if err := json.Unmarshal(idsJSON, &canonicalIDs); err != nil {
		t.Fatalf("unmarshal sealedHeldOutIds: %v", err)
	}
	if len(canonicalIDs) != 25 {
		t.Fatalf("expected 25 canonical sealedHeldOutIds, got %d", len(canonicalIDs))
	}
	for _, id := range canonicalIDs {
		if !docSet[id] {
			t.Fatalf("sealedHeldOutIds entry %q missing from qwen4-35b-a3b.md + retired", id)
		}
	}
	expectedSealed := canonicalIDs

	type sealYamlDoc struct {
		ID   string `json:"id"`
		Path string `json:"path"`
		YAML string `json:"yaml"`
	}
	sealItems := make([]sealYamlDoc, 0, len(expectedSealed))
	var bstPromptSample string
	for _, id := range expectedSealed {
		rel := filepath.Join("benchmarks", id+".yml")
		raw, rerr := os.ReadFile(filepath.Join(root, rel))
		if rerr != nil {
			rel = filepath.Join("benchmarks", "retired", id+".yml")
			raw, rerr = os.ReadFile(filepath.Join(root, rel))
		}
		if rerr != nil {
			t.Fatalf("missing sealed Held-Out benchmark YAML for %q: %v", id, rerr)
		}
		if id == "contract_bst_validate" {
			bstPromptSample = string(raw)
		}
		sealItems = append(sealItems, sealYamlDoc{
			ID:   id,
			Path: filepath.ToSlash(rel),
			YAML: string(raw),
		})
	}
	sealPayload, err := json.Marshal(map[string]any{"benchmarks": sealItems})
	if err != nil {
		t.Fatalf("marshal seal payload: %v", err)
	}

	// 2. Evaluate committed Queue Item 9(b)/9(e) fixture end-to-end through pure AILANG.
	fixtureBytes, err := os.ReadFile(filepath.Join(root, "tools", "pkgpar_swarm", "testdata", "contract_linter_flywheel_fixture.json"))
	if err != nil {
		t.Fatalf("read contract_linter_flywheel_fixture.json: %v", err)
	}
	valOut, err := eng.Call("tools/pkgpar_swarm/contract_linter_flywheel", "renderFlywheelBundleForTest", string(fixtureBytes), string(sealPayload), `{}`)
	if err != nil {
		t.Fatalf("renderFlywheelBundleForTest failed: %v", err)
	}
	rawOut, err := embed.ToString(valOut)
	if err != nil {
		t.Fatalf("ToString: %v", err)
	}

	var bundle struct {
		Error  string `json:"error"`
		Report struct {
			Schema             string `json:"schema"`
			SealedHeldOutCount int    `json:"sealed_heldout_count"`
			SealManifestSHA256 string `json:"seal_manifest_sha256"`
			ZeroHeldOutLeaks   bool   `json:"zero_heldout_leaks"`
			FlywheelCounts     struct {
				TotalTriples                 int `json:"total_triples"`
				AdmittedTotal                int `json:"admitted_total"`
				AdmittedZ3ProvedNonVacuous   int `json:"admitted_z3_proved_nonvacuous"`
				AdmittedTestKilledNonVacuous int `json:"admitted_test_killed_nonvacuous"`
				RejectedHeldOutOrNearDup     int `json:"rejected_heldout_or_neardup"`
				RejectedCompilerOrZ3Referee  int `json:"rejected_compiler_or_z3_referee"`
				RejectedVacuousOrUntested    int `json:"rejected_vacuous_or_untested"`
			} `json:"flywheel_counts"`
			DatasetSplit struct {
				TaskDisjoint          bool `json:"task_disjoint"`
				DistinctAdmittedTasks int  `json:"distinct_admitted_tasks"`
				TrainRows             int  `json:"train_rows"`
				ValidRows             int  `json:"valid_rows"`
			} `json:"dataset_split"`
			PairedUplift struct {
				Schema        string `json:"schema"`
				UpliftVerdict string `json:"uplift_verdict"`
				Counts        struct {
					TotalPairs                       int `json:"total_pairs"`
					BaselineLogicErrors              int `json:"baseline_logic_errors"`
					LogicErrorRescued                int `json:"logic_error_rescued"`
					LogicErrorPersisted              int `json:"logic_error_persisted"`
					BaselinePassPreserved            int `json:"baseline_pass_preserved"`
					BaselinePassRegressed            int `json:"baseline_pass_regressed"`
					TaintedPairs                     int `json:"tainted_pairs"`
					DownstreamCallerRequiresFailures int `json:"downstream_caller_requires_failures"`
				} `json:"counts"`
			} `json:"paired_uplift"`
		} `json:"report"`
		TrainJSONL string `json:"train_jsonl"`
		ValidJSONL string `json:"valid_jsonl"`
	}
	if err := json.Unmarshal([]byte(rawOut), &bundle); err != nil {
		t.Fatalf("unmarshal bundle: %v\nraw=%s", err, rawOut)
	}
	if bundle.Error != "" {
		t.Fatalf("unexpected bundle error: %s", bundle.Error)
	}
	if bundle.Report.Schema != "symbiosis/clause2-contract-flywheel-receipt/v1" {
		t.Fatalf("unexpected schema: %s", bundle.Report.Schema)
	}
	if bundle.Report.SealedHeldOutCount != 25 || !bundle.Report.ZeroHeldOutLeaks {
		t.Fatalf("expected 25 sealed Held-Out benchmarks with zero leaks, got count=%d zero_leaks=%v",
			bundle.Report.SealedHeldOutCount, bundle.Report.ZeroHeldOutLeaks)
	}
	if bundle.Report.SealManifestSHA256 != "sha256:eaf6542aab5a2866acab152c16c108044922e503cc60b62a977a609040b05b7f" {
		t.Fatalf("unexpected seal_manifest_sha256 (must match clause2_selftrain_filter.ail): %s", bundle.Report.SealManifestSHA256)
	}
	fc := bundle.Report.FlywheelCounts
	if fc.TotalTriples != 5 || fc.AdmittedTotal != 2 || fc.AdmittedZ3ProvedNonVacuous != 1 ||
		fc.AdmittedTestKilledNonVacuous != 1 || fc.RejectedHeldOutOrNearDup != 1 ||
		fc.RejectedCompilerOrZ3Referee != 1 || fc.RejectedVacuousOrUntested != 1 {
		t.Fatalf("unexpected flywheel counts: %+v", fc)
	}
	if !bundle.Report.DatasetSplit.TaskDisjoint || bundle.Report.DatasetSplit.DistinctAdmittedTasks != 2 ||
		bundle.Report.DatasetSplit.TrainRows != 1 || bundle.Report.DatasetSplit.ValidRows != 1 {
		t.Fatalf("unexpected dataset split: %+v", bundle.Report.DatasetSplit)
	}
	if !strings.Contains(bundle.TrainJSONL, `"task_id":"pkg_sunholo_auth_token_remaining_secs"`) ||
		strings.Contains(bundle.TrainJSONL, `"task_id":"pkgpar_inventory_reorder_qty"`) ||
		strings.Contains(bundle.TrainJSONL, `"contract_bst_validate"`) {
		t.Fatalf("train.jsonl violated task-disjoint split or leaked Held-Out: %s", bundle.TrainJSONL)
	}
	if !strings.Contains(bundle.ValidJSONL, `"task_id":"pkgpar_inventory_reorder_qty"`) ||
		strings.Contains(bundle.ValidJSONL, `"task_id":"pkg_sunholo_auth_token_remaining_secs"`) {
		t.Fatalf("valid.jsonl violated task-disjoint split: %s", bundle.ValidJSONL)
	}
	pu := bundle.Report.PairedUplift
	if pu.UpliftVerdict != "pass_contract_lint_uplift_bar" ||
		pu.Counts.TotalPairs != 4 ||
		pu.Counts.BaselineLogicErrors != 3 ||
		pu.Counts.LogicErrorRescued != 2 ||
		pu.Counts.LogicErrorPersisted != 1 ||
		pu.Counts.BaselinePassPreserved != 1 ||
		pu.Counts.BaselinePassRegressed != 0 ||
		pu.Counts.TaintedPairs != 0 ||
		pu.Counts.DownstreamCallerRequiresFailures != 0 {
		t.Fatalf("unexpected paired uplift report: %+v", pu)
	}

	// 3. Negative control A: disguised Held-Out prompt (different task_id, real contract_bst_validate prompt)
	// must be caught by 64-bit `std/simhash` near-duplicate sealing (`rejected_heldout_or_neardup == 1`).
	extractedPromptVal, err := eng.Call("tools/pkgpar_swarm/clause2_selftrain_filter", "extractYamlTaskPrompt", bstPromptSample)
	if err != nil {
		t.Fatalf("extractYamlTaskPrompt: %v", err)
	}
	bstPrompt, _ := embed.ToString(extractedPromptVal)
	disguisedPayload, err := json.Marshal(map[string]any{
		"triples": []map[string]any{
			{
				"triple_id":           "disguised_bst_1",
				"task_id":             "renamed_external_tree_spec",
				"module":              "ext/tree",
				"function":            "checkTree",
				"task_prompt":         bstPrompt,
				"uncontracted_source": "",
				"contracted_source":   "export pure func checkTree(x: int) -> bool\nensures { result }\ntests [(1, true)] { true }",
				"ai_check": map[string]any{
					"check":  map[string]any{"passed": true, "error_count": 0},
					"verify": map[string]any{"obligations": 1, "verified": 1, "counterexample": 0, "errors": 0},
				},
				"verify_mutants": map[string]any{
					"passed": true,
					"manifests": []map[string]any{
						{"raw_passed": true, "summary": map[string]any{"total": 1, "killed_by_proof": 1, "killed_by_test": 0, "survived": 0, "invalid": 0}},
					},
				},
				"test_report": map[string]any{"passed_tests": 1, "failed_tests": 0},
			},
		},
		"paired_trials": []map[string]any{
			// Negative control B: Opus baseline pass regresses -> must trigger `reject_frontier_regression`!
			{
				"benchmark_id":            "contract_leap_year",
				"trial":                   1,
				"baseline_passed":         false,
				"baseline_error_category": "logic_error",
				"candidate_passed":        true,
			},
			{
				"benchmark_id":     "balanced_parens",
				"trial":            1,
				"baseline_passed":  true,
				"candidate_passed": false,
				"downstream_ai_check": map[string]any{
					"check": map[string]any{"passed": true, "error_count": 0},
					"verify": map[string]any{
						"obligations":                      1,
						"verified":                         1,
						"counterexample":                   0,
						"errors":                           0,
						"uncontracted_requires_violations": []map[string]any{{"function": "uncontractedCaller"}},
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal disguised payload: %v", err)
	}
	negVal, err := eng.Call("tools/pkgpar_swarm/contract_linter_flywheel", "renderFlywheelBundleForTest", string(disguisedPayload), string(sealPayload), `{}`)
	if err != nil {
		t.Fatalf("renderFlywheelBundleForTest negative control: %v", err)
	}
	negRaw, _ := embed.ToString(negVal)
	var negBundle struct {
		Report struct {
			ZeroHeldOutLeaks bool `json:"zero_heldout_leaks"`
			FlywheelCounts   struct {
				AdmittedTotal            int `json:"admitted_total"`
				RejectedHeldOutOrNearDup int `json:"rejected_heldout_or_neardup"`
			} `json:"flywheel_counts"`
			PairedUplift struct {
				UpliftVerdict string `json:"uplift_verdict"`
				Counts        struct {
					BaselinePassRegressed            int `json:"baseline_pass_regressed"`
					DownstreamCallerRequiresFailures int `json:"downstream_caller_requires_failures"`
				} `json:"counts"`
			} `json:"paired_uplift"`
		} `json:"report"`
	}
	if err := json.Unmarshal([]byte(negRaw), &negBundle); err != nil {
		t.Fatalf("unmarshal negative control: %v\nraw=%s", err, negRaw)
	}
	if !negBundle.Report.ZeroHeldOutLeaks ||
		negBundle.Report.FlywheelCounts.AdmittedTotal != 0 ||
		negBundle.Report.FlywheelCounts.RejectedHeldOutOrNearDup != 1 {
		t.Fatalf("SimHash Held-Out near-dup seal failed to quarantine disguised prompt: %+v", negBundle.Report)
	}
	if negBundle.Report.PairedUplift.UpliftVerdict != "reject_frontier_regression" ||
		negBundle.Report.PairedUplift.Counts.BaselinePassRegressed != 1 ||
		negBundle.Report.PairedUplift.Counts.DownstreamCallerRequiresFailures != 1 {
		t.Fatalf("frontier regression or downstream caller-requires failure not caught: %+v", negBundle.Report.PairedUplift)
	}
}
