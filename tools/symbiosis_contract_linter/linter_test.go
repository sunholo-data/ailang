package symbiosiscontractlinter_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/pkg/embed"
)

func findPython3() (string, bool) {
	for _, cand := range []string{"/opt/homebrew/bin/python3", "/usr/local/bin/python3"} {
		if _, err := os.Stat(cand); err == nil {
			return cand, true
		}
	}
	if p, err := exec.LookPath("python3"); err == nil {
		return p, true
	}
	return "", false
}

func findSubprocessAilang() (string, bool) {
	if p := strings.TrimSpace(os.Getenv("AILANG_BIN")); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p, true
		}
	}
	if p, err := exec.LookPath("ailang"); err == nil {
		return p, true
	}
	for _, cand := range []string{"/opt/homebrew/bin/ailang", "/usr/local/bin/ailang"} {
		if _, err := os.Stat(cand); err == nil {
			return cand, true
		}
	}
	return "", false
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return root
}

func withRepoRootWD(t *testing.T) string {
	t.Helper()
	root := repoRoot(t)
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir %s: %v", root, err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })
	return root
}

func newFSProcessEngine(root string) *embed.Engine {
	eng := embed.New(root)
	ec := effects.NewEffContext(nil)
	ec.Grant(effects.NewCapability("FS"))
	ec.Grant(effects.NewCapability("Process"))
	ec.Process = effects.NewProcessContext()
	eng.SetEffContext(ec)
	return eng
}

func unwrapOkString(t *testing.T, v eval.Value, ctx string) string {
	t.Helper()
	tv, ok := v.(*eval.TaggedValue)
	if !ok {
		t.Fatalf("%s: expected Result TaggedValue, got %T (%v)", ctx, v, v)
	}
	if tv.CtorName != "Ok" || len(tv.Fields) != 1 {
		t.Fatalf("%s: expected Ok(summary), got %s(%v)", ctx, tv.CtorName, tv.Fields)
	}
	s, err := embed.ToString(tv.Fields[0])
	if err != nil {
		t.Fatalf("%s: ToString(Ok): %v", ctx, err)
	}
	return s
}

var z3DurationRe = regexp.MustCompile(`"duration":\s*\d+`)

func scrubVolatileTimings(s string) string {
	return z3DurationRe.ReplaceAllString(s, `"duration": 0`)
}

func normalizeSummaryForCompare(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	cleaned := []byte(scrubVolatileTimings(string(raw)))
	var m map[string]any
	if err := json.Unmarshal(cleaned, &m); err != nil {
		t.Fatalf("unmarshal summary JSON: %v\nraw:\n%s", err, raw)
	}
	// wall_sec measures live host runtime in Python vs deterministic 0.0 in AILANG offline mode.
	delete(m, "wall_sec")
	if results, ok := m["results"].([]any); ok {
		for _, item := range results {
			if rec, ok := item.(map[string]any); ok {
				if det, ok := rec["counterexample_detail"].(string); ok && det != "" {
					// Scrubbing multi-digit nanosecond durations before 400-char clipping can shift trailing clip length by <=6 chars.
					scrubbed := scrubVolatileTimings(det)
					if len(scrubbed) > 380 {
						scrubbed = scrubbed[:380]
					}
					rec["counterexample_detail"] = scrubbed
				}
			}
		}
	}
	return m
}

func canonicalizeEmbeddedVerifyReport(rawStdout string) string {
	var outer map[string]any
	if err := json.Unmarshal([]byte(rawStdout), &outer); err != nil {
		return scrubVolatileTimings(rawStdout)
	}
	innerStdout, ok := outer["stdout"].(string)
	if !ok || innerStdout == "" {
		return scrubVolatileTimings(rawStdout)
	}
	var verReport map[string]any
	if err := json.Unmarshal([]byte(innerStdout), &verReport); err == nil {
		if verSec, ok := verReport["verify"].(map[string]any); ok {
			if resArr, ok := verSec["results"].([]any); ok {
				for _, rItem := range resArr {
					if rMap, ok := rItem.(map[string]any); ok {
						delete(rMap, "duration")
					}
				}
				sort.SliceStable(resArr, func(i, j int) bool {
					mi, _ := resArr[i].(map[string]any)
					mj, _ := resArr[j].(map[string]any)
					fi, _ := mi["function"].(string)
					fj, _ := mj["function"].(string)
					return fi < fj
				})
			}
		}
		if normInner, err := json.Marshal(verReport); err == nil {
			outer["stdout"] = string(normInner)
		}
	}
	if normOuter, err := json.Marshal(outer); err == nil {
		return scrubVolatileTimings(string(normOuter))
	}
	return scrubVolatileTimings(rawStdout)
}

