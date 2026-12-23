package symbiosisbasewatch_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/embed"
	"github.com/sunholo-data/ailang/internal/modelreg"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return root
}

func mustBool(t *testing.T, eng *embed.Engine, mod, fn string, args ...any) bool {
	t.Helper()
	val, err := eng.Call(mod, fn, args...)
	if err != nil {
		t.Fatalf("%s.%s(%v): %v", mod, fn, args, err)
	}
	b, err := embed.ToBool(val)
	if err != nil {
		t.Fatalf("ToBool(%s.%s): %v", mod, fn, err)
	}
	return b
}

func TestClause5BaseWatchAilangModulesAndAnchoredEloMatchGo(t *testing.T) {
	root := repoRoot(t)
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir %s: %v", root, err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	// 1. Verify models.yml registers all Clause 5 untrained lanes with matching wire budgets & profiles.
	if err := modelreg.InitModelsConfig(); err != nil {
		t.Fatalf("InitModelsConfig: %v", err)
	}
	for _, modelID := range []string{"motoko-local-inkling-2-mini", "ollama-inkling-2-mini", "motoko-local-gemma4-12b", "ollama-gemma4-12b"} {
		if _, ok := modelreg.GlobalModelsConfig.Models[modelID]; !ok {
			t.Fatalf("models.yml missing required Clause 5 entry %q", modelID)
		}
	}
	inkMotoko := modelreg.GlobalModelsConfig.Models["motoko-local-inkling-2-mini"]
	gemMotoko := modelreg.GlobalModelsConfig.Models["motoko-local-gemma4-12b"]
	if inkMotoko.MotokoProfile != "ollama" || gemMotoko.MotokoProfile != "ollama" {
		t.Fatalf("motoko_profile mismatch: inkling=%q gemma4=%q, both must be 'ollama'", inkMotoko.MotokoProfile, gemMotoko.MotokoProfile)
	}
	if inkMotoko.MaxOutputTokens != gemMotoko.MaxOutputTokens {
		t.Fatalf("max_output_tokens mismatch: inkling=%d gemma4=%d", inkMotoko.MaxOutputTokens, gemMotoko.MaxOutputTokens)
	}

	// 2. Load and typecheck all Clause 5 AILANG modules (D-6).
	eng := embed.New(root)
	defer eng.Close()

	for _, mod := range []string{
		"tools/symbiosis_base_watch/rules",
		"tools/symbiosis_base_watch/rules_test",
		"tools/symbiosis_base_watch/main",
	} {
		if err := eng.Load(mod); err != nil {
			msg := err.Error()
			if len(msg) > 1500 {
				msg = msg[:1500] + "...[truncated]"
			}
			t.Fatalf("Load(%s) failed type/effect check: %s", mod, msg)
		}
	}

	// 3. Execute AILANG unit tests in rules_test.ail.
	for _, fn := range []string{
		"checkDurablePaths",
		"checkHardwareFit",
		"checkD7Naming",
		"checkPrefixCacheClassification",
		"checkAnchoredEloOrdering",
	} {
		if !mustBool(t, eng, "tools/symbiosis_base_watch/rules_test", fn) {
			t.Errorf("rules_test.%s() returned false, want true", fn)
		}
	}

	// 4. Verify AILANG's 400-epoch FitFromTrialsAnchored matches Go's eval_harness.FitFromTrialsAnchored
	//    on live internal/eval_harness/anchor_v1.json + Held-Out Core fixture.
	manifestRaw, err := os.ReadFile(filepath.Join(root, "tools", "finetune", "symbiosis_base_candidates.json"))
	if err != nil {
		t.Fatalf("read symbiosis_base_candidates.json: %v", err)
	}
	anchorRaw, err := os.ReadFile(filepath.Join(root, "pkg", "evalsuite", "eval_harness", "anchor_v1.json"))
	if err != nil {
		t.Fatalf("read anchor_v1.json: %v", err)
	}
	trialsWinRaw, err := os.ReadFile(filepath.Join(root, "tools", "symbiosis_base_watch", "testdata", "trials_heldout_core_win.json"))
	if err != nil {
		t.Fatalf("read trials_heldout_core_win.json: %v", err)
	}
	pairedWinRaw, err := os.ReadFile(filepath.Join(root, "tools", "symbiosis_base_watch", "testdata", "paired_heldout_core_win.json"))
	if err != nil {
		t.Fatalf("read paired_heldout_core_win.json: %v", err)
	}
	pairedTieRaw, err := os.ReadFile(filepath.Join(root, "tools", "symbiosis_base_watch", "testdata", "paired_heldout_core_tie.json"))
	if err != nil {
		t.Fatalf("read paired_heldout_core_tie.json: %v", err)
	}
	prefixHealthyRaw, err := os.ReadFile(filepath.Join(root, "tools", "symbiosis_base_watch", "testdata", "prefix_probe_healthy.json"))
	if err != nil {
		t.Fatalf("read prefix_probe_healthy.json: %v", err)
	}
	prefixMissRaw, err := os.ReadFile(filepath.Join(root, "tools", "symbiosis_base_watch", "testdata", "prefix_probe_miss_04017.json"))
	if err != nil {
		t.Fatalf("read prefix_probe_miss_04017.json: %v", err)
	}
	mlxSupportedRaw, err := os.ReadFile(filepath.Join(root, "tools", "symbiosis_base_watch", "testdata", "mlx_probe_supported.json"))
	if err != nil {
		t.Fatalf("read mlx_probe_supported.json: %v", err)
	}
	mlxMissingRaw, err := os.ReadFile(filepath.Join(root, "tools", "symbiosis_base_watch", "testdata", "mlx_probe_missing_arch.json"))
	if err != nil {
		t.Fatalf("read mlx_probe_missing_arch.json: %v", err)
	}

	var parsedTrials struct {
		Trials []struct {
			Model     string `json:"model"`
			ID        string `json:"id"`
			CompileOk bool   `json:"compile_ok"`
			RuntimeOk bool   `json:"runtime_ok"`
			StdoutOk  bool   `json:"stdout_ok"`
		} `json:"trials"`
	}
	if err := json.Unmarshal(trialsWinRaw, &parsedTrials); err != nil {
		t.Fatalf("unmarshal trialsWinRaw: %v", err)
	}
	var goTrials []eval_harness.Trial
	for _, tr := range parsedTrials.Trials {
		goTrials = append(goTrials, eval_harness.Trial{
			Model: tr.Model,
			Bench: tr.ID,
			Pass:  tr.CompileOk && tr.RuntimeOk && tr.StdoutOk,
		})
	}
	goModelELO, _ := eval_harness.FitFromTrialsAnchored(goTrials, eval_harness.AnchorPanelV1, nil)

	callScenario := func(trialsB, pairedB, prefixB, mlxB []byte) map[string]any {
		t.Helper()
		val, err := eng.Call(
			"tools/symbiosis_base_watch/rules_test",
			"runScenario",
			string(manifestRaw),
			string(anchorRaw),
			string(trialsB),
			string(pairedB),
			string(prefixB),
			string(mlxB),
		)
		if err != nil {
			t.Fatalf("runScenario call failed: %v", err)
		}
		outStr, err := embed.ToString(val)
		if err != nil {
			t.Fatalf("ToString: %v", err)
		}
		if strings.HasPrefix(outStr, "ERR:") {
			t.Fatalf("runScenario returned error: %s", outStr)
		}
		var rep map[string]any
		if err := json.Unmarshal([]byte(outStr), &rep); err != nil {
			t.Fatalf("unmarshal scenario JSON: %v\nraw: %s", err, outStr)
		}
		return rep
	}

	// Scenario A: Inkling wins clearly + prefix cache healthy + MLX LoRA supported => recommend_finetune_trial
	repWin := callScenario(trialsWinRaw, pairedWinRaw, prefixHealthyRaw, mlxSupportedRaw)
	if repWin["decision"] != "recommend_finetune_trial" {
		t.Errorf("Scenario A decision = %v, want recommend_finetune_trial", repWin["decision"])
	}
	if repWin["recommends_base_switch_trial"] != true {
		t.Errorf("Scenario A recommends_base_switch_trial = %v, want true", repWin["recommends_base_switch_trial"])
	}
	candPl := repWin["candidate_placement"].(map[string]any)
	incPl := repWin["incumbent_placement"].(map[string]any)
	ailangCandELO := candPl["anchored_elo"].(float64)
	ailangIncELO := incPl["anchored_elo"].(float64)
	wantCandELO := math.Round(goModelELO["motoko-local-inkling-2-mini"]*10) / 10
	wantIncELO := math.Round(goModelELO["motoko-local-gemma4-12b"]*10) / 10
	if math.Abs(ailangCandELO-wantCandELO) > 0.11 {
		t.Errorf("AILANG candidate anchored_elo = %.1f, Go FitFromTrialsAnchored = %.1f", ailangCandELO, wantCandELO)
	}
	if math.Abs(ailangIncELO-wantIncELO) > 0.11 {
		t.Errorf("AILANG incumbent anchored_elo = %.1f, Go FitFromTrialsAnchored = %.1f", ailangIncELO, wantIncELO)
	}
	if int(candPl["anchored_benchmarks"].(float64)) != 10 {
		t.Errorf("Held-Out Core anchored_benchmarks = %v, want 10 (out of 12)", candPl["anchored_benchmarks"])
	}

	// Scenario B: Inkling wins ELO, but MLX lacks looped-MoE architecture or Ollama 0.40.17 misses prefix cache => blocked_by_tooling
	repBlockedMlx := callScenario(trialsWinRaw, pairedWinRaw, prefixHealthyRaw, mlxMissingRaw)
	if repBlockedMlx["decision"] != "placed_beats_incumbent_blocked_by_tooling" {
		t.Errorf("Scenario B (missing MLX arch) decision = %v, want placed_beats_incumbent_blocked_by_tooling", repBlockedMlx["decision"])
	}
	if repBlockedMlx["recommends_base_switch_trial"] != false {
		t.Errorf("Scenario B recommends_base_switch_trial = %v, want false", repBlockedMlx["recommends_base_switch_trial"])
	}

	repBlockedCache := callScenario(trialsWinRaw, pairedWinRaw, prefixMissRaw, mlxSupportedRaw)
	if repBlockedCache["decision"] != "placed_beats_incumbent_blocked_by_tooling" {
		t.Errorf("Scenario B2 (prefix cache miss) decision = %v, want placed_beats_incumbent_blocked_by_tooling", repBlockedCache["decision"])
	}

	// Scenario C: Paired net wins = 0 (does not clear D-3 net-wins threshold) => placed_keep_incumbent
	repTie := callScenario(trialsWinRaw, pairedTieRaw, prefixHealthyRaw, mlxSupportedRaw)
	if repTie["decision"] != "placed_keep_incumbent" {
		t.Errorf("Scenario C (net wins = 0) decision = %v, want placed_keep_incumbent", repTie["decision"])
	}
	if repTie["clause5_done"] != true {
		t.Errorf("Scenario C clause5_done = %v, want true (placement succeeded; incumbent retained)", repTie["clause5_done"])
	}
}
