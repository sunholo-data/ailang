package eval_harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/modelreg"
)

// TST-12B-02
func TestResolveModelPromptVersion(t *testing.T) {
	orig := modelreg.GlobalModelsConfig
	defer func() { modelreg.GlobalModelsConfig = orig }()

	modelreg.GlobalModelsConfig = &modelreg.ModelsConfig{
		Models: map[string]modelreg.ModelConfig{
			"ft-12b": {
				APIName:              "marked/ailang-gemma-4-12b:v1.1.0",
				Provider:             "ollama",
				DefaultPromptVersion: "ft-compact-v1",
			},
			"base-27b": {
				APIName:  "qwen3.8:27b-mxfp8",
				Provider: "ollama",
			},
		},
	}

	// Empty CLI --prompt-version on AILANG falls back to model's DefaultPromptVersion.
	if got := ResolveModelPromptVersion("ft-12b", "ailang", ""); got != "ft-compact-v1" {
		t.Errorf("ResolveModelPromptVersion(ft-12b, ailang, \"\") = %q, want \"ft-compact-v1\"", got)
	}
	// Explicit CLI --prompt-version overrides model default.
	if got := ResolveModelPromptVersion("ft-12b", "ailang", "ft-mid-v1"); got != "ft-mid-v1" {
		t.Errorf("ResolveModelPromptVersion(ft-12b, ailang, \"ft-mid-v1\") = %q, want \"ft-mid-v1\"", got)
	}
	// Non-AILANG languages ignore AILANG prompt versions.
	if got := ResolveModelPromptVersion("ft-12b", "python", ""); got != "" {
		t.Errorf("ResolveModelPromptVersion(ft-12b, python, \"\") = %q, want \"\"", got)
	}
	// Base model with no DefaultPromptVersion keeps empty (active prompt).
	if got := ResolveModelPromptVersion("base-27b", "ailang", ""); got != "" {
		t.Errorf("ResolveModelPromptVersion(base-27b, ailang, \"\") = %q, want \"\"", got)
	}
}

// TST-12B-03
func TestBuildEvalExecutorTask_FineTuneEnvelope(t *testing.T) {
	orig := modelreg.GlobalModelsConfig
	defer func() { modelreg.GlobalModelsConfig = orig }()

	piCLI := "pi"
	piModel := "ollama-rig/marked/ailang-gemma-4-12b:v1.1.0"
	modelreg.GlobalModelsConfig = &modelreg.ModelsConfig{
		Models: map[string]modelreg.ModelConfig{
			"pi-ailang-12b-test": {
				APIName:               "marked/ailang-gemma-4-12b:v1.1.0",
				Provider:              "ollama-rig",
				AgentCLI:              &piCLI,
				AgentModelName:        &piModel,
				DefaultPromptVersion:  "ft-compact-v1",
				DefaultMicrorag:       "off",
				MinimalHarnessContext: true,
				MaxOutputTokens:       8192,
			},
		},
	}

	// Simulate suite-wide --microrag on in parent environment.
	t.Setenv("AILANG_MICRORAG_ENABLED", "1")
	t.Setenv("AILANG_FORCE_AB_MICRORAG", "")
	t.Setenv("AILANG_EVAL_TRAPS_CARD", "")

	spec := &BenchmarkSpec{ID: "fizzbuzz", Timeout: 120}
	cfg := &MultiExecutorConfig{
		ConfigKey: "pi-ailang-12b-test",
		ModelName: piModel,
	}

	directive := maybePrependTrapsCardForModel("pi-ailang-12b-test", "Solve fizzbuzz")
	if directive != "Solve fizzbuzz" {
		t.Errorf("MinimalHarnessContext model must omit dialect-traps card; got %q", directive)
	}

	task, err := BuildEvalExecutorTask(spec, cfg, piModel, t.TempDir(), "compact sys", directive)
	if err != nil {
		t.Fatalf("BuildEvalExecutorTask: %v", err)
	}
	if !task.MinimalHarnessContext {
		t.Errorf("task.MinimalHarnessContext = false, want true")
	}
	if got := task.ExtraEnv["AILANG_MICRORAG_ENABLED"]; got != "0" {
		t.Errorf("task.ExtraEnv[AILANG_MICRORAG_ENABLED] = %q, want \"0\"", got)
	}
	if got := EffectiveMicroragStateForModel("pi-ailang-12b-test"); got != "off" {
		t.Errorf("EffectiveMicroragStateForModel = %q, want \"off\"", got)
	}
}

