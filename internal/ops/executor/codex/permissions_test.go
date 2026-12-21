package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/executor"
)

// codexQuestionTools is what the coordinator gives every non-pi question task
// (internal/coordinator/provider_executor.go questionTools).
var codexQuestionTools = []string{"Read", "Grep", "Glob", "WebFetch", "WebSearch"}

func TestBuildCodexArgs_NilToolPolicyKeepsBypass(t *testing.T) {
	got, err := buildCodexArgs(&executor.Task{AllowedTools: nil}, "gpt-5.4")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"exec", "--json", "--skip-git-repo-check", bypassApprovalFlag, "--model", "gpt-5.4", "-"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args = %#v, want %#v", got, want)
	}
}

func TestBuildCodexArgs_QuestionToolsRunReadOnly(t *testing.T) {
	got, err := buildCodexArgs(&executor.Task{AllowedTools: codexQuestionTools}, "gpt-5.4")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"exec", "--json", "--skip-git-repo-check",
		"--sandbox", "read-only",
		"-c", `approval_policy="never"`,
		"-c", `web_search="live"`,
		"--model", "gpt-5.4", "-",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args = %#v, want %#v", got, want)
	}
}

// A read-only list without WebFetch/WebSearch switches Codex's hosted web
// search off rather than leaving it at the CLI default.
func TestBuildCodexArgs_ReadOnlyWithoutWebDisablesSearch(t *testing.T) {
	got, err := buildCodexArgs(&executor.Task{AllowedTools: []string{"AilangRead", "AilangCheck"}}, "m")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(got, bypassApprovalFlag) {
		t.Fatalf("read-only list kept the bypass flag: %#v", got)
	}
	if !slices.Contains(got, `web_search="disabled"`) || !slices.Contains(got, "read-only") {
		t.Fatalf("args = %#v, want read-only sandbox with web search disabled", got)
	}
}

func TestBuildCodexArgs_RefusesWhatReadOnlyCannotExpress(t *testing.T) {
	ailangOnly, err := executor.ProfileTools(executor.ToolProfileAILANGOnly)
	if err != nil {
		t.Fatal(err)
	}
	lean, err := executor.ProfileTools(executor.ToolProfileLean)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		allowed []string
		named   []string
	}{
		{"ailang_only profile", ailangOnly, []string{"AilangEdit", "AilangWrite", "AilangRun", "AilangCLI"}},
		{"lean profile", lean, []string{"Bash", "Edit", "Write"}},
		{"mission evaluator", []string{"Read", "Bash"}, []string{"Bash"}},
		{"write tool", []string{"Read", "Write"}, []string{"Write"}},
		// question ∩ ailang_only on a non-pi executor is the empty list: "no
		// tools", which Codex (always a shell) cannot express either.
		{"no tools", executor.IntersectTools(codexQuestionTools, ailangOnly), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args, err := buildCodexArgs(&executor.Task{AllowedTools: tc.allowed}, "m")
			if err == nil {
				t.Fatalf("expected refusal, got argv %#v", args)
			}
			for _, name := range tc.named {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("error does not name %s: %v", name, err)
				}
			}
			if _, derr := daemonExecOptions(&executor.Task{AllowedTools: tc.allowed}, "m", "d", nil); derr == nil || derr.Error() != err.Error() {
				t.Errorf("daemon decision %v differs from exec decision %v", derr, err)
			}
		})
	}
}

func TestDaemonExecOptions_SharesTheExecDecision(t *testing.T) {
	full, err := daemonExecOptions(&executor.Task{}, "m", "d", nil)
	if err != nil {
		t.Fatal(err)
	}
	if full.Sandbox != sandboxFullAccess || full.ApprovalPolicy != approvalNever {
		t.Fatalf("nil tool policy: sandbox=%q approval=%q, want unchanged full access", full.Sandbox, full.ApprovalPolicy)
	}
	if _, set := full.Config["web_search"]; set {
		t.Fatalf("nil tool policy must leave web_search at the CLI default, got %v", full.Config["web_search"])
	}
	ro, err := daemonExecOptions(&executor.Task{AllowedTools: codexQuestionTools}, "m", "d", nil)
	if err != nil {
		t.Fatalf("question tools refused on the daemon path: %v", err)
	}
	if ro.Sandbox != sandboxReadOnly || ro.ApprovalPolicy != approvalNever || ro.Config["web_search"] != webSearchLive {
		t.Fatalf("question tools: sandbox=%q approval=%q web_search=%v", ro.Sandbox, ro.ApprovalPolicy, ro.Config["web_search"])
	}
}

