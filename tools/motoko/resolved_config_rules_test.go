// Package motoko_test pins the Z3-verified AILANG resolved-config and
// context_limit rules (tools/motoko/resolved_config_rules.ail) against Go's
// eval_harness validity assertions and every active agent_cli="motoko" row in
// pkg/modelreg/models.yml (Motoko Mission Queue Row 22a + Clause 4).
package motoko_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/embed"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
	"github.com/sunholo-data/ailang/pkg/modelreg"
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

// retiredForkMotokoRows lists the three historical qwen3.6 fork-era experiment
// entries explicitly retained in models.yml solely so banked trials in
// docs/static/benchmarks/fmt_ab.jsonl do not orphan (models.yml:4215,
// pkg/executor/motoko/profile_guard.go:11).
var retiredForkMotokoRows = map[string]string{
	"motoko-local-qwen3-6-fmt":  "ollama_fmt",
	"motoko-local-qwen3-6-docs": "ollama_docs",
	"motoko-local-qwen3-6-dp7":  "ollama_dp7",
}

func profileCompactionThresholdPct(profile string) int {
	switch profile {
	case "ollama_12b", "ailang_only_12b":
		return 55 // MOTOKO.md §21 / PR #362: compaction_ai @ 55% on 16k envelope
	case "ollama_microrag":
		return 50 // MOTOKO.md §25: 50% threshold -> compacts near 65,536 on 131,072
	default:
		return 75 // cloud / ailang_only / ollama / dogfood default 75% threshold
	}
}

func TestAILANGResolvedConfigRules_ParityWithEvalHarness(t *testing.T) {
	root := findRepoRoot(t)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir repo root: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWd) })

	eng := embed.New(root)
	t.Cleanup(func() { _ = eng.Close() })

	const mod = "tools/motoko/resolved_config_rules"

	// 1. Clause 4 profile resolution parity.
	for _, tc := range []struct {
		claimed  string
		resolved string
	}{
		{"cloud", "cloud"},
		{"ollama_microrag", "ollama_microrag"},
		{"cloud", "dogfood"},
		{"cloud", ""},
		{"", "dogfood"},
		{"", ""},
	} {
		v, err := eng.Call(mod, "classifyProfileResolution", tc.claimed, tc.resolved)
		if err != nil {
			t.Fatalf("classifyProfileResolution(%q, %q): %v", tc.claimed, tc.resolved, err)
		}
		ailVerdict, err := embed.ToString(v)
		if err != nil {
			t.Fatalf("ToString: %v", err)
		}
		goVal := eval_harness.AssertResolvedProfile(tc.claimed, tc.resolved)
		ailValid := ailVerdict == "ok" || ailVerdict == "unmeasured"
		goValid := goVal == nil || goVal.Valid
		if ailValid != goValid {
			t.Errorf("profile parity mismatch for (%q, %q): AILANG=%q (valid=%v) vs Go=%+v",
				tc.claimed, tc.resolved, ailVerdict, ailValid, goVal)
		}
	}

	// 2. Row 22a context_limit_resolved parity.
	for _, tc := range []struct {
		name       string
		present    bool
		limit      int
		arm        string
		bothMissed bool
		source     string
	}{
		{"unmeasured", false, 0, "", false, ""},
		{"row22a blind 0", true, 0, "unknown", true, "unknown:profile_key_absent/catalogue_absent"},
		{"zero with profile arm", true, 0, "profile", false, "profile:.motoko/config/cloud/config.json"},
		{"positive with unknown arm", true, 131072, "unknown", true, "unknown:profile_key_absent/catalogue_absent"},
		{"positive without source", true, 131072, "", false, ""},
		{"valid ollama_microrag", true, 131072, "profile", false, "profile:.motoko/config/ollama_microrag/config.json"},
		{"valid ollama_12b", true, 16384, "profile", false, "profile:.motoko/config/ollama_12b/config.json"},
		{"valid cloud", true, 262144, "profile", false, "profile:.motoko/config/cloud/config.json"},
		{"valid catalogue", true, 262144, "catalogue", false, "catalogue:qwen3.8:27b-mxfp8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, err := eng.Call(mod, "classifyContextLimitResolution", tc.present, tc.limit, tc.arm, tc.bothMissed)
			if err != nil {
				t.Fatalf("classifyContextLimitResolution: %v", err)
			}
			ailVerdict, err := embed.ToString(v)
			if err != nil {
				t.Fatalf("ToString: %v", err)
			}
			var goLimit *int
			if tc.present {
				n := tc.limit
				goLimit = &n
			}
			goVal := eval_harness.AssertResolvedContextLimit(goLimit, tc.source)
			ailValid := ailVerdict == "ok" || ailVerdict == "unmeasured"
			goValid := goVal == nil || goVal.Valid
			if ailValid != goValid {
				t.Errorf("context_limit parity mismatch: AILANG=%q (valid=%v) vs Go=%+v",
					ailVerdict, ailValid, goVal)
			}
		})
	}
}