// TST-12B-04
func TestAILANG12BRegistryEntries(t *testing.T) {
	c, err := LoadModelsConfig("../../../internal/modelreg/models.yml")
	if err != nil {
		t.Fatalf("LoadModelsConfig: %v", err)
	}

	for _, key := range []string{"motoko-ailang-12b", "pi-ailang-12b", "ollama-ailang-12b"} {
		m, err := c.GetModel(key)
		if err != nil {
			t.Fatalf("missing registry row %q: %v", key, err)
		}
		if m.APIName != "marked/ailang-gemma-4-12b:v1.1.0" {
			t.Errorf("%s api_name = %q, want marked/ailang-gemma-4-12b:v1.1.0", key, m.APIName)
		}
		if m.DefaultPromptVersion != "ft-compact-v1" {
			t.Errorf("%s default_prompt_version = %q, want ft-compact-v1", key, m.DefaultPromptVersion)
		}
		if m.ModelFamily != "ailang-gemma-4-12b" {
			t.Errorf("%s model_family = %q, want ailang-gemma-4-12b", key, m.ModelFamily)
		}
	}

	motokoRow, _ := c.GetModel("motoko-ailang-12b")
	if motokoRow.MotokoProfile != "ollama_12b" {
		t.Errorf("motoko-ailang-12b motoko_profile = %q, want ollama_12b", motokoRow.MotokoProfile)
	}
	if !motokoRow.MinimalHarnessContext || motokoRow.DefaultMicrorag != "off" {
		t.Errorf("motoko-ailang-12b fine-tune flags = (minimal=%v, microrag=%q), want (true, \"off\")",
			motokoRow.MinimalHarnessContext, motokoRow.DefaultMicrorag)
	}

	piRow, _ := c.GetModel("pi-ailang-12b")
	if piRow.Provider != "ollama-rig" {
		t.Errorf("pi-ailang-12b provider = %q, want ollama-rig", piRow.Provider)
	}
	if !piRow.MinimalHarnessContext || piRow.DefaultMicrorag != "off" {
		t.Errorf("pi-ailang-12b fine-tune flags = (minimal=%v, microrag=%q), want (true, \"off\")",
			piRow.MinimalHarnessContext, piRow.DefaultMicrorag)
	}
}

// TST-12B-05
func TestRigRotationWiring_AILANG12B(t *testing.T) {
	plistBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "tools", "launchd", "dev.ollama.serve.plist"))
	if err != nil {
		t.Fatalf("read dev.ollama.serve.plist: %v", err)
	}
	plist := string(plistBytes)
	if !strings.Contains(plist, "<key>OLLAMA_MAX_LOADED_MODELS</key>\n\t\t<string>3</string>") &&
		!strings.Contains(strings.ReplaceAll(plist, "\r\n", "\n"), "<key>OLLAMA_MAX_LOADED_MODELS</key>\n\t\t<string>3</string>") {
		t.Errorf("dev.ollama.serve.plist must set OLLAMA_MAX_LOADED_MODELS=3 for qwen3.8 + ailang-12b + embedder co-residency")
	}

	fillerBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "tools", "launchd", "os-rotation-filler.sh"))
	if err != nil {
		t.Fatalf("read os-rotation-filler.sh: %v", err)
	}
	filler := string(fillerBytes)
	for _, want := range []string{
		`OS_FILLER_AILANG_ONLY_MODELS:-motoko-ailang-12b,pi-ailang-12b`,
		`run_chunk "ailang-full" "$PICK_SIG" ailang 3 "$AILANG_PASS_MODELS"`,
		`run_chunk "cross-language" "$PICK_SIG" "$LANGS" 3`,
	} {
		if !strings.Contains(filler, want) {
			t.Errorf("os-rotation-filler.sh missing expected wiring %q", want)
		}
	}
}
