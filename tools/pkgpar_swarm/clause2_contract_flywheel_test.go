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

func TestClause2ContractFlywheelRulesAndPoolBuilder(t *testing.T) {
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

	// 1. Verify sync between `isQuarantinedEvalBenchmarkId` and all 34 quarantined
	// benchmarks: 24 Held-Out (`docs/docs/finetuning/qwen4-35b-a3b.md`) +
	// 1 retired (`run_length_encode`) + 9 Frontier/Reimplement (`m-finetune-corpus-v2.md:113`).
	docBytes, err := os.ReadFile(filepath.Join(root, "docs", "docs", "finetuning", "qwen4-35b-a3b.md"))
	if err != nil {
		t.Fatalf("read qwen4-35b-a3b.md: %v", err)
	}
	rowRe := regexp.MustCompile("(?m)^\\|\\s*`([a-z0-9_]+)`\\s*\\|\\s*(?:Core|Stretch)\\s*\\|")
	matches := rowRe.FindAllStringSubmatch(string(docBytes), -1)
	if len(matches) != 24 {
		t.Fatalf("expected 24 Held-Out benchmark rows in qwen4-35b-a3b.md, found %d", len(matches))
	}
	expected34 := make([]string, 0, 34)
	for _, m := range matches {
		expected34 = append(expected34, m[1])
	}
	expected34 = append(expected34, "run_length_encode")

	corpusDocBytes, err := os.ReadFile(filepath.Join(root, "design_docs", "implemented", "v1_1_0", "m-finetune-corpus-v2.md"))
	if err != nil {
		t.Fatalf("read m-finetune-corpus-v2.md: %v", err)
	}
	frontierIDs := []string{
		"docx_reimplement",
		"markdown_reimplement",
		"ssa_constant_fold",
		"contract_rle_roundtrip",
		"contract_sorted_merge",
		"commonmark_emphasis",
		"gauntlet_10",
		"legal_obligation_engine",
		"quine",
	}
	for _, fid := range frontierIDs {
		if !strings.Contains(string(corpusDocBytes), "`"+fid+"`") {
			t.Fatalf("expected frontier quarantine ID %q in m-finetune-corpus-v2.md", fid)
		}
		expected34 = append(expected34, fid)
	}

	type sealYamlDoc struct {
		ID   string `json:"id"`
		Path string `json:"path"`
		YAML string `json:"yaml"`
	}
	sealItems := make([]sealYamlDoc, 0, len(expected34))
	for _, id := range expected34 {
		val, cerr := eng.Call("tools/pkgpar_swarm/clause2_contract_flywheel_rules", "isQuarantinedEvalBenchmarkId", id)
		if cerr != nil {
			t.Fatalf("isQuarantinedEvalBenchmarkId(%q) failed: %v", id, cerr)
		}
		blocked, berr := embed.ToBool(val)
		if berr != nil || !blocked {
			t.Fatalf("quarantined benchmark %q was NOT blocked (err=%v)", id, berr)
		}

		rel := filepath.Join("benchmarks", id+".yml")
		raw, rerr := os.ReadFile(filepath.Join(root, rel))
		if rerr != nil {
			rel = filepath.Join("benchmarks", "retired", id+".yml")
			raw, rerr = os.ReadFile(filepath.Join(root, rel))
		}
		if rerr != nil {
			t.Fatalf("missing benchmark YAML for quarantined ID %q: %v", id, rerr)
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

	// 2. Execute end-to-end pure AILANG contract-triple flywheel referee & pool builder.
	fixtureBytes, err := os.ReadFile(filepath.Join(root, "tools", "pkgpar_swarm", "testdata", "clause2_contract_flywheel_fixture.json"))
	if err != nil {
		t.Fatalf("read clause2_contract_flywheel_fixture.json: %v", err)
	}
	valOut, err := eng.Call("tools/pkgpar_swarm/clause2_contract_flywheel", "renderFlywheelArtifactsForTest", string(fixtureBytes), string(sealPayload), `{}`)
	if err != nil {
		t.Fatalf("renderFlywheelArtifactsForTest failed: %v", err)
	}
	rawOut, err := embed.ToString(valOut)
	if err != nil {
		t.Fatalf("ToString failed: %v", err)
	}

	var bundle struct {
		Error         string `json:"error"`
		Train12BJSONL string `json:"train_12b_jsonl"`
		Valid12BJSONL string `json:"valid_12b_jsonl"`
		Train27BJSONL string `json:"train_27b_jsonl"`
		Valid27BJSONL string `json:"valid_27b_jsonl"`
		ManifestJSON  string `json:"manifest_json"`
		Receipt       struct {
			Schema                string `json:"schema"`
			SealedQuarantineCount int    `json:"sealed_quarantine_benchmark_count"`
			QuarantineSealSHA256  string `json:"quarantine_seal_sha256"`
			ZeroQuarantineLeaks   bool   `json:"zero_quarantine_leaks"`
			ZeroVacuousAdmitted   bool   `json:"zero_vacuous_admitted"`
			ScratchpadsStripped   bool   `json:"scratchpads_stripped"`
			Counts                struct {
				TotalTargets               int `json:"total_targets"`
				TotalProposals             int `json:"total_proposals"`
				AdmittedFunctions          int `json:"admitted_functions"`
				AdmittedVerifiedTriples    int `json:"admitted_verified_triples"`
				AdmittedCxRepairs          int `json:"admitted_counterexample_repairs"`
				RejectedQuarantinedNearDup int `json:"rejected_quarantined_or_neardup"`
				RejectedDisallowedProposer int `json:"rejected_disallowed_proposer"`
				RejectedVacuousUnverified  int `json:"rejected_vacuous_or_unverified"`
				Pool12BRows                int `json:"pool_12b_rows"`
				Pool27BRows                int `json:"pool_27b_rows"`
			} `json:"counts"`
			PoolSplit struct {
				ModuleDisjoint          bool `json:"module_disjoint"`
				DistinctAdmittedModules int  `json:"distinct_admitted_modules"`
				Train12BRows            int  `json:"train_12b_rows"`
				Valid12BRows            int  `json:"valid_12b_rows"`
				Train27BRows            int  `json:"train_27b_rows"`
				Valid27BRows            int  `json:"valid_27b_rows"`
			} `json:"pool_split"`
			AdmittedWinners []struct {
				TargetID    string `json:"target_id"`
				ProposalID  string `json:"proposal_id"`
				Verdict     string `json:"verdict"`
				KilledProof int    `json:"killed_by_proof"`
				Fits12B     bool   `json:"fits_12b"`
				Fits27B     bool   `json:"fits_27b"`
			} `json:"admitted_winners"`
		} `json:"receipt"`
	}
	if err := json.Unmarshal([]byte(rawOut), &bundle); err != nil {
		t.Fatalf("unmarshal flywheel bundle (%s): %v", rawOut, err)
	}
	if bundle.Error != "" {
		t.Fatalf("unexpected flywheel error: %s", bundle.Error)
	}
	r := bundle.Receipt
	if r.Schema != "symbiosis/clause2-contract-flywheel-receipt/v1" {
		t.Fatalf("unexpected receipt schema: %q", r.Schema)
	}
	if r.SealedQuarantineCount != 34 || !strings.HasPrefix(r.QuarantineSealSHA256, "sha256:") || len(r.QuarantineSealSHA256) != 71 {
		t.Fatalf("unexpected 34-benchmark quarantine seal: count=%d sha=%q", r.SealedQuarantineCount, r.QuarantineSealSHA256)
	}
	if !r.ZeroQuarantineLeaks || !r.ZeroVacuousAdmitted || !r.ScratchpadsStripped {
		t.Fatalf("expected zero leaks, zero vacuous, and stripped scratchpads, got %+v", r)
	}
	if r.Counts.TotalTargets != 8 ||
		r.Counts.TotalProposals != 10 ||
		r.Counts.AdmittedFunctions != 4 ||
		r.Counts.AdmittedVerifiedTriples != 3 ||
		r.Counts.AdmittedCxRepairs != 1 ||
		r.Counts.RejectedQuarantinedNearDup != 3 ||
		r.Counts.RejectedDisallowedProposer != 1 ||
		r.Counts.RejectedVacuousUnverified != 1 ||
		r.Counts.Pool12BRows != 3 ||
		r.Counts.Pool27BRows != 4 {
		t.Fatalf("unexpected flywheel counts: %+v", r.Counts)
	}
	if !r.PoolSplit.ModuleDisjoint ||
		r.PoolSplit.DistinctAdmittedModules != 3 ||
		r.PoolSplit.Train12BRows != 2 ||
		r.PoolSplit.Valid12BRows != 1 ||
		r.PoolSplit.Train27BRows != 3 ||
		r.PoolSplit.Valid27BRows != 1 {
		t.Fatalf("unexpected module-disjoint pool split: %+v", r.PoolSplit)
	}

	// 3. Assert 0% 4-bit scratchpad leakage and strict module-disjointness across splits.
	for name, blob := range map[string]string{
		"train_12b": bundle.Train12BJSONL,
		"valid_12b": bundle.Valid12BJSONL,
		"train_27b": bundle.Train27BJSONL,
		"valid_27b": bundle.Valid27BJSONL,
	} {
		if strings.Contains(blob, "PRIVATE_4BIT_SCRATCHPAD") {
			t.Fatalf("%s leaked raw 4-bit thinking scratchpad: %s", name, blob)
		}
		if strings.Contains(blob, "clamp_p1_vacuous_masked_by_test") {
			t.Fatalf("%s admitted vacuous test-only mutant kill: %s", name, blob)
		}
	}

	assertModuleDisjoint := func(label, trainBlob, validBlob string) {
		t.Helper()
		parseMods := func(b string) map[string]bool {
			mods := map[string]bool{}
			for _, line := range strings.Split(strings.TrimSpace(b), "\n") {
				if line == "" {
					continue
				}
				var row struct {
					ModulePath string `json:"module_path"`
				}
				if uerr := json.Unmarshal([]byte(line), &row); uerr != nil {
					t.Fatalf("%s invalid JSONL row (%s): %v", label, line, uerr)
				}
				mods[row.ModulePath] = true
			}
			return mods
		}
		tMods := parseMods(trainBlob)
		vMods := parseMods(validBlob)
		if len(tMods) == 0 || len(vMods) == 0 {
			t.Fatalf("%s expected non-empty train & valid module sets, got train=%v valid=%v", label, tMods, vMods)
		}
		for mod := range tMods {
			if vMods[mod] {
				t.Fatalf("%s leaked sibling functions of module %q across train and valid", label, mod)
			}
		}
	}
	assertModuleDisjoint("12b", bundle.Train12BJSONL, bundle.Valid12BJSONL)
	assertModuleDisjoint("27b", bundle.Train27BJSONL, bundle.Valid27BJSONL)
}
