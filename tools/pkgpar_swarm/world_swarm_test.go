package pkgpar_swarm_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sunholo-data/ailang/pkg/embed"
)

func findRepoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate go.mod above %s", wd)
		}
		dir = parent
	}
}

func TestWorldSwarmRulesAndPlanner(t *testing.T) {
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

	manifestBytes, err := os.ReadFile(filepath.Join(root, "tools", "pkgpar_swarm", "testdata", "chess_r4_world_swarm_manifest.json"))
	if err != nil {
		t.Fatalf("read manifest fixture: %v", err)
	}
	promptBytes, err := os.ReadFile(filepath.Join(root, "prompts", "ft-compact-v1.md"))
	if err != nil {
		t.Fatalf("read ft-compact-v1.md: %v", err)
	}
	sum := sha256.Sum256(promptBytes)
	wantPromptSHA := hex.EncodeToString(sum[:])

	// Verify sync with prompts/versions.json (Clause 1 prompt pin).
	versionsBytes, err := os.ReadFile(filepath.Join(root, "prompts", "versions.json"))
	if err != nil {
		t.Fatalf("read prompts/versions.json: %v", err)
	}
	var versionsDoc struct {
		Versions map[string]struct {
			Hash string `json:"hash"`
		} `json:"versions"`
	}
	if err := json.Unmarshal(versionsBytes, &versionsDoc); err != nil {
		t.Fatalf("decode prompts/versions.json: %v", err)
	}
	if got := versionsDoc.Versions["ft-compact-v1"].Hash; got != wantPromptSHA {
		t.Fatalf("ft-compact-v1 hash drift: versions.json=%s vs file=%s", got, wantPromptSHA)
	}

	// 1. Arm A plan generation at default 1350 ELO threshold.
	valA, err := eng.Call("tools/pkgpar_swarm/world_swarm_plan", "renderPlanJsonForTest", string(manifestBytes), string(promptBytes), `{}`)
	if err != nil {
		t.Fatalf("renderPlanJsonForTest Arm A: %v", err)
	}
	rawA, err := embed.ToString(valA)
	if err != nil {
		t.Fatalf("ToString Arm A: %v", err)
	}
	var planA struct {
		Schema      string `json:"schema"`
		Task        string `json:"task"`
		PlanDigest  string `json:"plan_digest"`
		Clause1Prov struct {
			PromptVersion string `json:"prompt_version"`
			PromptSHA256  string `json:"prompt_sha256"`
			PromptChars   int    `json:"prompt_chars"`
			Complete      bool   `json:"clause1_complete"`
		} `json:"clause1_provenance"`
		Preflight struct {
			ContextLimit   int  `json:"context_limit_tokens"`
			MaxTier0Tokens int  `json:"max_tier0_turn1_tokens"`
			ReadyForGPU    bool `json:"ready_for_gpu"`
		} `json:"context_preflight"`
		Counts struct {
			Total    int `json:"total_packages"`
			Tier0    int `json:"tier0_12b_packages"`
			Frontier int `json:"frontier_packages"`
		} `json:"counts"`
		Workers []struct {
			Package      string `json:"package"`
			WriteScope   string `json:"write_scope"`
			Tier         string `json:"tier"`
			ForbidPrompt bool   `json:"forbid_full_prompt_op"`
		} `json:"workers"`
	}
	if err := json.Unmarshal([]byte(rawA), &planA); err != nil {
		t.Fatalf("unmarshal Arm A plan (%s): %v", rawA, err)
	}
	if planA.Schema != "world/swarm/v1" || planA.Task != "pkgpar-chess-r4" {
		t.Fatalf("unexpected schema/task: %+v", planA)
	}
	wantChars := utf8.RuneCount(promptBytes)
	if !planA.Clause1Prov.Complete || planA.Clause1Prov.PromptSHA256 != wantPromptSHA || planA.Clause1Prov.PromptChars != wantChars {
		t.Fatalf("Clause 1 provenance mismatch: %+v (want sha=%s chars=%d)", planA.Clause1Prov, wantPromptSHA, wantChars)
	}
	if !planA.Preflight.ReadyForGPU || planA.Preflight.ContextLimit != 16384 || planA.Preflight.MaxTier0Tokens > 12288 {
		t.Fatalf("16k preflight unexpected: %+v", planA.Preflight)
	}
	if planA.Counts.Total != 7 || planA.Counts.Tier0 != 3 || planA.Counts.Frontier != 4 {
		t.Fatalf("unexpected package routing counts: %+v", planA.Counts)
	}
	scopes := make(map[string]bool)
	for _, w := range planA.Workers {
		if !strings.HasPrefix(w.WriteScope, "package:") {
			t.Fatalf("invalid write_scope %q", w.WriteScope)
		}
		if scopes[w.WriteScope] {
			t.Fatalf("duplicate write_scope %q", w.WriteScope)
		}
		scopes[w.WriteScope] = true
		if w.Tier == "tier0_12b" && !w.ForbidPrompt {
			t.Fatalf("tier0_12b worker %s must forbid World op:prompt", w.Package)
		}
	}

	// 2. Paired worker-swap replay (Arm B = claude-haiku-5-5) preserves exact plan_digest.
	valB, err := eng.Call("tools/pkgpar_swarm/world_swarm_plan", "renderPlanJsonForTest", string(manifestBytes), string(promptBytes),
		`{"tier0_harness":"claude","tier0_harness_version":"claude-acp:default","tier0_model":"claude-haiku-5-5","tier0_acp_cmd":"","tier0_framework_tokens":2500}`)
	if err != nil {
		t.Fatalf("renderPlanJsonForTest Arm B: %v", err)
	}
	rawB, err := embed.ToString(valB)
	if err != nil {
		t.Fatalf("ToString Arm B: %v", err)
	}
	var planB struct {
		PlanDigest string `json:"plan_digest"`
	}
	if err := json.Unmarshal([]byte(rawB), &planB); err != nil {
		t.Fatalf("unmarshal Arm B: %v", err)
	}
	if planB.PlanDigest != planA.PlanDigest {
		t.Fatalf("paired worker-swap changed plan_digest: ArmA=%s vs ArmB=%s", planA.PlanDigest, planB.PlanDigest)
	}

	// 3. Negative controls: standard ~100k opencode framework prompt overflows 16k; non-D4 codex is refused.
	for _, tc := range []struct {
		name string
		cfg  string
		want string
	}{
		{
			name: "opencode_100k_overflows_16k",
			cfg:  `{"tier0_framework_tokens":100000}`,
			want: "overflow_context_window",
		},
		{
			name: "d4_refuses_codex",
			cfg:  `{"frontier_harness":"codex"}`,
			want: "D-4 violation",
		},
	} {
		v, err := eng.Call("tools/pkgpar_swarm/world_swarm_plan", "renderPlanJsonForTest", string(manifestBytes), string(promptBytes), tc.cfg)
		if err != nil {
			t.Fatalf("%s call failed: %v", tc.name, err)
		}
		s, err := embed.ToString(v)
		if err != nil {
			t.Fatalf("%s ToString: %v", tc.name, err)
		}
		if !strings.Contains(s, tc.want) {
			t.Fatalf("%s: expected %q in %s", tc.name, tc.want, s)
		}
	}
}
