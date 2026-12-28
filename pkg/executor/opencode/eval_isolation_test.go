package opencode

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/pkg/executor"
)

func fakeOpenCode(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "opencode")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestEvalIsolationEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip(skipWindows)
	}
	oc := fakeOpenCode(t, `echo '{"mcp":{"ailang-docs":{"enabled":true},"other":{}},"provider":{"x":{"apiKey":"s3cret"}}}'`)
	eval := &executor.Task{EvalRun: true}
	for _, tc := range []struct{ extras, wantEnv, wantExtras string }{
		{"", `OPENCODE_CONFIG_CONTENT={"mcp":{"ailang-docs":{"enabled":false},"other":{"enabled":false}}} OPENCODE_DISABLE_EXTERNAL_SKILLS=1`, "none"},
		{"opencode:ailang-docs", `OPENCODE_CONFIG_CONTENT={"mcp":{"ailang-docs":{"enabled":true},"other":{"enabled":false}}} OPENCODE_DISABLE_EXTERNAL_SKILLS=1`, "opencode:ailang-docs"},
		{"opencode:skills", `OPENCODE_CONFIG_CONTENT={"mcp":{"ailang-docs":{"enabled":false},"other":{"enabled":false}}}`, "opencode:skills"},
	} {
		t.Setenv(config.EnvEvalExtras, tc.extras)
		env, extras, err := evalIsolationEnv(context.Background(), oc, os.Environ(), eval)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(env, " "); got != tc.wantEnv {
			t.Errorf("%q: env = %s", tc.extras, got)
		}
		if got := executor.FormatEvalExtras("opencode", extras); got != tc.wantExtras {
			t.Errorf("%q: extras = %s", tc.extras, got)
		}
	}

	t.Setenv(config.EnvEvalExtras, "opencode:typo")
	if _, _, err := evalIsolationEnv(context.Background(), oc, os.Environ(), eval); err == nil {
		t.Error("an unknown server name was accepted")
	}

	// Not isolated is an error, never a quiet ordinary run; and no config leaks into it.
	t.Setenv(config.EnvEvalExtras, "")
	for _, body := range []string{"exit 3", "echo 's3cret not json'"} {
		_, _, err := evalIsolationEnv(context.Background(), fakeOpenCode(t, body), os.Environ(), eval)
		if err == nil || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%q: err = %v", body, err)
		}
	}

	// Control: a coordinator task keeps the machine's setup, and asks nothing.
	if env, _, err := evalIsolationEnv(context.Background(), "/nonexistent", nil, &executor.Task{}); env != nil || err != nil {
		t.Errorf("non-eval: env = %q, err = %v", env, err)
	}
}
