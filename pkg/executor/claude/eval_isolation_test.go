package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sunholo-data/ailang/pkg/executor"
)

func TestEvalIsolationArgs(t *testing.T) {
	// A coordinator task must keep loading the repo's and the user's setup.
	for _, task := range []*executor.Task{nil, {Workspace: t.TempDir()}} {
		if args, err := evalIsolationArgs(task); err != nil || args != nil {
			t.Fatalf("not an eval: args = %q, err = %v", args, err)
		}
	}

	ws := t.TempDir()
	args, err := evalIsolationArgs(&executor.Task{EvalRun: true, Workspace: ws})
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.Index(args, "--setting-sources"); i < 0 || args[i+1] != "project" {
		t.Errorf("user and local settings must be off, project on: %q", args)
	}
	for _, flag := range []string{"--strict-mcp-config", "--disable-slash-commands"} {
		if !slices.Contains(args, flag) {
			t.Errorf("missing %s: %q", flag, args)
		}
	}
	if slices.Contains(args, "--mcp-config") {
		t.Errorf("no workspace .mcp.json, but one was passed: %q", args)
	}
	if !json.Valid([]byte(evalIsolationSettings)) {
		t.Error("evalIsolationSettings is not valid JSON")
	}

	mcp := filepath.Join(ws, ".mcp.json")
	if err := os.WriteFile(mcp, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	args, err = evalIsolationArgs(&executor.Task{EvalRun: true, Workspace: ws})
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.Index(args, "--mcp-config"); i < 0 || args[i+1] != mcp {
		t.Errorf("the workspace's own .mcp.json must still load: %q", args)
	}
}
