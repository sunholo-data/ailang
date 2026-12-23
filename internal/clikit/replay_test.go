package clikit

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ailtrace "github.com/sunholo-data/ailang/internal/trace"
	"github.com/sunholo-data/ailang/pkg/ai"
)

type stubReplayProvider struct {
	models  []string
	routing []*ai.AIRoutingPolicy
	failFor map[string]error
}

func (p *stubReplayProvider) Name() string { return "openrouter" }

func (p *stubReplayProvider) Generate(_ context.Context, req *ai.Request) (*ai.Response, error) {
	p.models = append(p.models, req.Model)
	p.routing = append(p.routing, req.Routing)
	if err, ok := p.failFor[req.Model]; ok {
		return nil, err
	}
	return &ai.Response{Text: "hello", Model: req.Model, RequestedModel: req.Model}, nil
}

func (p *stubReplayProvider) Step(_ context.Context, req *ai.Request) (*ai.Response, error) {
	return p.Generate(context.Background(), req)
}

func TestLoadReplaySpec_WrapPinRerouteAndWarningsFile(t *testing.T) {
	dir := t.TempDir()
	warnPath := filepath.Join(dir, "warnings.jsonl")
	t.Setenv(EnvReplayWarningsFile, warnPath)
	t.Setenv(EnvReplayTrace, "")
	t.Setenv(EnvReplayReroute, "")

	tracePath := filepath.Join(dir, "baseline.jsonl")
	lines := []string{
		`{"version":"1.0","event":"module_start","timestamp_ns":1,"module":{"name":"demo","caps":["AI"]}}`,
		`{"version":"1.0","event":"effect","timestamp_ns":2,"effect":{"effect_name":"AI","op_name":"call","route":{"requested_model":"openrouter/auto","resolved_model":"retiredvendor/old-v1"}}}`,
	}
	if err := os.WriteFile(tracePath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	spec, err := LoadReplaySpec(tracePath, false)
	if err != nil || spec == nil {
		t.Fatalf("LoadReplaySpec: %v", err)
	}
	// Unknown vendor/model prefix gets prefixed with "openrouter:" for CLI GuessProvider.
	if got := spec.InferredCLIModel(); got != "openrouter:retiredvendor/old-v1" {
		t.Fatalf("InferredCLIModel() = %q, want %q", got, "openrouter:retiredvendor/old-v1")
	}

	prov := &stubReplayProvider{
		failFor: map[string]error{
			"retiredvendor/old-v1": ai.NewAIError(ai.CodeModelNotFound, "model retiredvendor/old-v1 not found", false),
		},
	}
	base := ai.NewHandler(prov, "openrouter/auto", ai.WithRoutingPolicy(&ai.AIRoutingPolicy{Prefer: ai.PreferCheapest}))
	var stderr bytes.Buffer
	wrapped := spec.Wrap(base, &stderr)

	if _, err := wrapped.Call("ping"); err == nil {
		t.Fatal("expected error for retired resolved_model")
	}
	if len(prov.models) != 1 || prov.models[0] != "retiredvendor/old-v1" || prov.routing[0] != nil {
		t.Fatalf("unexpected pinned call: models=%v routing=%+v", prov.models, prov.routing)
	}
	if !strings.Contains(stderr.String(), ai.ReplayWarnResolvedModelUnavailable) {
		t.Errorf("stderr missing warning code: %s", stderr.String())
	}
	persisted := ReadReplayWarningsFile(warnPath)
	if len(persisted) != 1 || persisted[0].Code != ai.ReplayWarnResolvedModelUnavailable {
		t.Fatalf("persisted warnings = %+v, want 1 %s", persisted, ai.ReplayWarnResolvedModelUnavailable)
	}

	// Corrupt JSONL fails loudly.
	badPath := filepath.Join(dir, "bad.jsonl")
	if err := os.WriteFile(badPath, []byte("{corrupt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadReplaySpec(badPath, false); err == nil {
		t.Fatal("expected LoadReplaySpec to fail loudly on corrupt JSONL")
	}
}

func TestRunReplay_PinToResolvedRerouteWarningsAndBackCompat(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "routed_demo.ail")
	if err := os.WriteFile(srcPath, []byte("module routed_demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	routedBaselineLines := []string{
		`{"version":"1.0","event":"module_start","timestamp_ns":1,"module":{"name":"routed_demo","caps":["IO","AI"]}}`,
		`{"version":"1.0","event":"effect","timestamp_ns":2,"effect":{"effect_name":"AI","op_name":"call","args":["hi"],"result":"hello","route":{"requested_model":"openrouter/auto","resolved_model":"anthropic/claude-sonnet-4.5","resolved_provider":"Anthropic"}}}`,
		`{"version":"1.0","event":"module_end","timestamp_ns":3,"module":{"name":"routed_demo"}}`,
	}
	tracePath := filepath.Join(dir, "routed.jsonl")
	if err := os.WriteFile(tracePath, []byte(strings.Join(routedBaselineLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("default_pins_to_resolved_model", func(t *testing.T) {
		opts, err := ParseReplayFlags([]string{"--file", srcPath, "--json", "--quiet", tracePath})
		if err != nil {
			t.Fatalf("ParseReplayFlags: %v", err)
		}
		if opts.Reroute {
			t.Fatal("expected default opts.Reroute == false")
		}

		var gotExec ReplayExecRequest
		opts.ExecTrace = func(req ReplayExecRequest) ([]ailtrace.TraceEvent, []ai.TraceReplayWarning, error) {
			gotExec = req
			events, err := ailtrace.ReadJSONL(strings.NewReader(strings.Join(routedBaselineLines, "\n")))
			return events, nil, err
		}

		var stdout, stderr bytes.Buffer
		code := RunReplay(opts, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("RunReplay exit = %d, want 0 (stderr=%s)", code, stderr.String())
		}
		if gotExec.Reroute {
			t.Error("execReq.Reroute = true, want false")
		}
		if gotExec.AIModel != "anthropic/claude-sonnet-4.5" {
			t.Errorf("execReq.AIModel = %q, want inferred pinned model %q", gotExec.AIModel, "anthropic/claude-sonnet-4.5")
		}
		var res ReplayCompareOutput
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal json output: %v", err)
		}
		if !res.Match || len(res.Warnings) != 0 {
			t.Errorf("unexpected CompareResult: %+v", res)
		}
	})

	t.Run("reroute_flag_opts_into_live_routing", func(t *testing.T) {
		opts, err := ParseReplayFlags([]string{"--reroute", "--file", srcPath, "--json", "--quiet", tracePath})
		if err != nil {
			t.Fatalf("ParseReplayFlags: %v", err)
		}
		if !opts.Reroute {
			t.Fatal("expected opts.Reroute == true when --reroute is passed")
		}

		var gotExec ReplayExecRequest
		opts.ExecTrace = func(req ReplayExecRequest) ([]ailtrace.TraceEvent, []ai.TraceReplayWarning, error) {
			gotExec = req
			events, err := ailtrace.ReadJSONL(strings.NewReader(strings.Join(routedBaselineLines, "\n")))
			return events, nil, err
		}

		var stdout, stderr bytes.Buffer
		code := RunReplay(opts, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("RunReplay(--reroute) exit = %d, want 0 (stderr=%s)", code, stderr.String())
		}
		if !gotExec.Reroute {
			t.Error("execReq.Reroute = false, want true")
		}
		if gotExec.AIModel != "openrouter/auto" {
			t.Errorf("execReq.AIModel = %q, want inferred requested_model %q", gotExec.AIModel, "openrouter/auto")
		}
	})

	t.Run("unavailable_resolved_model_surfaces_structured_warning", func(t *testing.T) {
		opts, err := ParseReplayFlags([]string{"--file", srcPath, "--json", "--quiet", tracePath})
		if err != nil {
			t.Fatalf("ParseReplayFlags: %v", err)
		}
		opts.ExecTrace = func(req ReplayExecRequest) ([]ailtrace.TraceEvent, []ai.TraceReplayWarning, error) {
			warnings := []ai.TraceReplayWarning{
				{
					Code:           ai.ReplayWarnResolvedModelUnavailable,
					CallIndex:      0,
					OpName:         "call",
					RequestedModel: "openrouter/auto",
					ResolvedModel:  "anthropic/claude-sonnet-4.5",
					Message:        "resolved_model \"anthropic/claude-sonnet-4.5\" is no longer available",
				},
			}
			return nil, warnings, os.ErrNotExist
		}

		var stdout, stderr bytes.Buffer
		code := RunReplay(opts, &stdout, &stderr)
		if code != 2 {
			t.Fatalf("RunReplay(unavailable model) exit = %d, want 2", code)
		}
		var res ReplayCompareOutput
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("expected structured JSON result with warning on --json failure, got %q: %v", stdout.String(), err)
		}
		if len(res.Warnings) != 1 || res.Warnings[0].Code != ai.ReplayWarnResolvedModelUnavailable {
			t.Fatalf("CompareResult.Warnings = %+v, want 1 %s warning", res.Warnings, ai.ReplayWarnResolvedModelUnavailable)
		}
	})

	t.Run("back_compat_non_ai_trace", func(t *testing.T) {
		ioLines := []string{
			`{"version":"1.0","event":"module_start","timestamp_ns":1,"module":{"name":"routed_demo","caps":["IO"]}}`,
			`{"version":"1.0","event":"effect","timestamp_ns":2,"effect":{"effect_name":"IO","op_name":"println","args":["ok"],"result":"()"}}`,
			`{"version":"1.0","event":"module_end","timestamp_ns":3,"module":{"name":"routed_demo"}}`,
		}
		ioTracePath := filepath.Join(dir, "io_only.jsonl")
		if err := os.WriteFile(ioTracePath, []byte(strings.Join(ioLines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		opts, err := ParseReplayFlags([]string{"--file", srcPath, "--json", "--quiet", ioTracePath})
		if err != nil {
			t.Fatalf("ParseReplayFlags: %v", err)
		}
		opts.ExecTrace = func(req ReplayExecRequest) ([]ailtrace.TraceEvent, []ai.TraceReplayWarning, error) {
			if req.AIModel != "" {
				t.Errorf("non-AI trace should not infer AIModel, got %q", req.AIModel)
			}
			events, err := ailtrace.ReadJSONL(strings.NewReader(strings.Join(ioLines, "\n")))
			return events, nil, err
		}

		var stdout, stderr bytes.Buffer
		if code := RunReplay(opts, &stdout, &stderr); code != 0 {
			t.Fatalf("back-compat RunReplay exit = %d, want 0", code)
		}
		if strings.Contains(stdout.String(), `"warnings"`) {
			t.Errorf("back-compat JSON output should omit empty warnings field, got: %s", stdout.String())
		}
	})
}