func parseJsonlRows(t *testing.T, raw []byte) []map[string]any {
	t.Helper()
	var rows []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("unmarshal SFT JSONL row: %v\nrow:\n%s", err, line)
		}
		if msgs, ok := obj["messages"].([]any); ok {
			for _, mRaw := range msgs {
				if msg, ok := mRaw.(map[string]any); ok {
					if role, _ := msg["role"].(string); role == "tool" {
						if content, ok := msg["content"].(string); ok {
							msg["content"] = canonicalizeEmbeddedVerifyReport(content)
						}
					}
				}
			}
		}
		rows = append(rows, obj)
	}
	return rows
}

func TestContractLinterModulesCompileAndEmbedCleanly(t *testing.T) {
	root := withRepoRootWD(t)
	eng := embed.New(root)
	defer eng.Close()

	for _, mod := range []string{
		"tools/symbiosis_contract_linter/quarantine",
		"tools/symbiosis_contract_linter/rules",
		"tools/symbiosis_contract_linter/rules_test",
		"tools/symbiosis_contract_linter/engine",
		"tools/symbiosis_contract_linter/main",
	} {
		if err := eng.Load(mod); err != nil {
			t.Fatalf("Load(%s) failed type/effect check: %v", mod, err)
		}
	}

	// Verify QuarantineSpec sync with live tools/finetune/quarantine.json + heldout.json
	qRaw, err := os.ReadFile(filepath.Join(root, "tools", "finetune", "quarantine.json"))
	if err != nil {
		t.Fatalf("read quarantine.json: %v", err)
	}
	hRaw, err := os.ReadFile(filepath.Join(root, "tools", "finetune", "heldout.json"))
	if err != nil {
		t.Fatalf("read heldout.json: %v", err)
	}
	specVal, err := eng.Call("tools/symbiosis_contract_linter/quarantine", "parseQuarantineSpec", string(qRaw), string(hRaw))
	if err != nil {
		t.Fatalf("parseQuarantineSpec: %v", err)
	}
	for _, bannedPath := range []string{
		"benchmarks/frontier_refs/x.ail",
		"eval_results/run1/out.ail",
		"tools/pkgpar_swarm/task-chess/board.ail",
		"workspaces/roof-deck-design/main.ail",
		"/tmp/ailang_eval/contract_bst_validate_motoko_20261218/solution.ail",
	} {
		gotVal, callErr := eng.Call("tools/symbiosis_contract_linter/quarantine", "isBannedPath", specVal, bannedPath)
		if callErr != nil {
			t.Fatalf("isBannedPath(%q): %v", bannedPath, callErr)
		}
		got, convErr := embed.ToBool(gotVal)
		if convErr != nil || !got {
			t.Errorf("isBannedPath(%q) = %v (err=%v), want true", bannedPath, got, convErr)
		}
	}

	// Verify CLI flag parsing in main.ail handles variadic --functions / --scan-dirs and all Python flags
	defCfg, err := eng.Call("tools/symbiosis_contract_linter/engine", "defaultEngineConfig")
	if err != nil {
		t.Fatalf("defaultEngineConfig: %v", err)
	}
	parsedRes, err := eng.Call(
		"tools/symbiosis_contract_linter/main",
		"parseCliArgs",
		[]string{
			"--pkg-dir", "pkg/demo",
			"--file", "math.ail",
			"--functions", "clamp100", "absVal",
			"--trials", "3",
			"--parallel", "4",
			"--from-existing-contracts",
			"--scan-dirs", "dirA", "dirB",
			"--max-functions", "10",
		},
		defCfg,
	)
	if err != nil {
		t.Fatalf("parseCliArgs: %v", err)
	}
	tv, ok := parsedRes.(*eval.TaggedValue)
	if !ok || tv.CtorName != "Ok" {
		t.Fatalf("parseCliArgs expected Ok(...), got %v", parsedRes)
	}
}