func TestActiveMotokoRegistryProfiles_ContextLimitAndEnvelope(t *testing.T) {
	root := findRepoRoot(t)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir repo root: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWd) })

	eng := embed.New(root)
	t.Cleanup(func() { _ = eng.Close() })

	const mod = "tools/motoko/resolved_config_rules"

	// Load prompt sizes directly from disk via prompts/versions.json so this test
	// automatically tracks future teaching-prompt changes.
	versionsRaw, err := os.ReadFile(filepath.Join(root, "prompts", "versions.json"))
	if err != nil {
		t.Fatalf("read prompts/versions.json: %v", err)
	}
	var versionsDoc struct {
		Active   string `json:"active"`
		Versions map[string]struct {
			File string `json:"file"`
		} `json:"versions"`
	}
	if err := json.Unmarshal(versionsRaw, &versionsDoc); err != nil {
		t.Fatalf("decode prompts/versions.json: %v", err)
	}
	promptTokensForVersion := func(ver string) int {
		if ver == "" {
			ver = versionsDoc.Active
		}
		entry, ok := versionsDoc.Versions[ver]
		if !ok || entry.File == "" {
			p := filepath.Join(root, "prompts", ver+".md")
			b, rerr := os.ReadFile(p)
			if rerr != nil {
				t.Fatalf("missing prompt version %q (no entry in versions.json and %v)", ver, rerr)
			}
			return (len(b) + 3) / 4
		}
		b, rerr := os.ReadFile(filepath.Join(root, entry.File))
		if rerr != nil {
			t.Fatalf("read prompt %q (%s): %v", ver, entry.File, rerr)
		}
		return (len(b) + 3) / 4
	}

	regBytes, err := os.ReadFile(filepath.Join(root, "pkg", "modelreg", "models.yml"))
	if err != nil {
		t.Fatalf("read models.yml: %v", err)
	}
	reg, err := modelreg.LoadModelsConfigBytes(regBytes)
	if err != nil {
		t.Fatalf("LoadModelsConfigBytes: %v", err)
	}

	var keys []string
	for k, m := range reg.Models {
		if m.AgentCLI != nil && strings.TrimSpace(*m.AgentCLI) == "motoko" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		t.Fatal("expected agent_cli=motoko entries in models.yml")
	}

	activeCount := 0
	for _, key := range keys {
		m := reg.Models[key]
		prof := strings.TrimSpace(m.MotokoProfile)
		if prof == "" {
			t.Errorf("%s: missing explicit motoko_profile (violates Clause 4)", key)
			continue
		}

		valLimit, err := eng.Call(mod, "expectedCanonicalProfileContextLimit", prof)
		if err != nil {
			t.Fatalf("expectedCanonicalProfileContextLimit(%q): %v", prof, err)
		}
		ctxLimit, err := embed.ToInt(valLimit)
		if err != nil {
			t.Fatalf("ToInt: %v", err)
		}

		if wantRetiredProf, isRetired := retiredForkMotokoRows[key]; isRetired {
			if prof != wantRetiredProf || ctxLimit != 0 {
				t.Errorf("retired row %s: profile=%q ctxLimit=%d, want (%q, 0)", key, prof, ctxLimit, wantRetiredProf)
			}
			continue
		}

		activeCount++
		if ctxLimit <= 0 {
			t.Errorf("active motoko row %s names unpinned/retired motoko_profile %q (context_limit=0, violates Row 22a)", key, prof)
			continue
		}

		sysTokens := promptTokensForVersion(m.DefaultPromptVersion)
		maxOut := m.MaxOutputTokens
		if maxOut <= 0 {
			maxOut = 4096 // std/ai runtime default when unset in models.yml
		}
		threshPct := profileCompactionThresholdPct(prof)

		valEnv, err := eng.Call(mod, "checkProfileContextEnvelope", sysTokens, maxOut, ctxLimit, threshPct)
		if err != nil {
			t.Fatalf("checkProfileContextEnvelope(%s): %v", key, err)
		}
		verdict, err := embed.ToString(valEnv)
		if err != nil {
			t.Fatalf("ToString: %v", err)
		}
		if verdict != "ok_envelope" {
			t.Errorf("active motoko row %s (profile=%s, sysTokens=%d, maxOut=%d, ctxLimit=%d, thresh=%d%%) failed context envelope check: %s",
				key, prof, sysTokens, maxOut, ctxLimit, threshPct, verdict)
		}
	}

	if activeCount < 20 {
		t.Errorf("audited only %d active motoko rows, expected >= 20", activeCount)
	}
}