// The read-only sandbox reaches the daemon on the wire: thread/start carries
// it, so the daemon enforces the policy instead of refusing it.
func TestDaemonProtocolSendsReadOnlySandbox(t *testing.T) {
	opts, err := daemonExecOptions(&executor.Task{AllowedTools: codexQuestionTools}, "model", "question", nil)
	if err != nil {
		t.Fatal(err)
	}
	client, server := net.Pipe()
	defer client.Close()
	params := make(chan map[string]any, 1)
	go func() {
		defer server.Close()
		dec := json.NewDecoder(server)
		enc := json.NewEncoder(server)
		for {
			var req map[string]any
			if dec.Decode(&req) != nil {
				return
			}
			switch req["method"] {
			case "initialize":
				_ = enc.Encode(map[string]any{"id": req["id"], "result": map[string]any{}})
			case "thread/start":
				p, _ := req["params"].(map[string]any)
				params <- p
				return // closing the pipe ends the protocol run
			}
		}
	}()
	_ = runDaemonProtocol(context.Background(), &jsonLineDaemonTransport{encoder: json.NewEncoder(client), decoder: json.NewDecoder(client)}, opts, &strings.Builder{})
	select {
	case p := <-params:
		cfg, _ := p["config"].(map[string]any)
		if p["sandbox"] != "read-only" || p["approvalPolicy"] != "never" || cfg["web_search"] != "live" {
			t.Fatalf("thread/start params = %v", p)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("daemon never received thread/start")
	}
}

// End to end through ExecuteStreaming with a fake codex that records its argv:
// a question task runs read-only and banks the policy it ran under; a task
// naming a shell tool is refused before codex starts, on both runtimes.
func TestExecuteStreamingHonoursToolPolicy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("mock binary tests use /bin/sh; skipping on windows")
	}
	dir := t.TempDir()
	body := `{"type":"session","session_id":"s1"}` + "\n" +
		`{"type":"message","turn_number":1,"text":"ok","tokens_used":{"input":5,"output":3}}` + "\n" +
		`{"type":"result","tokens_used":{"input":5,"output":3},"status":"success"}` + "\n"
	fixture := filepath.Join(dir, "fixture.jsonl")
	if err := os.WriteFile(fixture, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	argvFile := filepath.Join(dir, "argv.txt")
	fake := filepath.Join(dir, "fake-codex")
	script := fmt.Sprintf("#!/bin/sh\nfor a in \"$@\"; do printf '%%s\\n' \"$a\"; done > %q\ncat >/dev/null\ncat %q\n", argvFile, fixture)
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	e, _ := New(&executor.Config{CodexPath: fake, CodexModel: "gpt-5-codex", TimeoutSeconds: 10})
	run := func(allowed []string) (*executor.Result, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return e.ExecuteStreaming(ctx, &executor.Task{ID: "t", Directive: "q", AllowedTools: allowed}, &executor.NoOpEventHandler{})
	}

	t.Setenv("AILANG_CODEX_RUNTIME", "")
	res, err := run(codexQuestionTools)
	if err != nil {
		t.Fatalf("question task: %v", err)
	}
	raw, err := os.ReadFile(argvFile)
	if err != nil {
		t.Fatal(err)
	}
	argv := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if slices.Contains(argv, bypassApprovalFlag) || !slices.Contains(argv, "read-only") {
		t.Fatalf("question task argv = %#v, want --sandbox read-only and no bypass", argv)
	}
	if want := []string{"sandbox:read-only", "approval:never", "web_search:live"}; !reflect.DeepEqual(res.ToolPolicy, want) {
		t.Fatalf("banked ToolPolicy = %#v, want %#v", res.ToolPolicy, want)
	}

	if res, err = run(nil); err != nil || !reflect.DeepEqual(res.ToolPolicy, []string{executor.ToolPolicyCLIDefault}) {
		t.Fatalf("nil tool policy: err=%v ToolPolicy=%#v", err, res)
	}

	for _, rt := range []string{"", "daemon"} {
		t.Setenv("AILANG_CODEX_RUNTIME", rt)
		_ = os.Remove(argvFile)
		if _, err := run([]string{"Read", "Bash"}); err == nil || !strings.Contains(err.Error(), "Bash") {
			t.Fatalf("runtime %q: shell tool not refused: %v", rt, err)
		}
		if _, statErr := os.Stat(argvFile); statErr == nil {
			t.Fatalf("runtime %q: codex was launched for a refused task", rt)
		}
	}
}