func TestAilangPortExistingContractsParity(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("z3 not available")
	}
	pythonBin, ok := findPython3()
	if !ok {
		t.Skip("python3 not available")
	}
	ailangBin, ok := findSubprocessAilang()
	if !ok {
		t.Skip("ailang binary not available")
	}

	root := withRepoRootWD(t)
	tmpOut := t.TempDir()

	existingDir := filepath.Join(root, "tools", "symbiosis_contract_linter", "fixtures", "existing_pkg")
	pyExistingOut := filepath.Join(tmpOut, "py_existing_summary.json")
	pyExistingSft := filepath.Join(tmpOut, "py_existing_sft.jsonl")
	ailExistingOut := filepath.Join(tmpOut, "ail_existing_summary.json")
	ailExistingSft := filepath.Join(tmpOut, "ail_existing_sft.jsonl")

	pyCmd1 := exec.Command(
		pythonBin, "-B",
		filepath.Join(root, "tools", "finetune", "ai_contract_linter.py"),
		"--from-existing-contracts",
		"--scan-dirs", existingDir,
		"--out", pyExistingOut,
		"--emit-sft-jsonl", pyExistingSft,
	)
	pyCmd1.Dir = root
	pyCmd1.Env = append(os.Environ(), "AILANG_BIN="+ailangBin)
	if out, err := pyCmd1.CombinedOutput(); err != nil {
		t.Fatalf("python ai_contract_linter --from-existing-contracts failed: %v\n%s", err, out)
	}

	cfgMap := map[string]any{
		"ailang_bin":              ailangBin,
		"from_existing_contracts": true,
		"scan_dirs":               []string{existingDir},
		"out":                     ailExistingOut,
		"emit_sft_jsonl":          ailExistingSft,
		"quarantine":              filepath.Join(root, "tools", "finetune", "quarantine.json"),
		"heldout":                 filepath.Join(root, "tools", "finetune", "heldout.json"),
		"scratch_dir":             filepath.Join(tmpOut, "scratch_existing"),
	}
	cfgBytes, _ := json.Marshal(cfgMap)

	eng := newFSProcessEngine(root)
	defer eng.Close()
	resVal, err := eng.Call(
		"tools/symbiosis_contract_linter/engine",
		"runOfflineFromConfigJson",
		string(cfgBytes),
	)
	if err != nil {
		t.Fatalf("AILANG engine.runOfflineFromConfigJson (! {FS, Process}) failed: %v", err)
	}
	_ = unwrapOkString(t, resVal, "runOfflineFromConfigJson(existing)")

	pySum1Raw, err := os.ReadFile(pyExistingOut)
	if err != nil {
		t.Fatalf("read pyExistingOut: %v", err)
	}
	ailSum1Raw, err := os.ReadFile(ailExistingOut)
	if err != nil {
		t.Fatalf("read ailExistingOut: %v", err)
	}
	pySum1 := normalizeSummaryForCompare(t, pySum1Raw)
	ailSum1 := normalizeSummaryForCompare(t, ailSum1Raw)
	if !reflect.DeepEqual(ailSum1, pySum1) {
		t.Fatalf("existing-contracts summary mismatch:\nAILANG:\n%s\nPYTHON:\n%s", ailSum1Raw, pySum1Raw)
	}
	golden1Raw, err := os.ReadFile(filepath.Join(root, "tools", "symbiosis_contract_linter", "fixtures", "expected_existing_summary.json"))
	if err != nil {
		t.Fatalf("read expected_existing_summary.json: %v", err)
	}
	golden1 := normalizeSummaryForCompare(t, golden1Raw)
	if !reflect.DeepEqual(ailSum1, golden1) {
		t.Fatalf("existing-contracts golden summary mismatch:\nAILANG:\n%s\nGOLDEN:\n%s", ailSum1Raw, golden1Raw)
	}
	if _, statErr := os.Stat(filepath.Join(tmpOut, "scratch_existing")); !os.IsNotExist(statErr) {
		t.Errorf("expected scratch_existing directory to be cleaned up, statErr=%v", statErr)
	}

	pySft1Raw, err := os.ReadFile(pyExistingSft)
	if err != nil {
		t.Fatalf("read pyExistingSft: %v", err)
	}
	ailSft1Raw, err := os.ReadFile(ailExistingSft)
	if err != nil {
		t.Fatalf("read ailExistingSft: %v", err)
	}
	pyRows1 := parseJsonlRows(t, pySft1Raw)
	ailRows1 := parseJsonlRows(t, ailSft1Raw)
	if len(pyRows1) != 2 {
		t.Fatalf("expected 2 SFT rows (z3_contract_pair + z3_contract_repair for clampBounded only; vacuousTrivial & vacuousStructural rejected), got %d", len(pyRows1))
	}
	if !reflect.DeepEqual(ailRows1, pyRows1) {
		t.Fatalf("existing-contracts SFT JSONL mismatch:\nAILANG:\n%s\nPYTHON:\n%s", ailSft1Raw, pySft1Raw)
	}
}

