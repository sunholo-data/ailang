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

func TestClause2SelfTrainRulesAndFilter(t *testing.T) {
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

	// 1. Verify sync between `isSealedHeldOutTask` and all 24 Held-Out benchmarks
	// in `docs/docs/finetuning/qwen4-35b-a3b.md` + `benchmarks/retired/run_length_encode.yml` (D-FT-17).
	docBytes, err := os.ReadFile(filepath.Join(root, "docs", "docs", "finetuning", "qwen4-35b-a3b.md"))
	if err != nil {
		t.Fatalf("read qwen4-35b-a3b.md: %v", err)
	}
	rowRe := regexp.MustCompile("(?m)^\\|\\s*`([a-z0-9_]+)`\\s*\\|\\s*(?:Core|Stretch)\\s*\\|")
	matches := rowRe.FindAllStringSubmatch(string(docBytes), -1)
	if len(matches) != 24 {
		t.Fatalf("expected 24 Held-Out benchmark rows in qwen4-35b-a3b.md, found %d", len(matches))
	}
	expectedSealed := make([]string, 0, 25)
	for _, m := range matches {
		expectedSealed = append(expectedSealed, m[1])
	}
	expectedSealed = append(expectedSealed, "run_length_encode")
	for _, id := range expectedSealed {
		val, err := eng.Call("tools/pkgpar_swarm/clause2_selftrain_rules", "isSealedHeldOutTask", id)
		if err != nil {
			t.Fatalf("isSealedHeldOutTask(%q) call failed: %v", id, err)
		}
		blocked, err := embed.ToBool(val)
		if err != nil {
			t.Fatalf("ToBool(%q): %v", id, err)
		}
		if !blocked {
			t.Fatalf("sealed Held-Out benchmark %q was NOT blocked by isSealedHeldOutTask", id)
		}
	}

	// 2. Load all 25 real sealed benchmark YAMLs (`benchmarks/<id>.yml` + `benchmarks/retired/run_length_encode.yml`)
	// and run pure AILANG Held-Out SimHash seal + G-rollout referee filter on committed fixture.
	type sealYamlDoc struct {
		ID   string `json:"id"`
		Path string `json:"path"`
		YAML string `json:"yaml"`
	}
	sealItems := make([]sealYamlDoc, 0, len(expectedSealed))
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

	fixtureBytes, err := os.ReadFile(filepath.Join(root, "tools", "pkgpar_swarm", "testdata", "clause2_onpolicy_rollouts_fixture.json"))
	if err != nil {
		t.Fatalf("read clause2 rollout fixture: %v", err)
	}
	valOut, err := eng.Call("tools/pkgpar_swarm/clause2_selftrain_filter", "renderFilterJsonForTest", string(fixtureBytes), string(sealPayload), `{}`)
	if err != nil {
		t.Fatalf("renderFilterJsonForTest failed: %v", err)
	}
	rawOut, err := embed.ToString(valOut)
	if err != nil {
		t.Fatalf("ToString failed: %v", err)
	}

	var receipt struct {
		Error              string `json:"error"`
		Schema             string `json:"schema"`
		SealedHeldOutCount int    `json:"sealed_heldout_count"`
		SealManifestSHA256 string `json:"seal_manifest_sha256"`
		ZeroHeldOutLeaks   bool   `json:"zero_heldout_leaks"`
		Counts             struct {
			TotalTasks              int `json:"total_tasks"`
			TotalRollouts           int `json:"total_rollouts"`
			AdmittedTotal           int `json:"admitted_total"`
			AdmittedSynthesis       int `json:"admitted_verified_synthesis"`
			AdmittedRepair          int `json:"admitted_compiler_guided_repair"`
			QuarantinedZeroVariance int `json:"quarantined_zero_variance"`
			RejectedHeldOutNearDup  int `json:"rejected_heldout_or_neardup"`
			RejectedOffPolicy4Bit   int `json:"rejected_off_policy_or_4bit_quant"`
			RejectedCompilerReferee int `json:"rejected_compiler_referee"`
			UnsolvedTasks           int `json:"unsolved_tasks"`
		} `json:"counts"`
		Admitted []struct {
			TaskID         string `json:"task_id"`
			RolloutID      string `json:"rollout_id"`
			AdmissionKind  string `json:"admission_kind"`
			LossMaskPolicy string `json:"loss_mask_policy"`
		} `json:"admitted"`
		QuarantinedTasks []string `json:"quarantined_zero_variance_tasks"`
		UnsolvedTasks    []string `json:"unsolved_tasks_for_clause3"`
		Decisions        []struct {
			TaskID           string `json:"task_id"`
			RolloutID        string `json:"rollout_id"`
			Verdict          string `json:"verdict"`
			IsNearDup        bool   `json:"is_neardup"`
			NearestHeldOutID string `json:"nearest_heldout_id"`
		} `json:"decisions"`
	}
	if err := json.Unmarshal([]byte(rawOut), &receipt); err != nil {
		t.Fatalf("unmarshal receipt (%s): %v", rawOut, err)
	}
	if receipt.Error != "" {
		t.Fatalf("unexpected filter error: %s", receipt.Error)
	}
	if receipt.Schema != "symbiosis/clause2-selftrain-receipt/v1" {
		t.Fatalf("unexpected schema: %q", receipt.Schema)
	}
	if receipt.SealedHeldOutCount != 25 || !strings.HasPrefix(receipt.SealManifestSHA256, "sha256:") || len(receipt.SealManifestSHA256) != 71 {
		t.Fatalf("unexpected Held-Out seal metadata: count=%d sha=%q", receipt.SealedHeldOutCount, receipt.SealManifestSHA256)
	}
	if !receipt.ZeroHeldOutLeaks {
		t.Fatalf("expected zero_heldout_leaks=true, got false")
	}
	if receipt.Counts.TotalTasks != 6 ||
		receipt.Counts.TotalRollouts != 24 ||
		receipt.Counts.AdmittedTotal != 3 ||
		receipt.Counts.AdmittedSynthesis != 1 ||
		receipt.Counts.AdmittedRepair != 2 ||
		receipt.Counts.QuarantinedZeroVariance != 4 ||
		receipt.Counts.RejectedHeldOutNearDup != 8 ||
		receipt.Counts.RejectedOffPolicy4Bit != 1 ||
		receipt.Counts.RejectedCompilerReferee != 8 ||
		receipt.Counts.UnsolvedTasks != 1 {
		t.Fatalf("unexpected Clause 2 counts: %+v", receipt.Counts)
	}
	if len(receipt.QuarantinedTasks) != 1 || receipt.QuarantinedTasks[0] != "pkgpar_inventory_stock_ledger" {
		t.Fatalf("unexpected quarantined tasks: %+v", receipt.QuarantinedTasks)
	}
	if len(receipt.UnsolvedTasks) != 1 || receipt.UnsolvedTasks[0] != "pkgpar_chess_pin_ray_solver" {
		t.Fatalf("unexpected unsolved tasks: %+v", receipt.UnsolvedTasks)
	}

	// Confirm SimHash near-duplicate catch on disguised merge_sort clone.
	caughtDisguisedClone := false
	for _, d := range receipt.Decisions {
		if d.TaskID == "synth_disguised_mergesort_clone" {
			if d.Verdict != "reject_heldout_or_neardup" || !d.IsNearDup || d.NearestHeldOutID != "merge_sort" {
				t.Fatalf("expected disguised merge_sort clone to be caught via SimHash near-dup, got %+v", d)
			}
			caughtDisguisedClone = true
		}
	}
	if !caughtDisguisedClone {
		t.Fatalf("missing decision rows for synth_disguised_mergesort_clone")
	}
}