func TestAilangPortProposalRefereeParity(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("z3 not available")
	}
	pythonBin, ok := findPython3()
	if !ok {
		t.Skip("python3 not available")
	}
	ailangBin, ok := findSubprocessAilang()
	if !ok {
		t.Skip("ailang binary not available")
	}

	root := withRepoRootWD(t)
	tmpOut := t.TempDir()

	uncontractedDir := filepath.Join(root, "tools", "symbiosis_contract_linter", "fixtures", "uncontracted_pkg")
	proposalsPath := filepath.Join(root, "tools", "symbiosis_contract_linter", "fixtures", "mock_proposals.json")
	pyPropOut := filepath.Join(tmpOut, "py_proposals_summary.json")
	pyPropSft := filepath.Join(tmpOut, "py_proposals_sft.jsonl")
	ailPropOut := filepath.Join(tmpOut, "ail_proposals_summary.json")
	ailPropSft := filepath.Join(tmpOut, "ail_proposals_sft.jsonl")

	pyHarness := `
import json, sys
sys.path.insert(0, sys.argv[1])
import ai_contract_linter as acl
fixtures = json.load(open(sys.argv[2], encoding="utf-8"))
counts = {}
def fake_ask_model(file_code, fn_name, model, ollama_url, temp):
    idx = counts.get(fn_name, 0)
    counts[fn_name] = idx + 1
    arr = fixtures.get(fn_name) or []
    if idx >= len(arr):
        return {}, 0.0, 0
    item = arr[idx]
    return {"requires": item.get("requires", ""), "ensures": item.get("ensures", ""), "tests": item.get("tests", "")}, float(item.get("llm_sec", 0.0)), int(item.get("tokens", 0))
acl.ask_model = fake_ask_model
raise SystemExit(acl.main(sys.argv[3:]))
`
	pyCmd2 := exec.Command(
		pythonBin, "-B", "-c", pyHarness,
		filepath.Join(root, "tools", "finetune"),
		proposalsPath,
		"--pkg-dir", uncontractedDir,
		"--file", "math_ops.ail",
		"--trials", "2",
		"--parallel", "1",
		"--out", pyPropOut,
		"--emit-sft-jsonl", pyPropSft,
	)
	pyCmd2.Dir = root
	pyCmd2.Env = append(os.Environ(), "AILANG_BIN="+ailangBin)
	if out, err := pyCmd2.CombinedOutput(); err != nil {
		t.Fatalf("python ai_contract_linter proposal referee run failed: %v\n%s", err, out)
	}

	cfgMap := map[string]any{
		"ailang_bin":     ailangBin,
		"pkg_dir":        uncontractedDir,
		"file":           "math_ops.ail",
		"proposals_json": proposalsPath,
		"trials":         2,
		"parallel":       1,
		"out":            ailPropOut,
		"emit_sft_jsonl": ailPropSft,
		"quarantine":     filepath.Join(root, "tools", "finetune", "quarantine.json"),
		"heldout":        filepath.Join(root, "tools", "finetune", "heldout.json"),
		"scratch_dir":    filepath.Join(tmpOut, "scratch_props"),
	}
	cfgBytes, _ := json.Marshal(cfgMap)

	eng := newFSProcessEngine(root)
	defer eng.Close()
	resVal, err := eng.Call(
		"tools/symbiosis_contract_linter/engine",
		"runOfflineFromConfigJson",
		string(cfgBytes),
	)
	if err != nil {
		t.Fatalf("AILANG engine.runOfflineFromConfigJson(proposals) failed: %v", err)
	}
	_ = unwrapOkString(t, resVal, "runOfflineFromConfigJson(proposals)")

	pySum2Raw, err := os.ReadFile(pyPropOut)
	if err != nil {
		t.Fatalf("read pyPropOut: %v", err)
	}
	ailSum2Raw, err := os.ReadFile(ailPropOut)
	if err != nil {
		t.Fatalf("read ailPropOut: %v", err)
	}
	pySum2 := normalizeSummaryForCompare(t, pySum2Raw)
	ailSum2 := normalizeSummaryForCompare(t, ailSum2Raw)
	if !reflect.DeepEqual(ailSum2, pySum2) {
		t.Fatalf("proposal-referee summary mismatch:\nAILANG:\n%s\nPYTHON:\n%s", ailSum2Raw, pySum2Raw)
	}
	golden2Raw, err := os.ReadFile(filepath.Join(root, "tools", "symbiosis_contract_linter", "fixtures", "expected_proposals_summary.json"))
	if err != nil {
		t.Fatalf("read expected_proposals_summary.json: %v", err)
	}
	golden2 := normalizeSummaryForCompare(t, golden2Raw)
	stripDetail := func(m map[string]any) {
		if results, ok := m["results"].([]any); ok {
			for _, item := range results {
				if rec, ok := item.(map[string]any); ok {
					if det, _ := rec["counterexample_detail"].(string); det != "" {
						rec["counterexample_detail"] = "<non-empty>"
					}
				}
			}
		}
	}
	stripDetail(ailSum2)
	stripDetail(golden2)
	if !reflect.DeepEqual(ailSum2, golden2) {
		gotB, _ := json.Marshal(ailSum2)
		wantB, _ := json.Marshal(golden2)
		if len(gotB) > 900 {
			gotB = gotB[:900]
		}
		if len(wantB) > 900 {
			wantB = wantB[:900]
		}
		t.Fatalf("golden2 diff:\nGOT:  %s\nWANT: %s", gotB, wantB)
	}
	if _, statErr := os.Stat(filepath.Join(tmpOut, "scratch_props")); !os.IsNotExist(statErr) {
		t.Errorf("expected scratch_props directory to be cleaned up, statErr=%v", statErr)
	}

	pySft2Raw, err := os.ReadFile(pyPropSft)
	if err != nil {
		t.Fatalf("read pyPropSft: %v", err)
	}
	ailSft2Raw, err := os.ReadFile(ailPropSft)
	if err != nil {
		t.Fatalf("read ailPropSft: %v", err)
	}
	pyRows2 := parseJsonlRows(t, pySft2Raw)
	ailRows2 := parseJsonlRows(t, ailSft2Raw)
	if len(pyRows2) != 2 {
		t.Fatalf("expected 2 SFT rows (clamp100 pair + repair), got %d", len(pyRows2))
	}
	if !reflect.DeepEqual(ailRows2, pyRows2) {
		t.Fatalf("proposal-referee SFT JSONL mismatch:\nAILANG:\n%s\nPYTHON:\n%s", ailSft2Raw, pySft2Raw)
	}
}
