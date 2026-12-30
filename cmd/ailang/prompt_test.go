package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/testutil"
)

// skipIfBinaryNotAvailable skips the test if the ailang binary is not in
// PATH or is older than the Go sources (a stale install would exercise old
// prompt content — see internal/testutil/ailangbin.go). These tests exec the
// bare name "ailang", so the PATH binary is the one that must be fresh.
func skipIfBinaryNotAvailable(t *testing.T) {
	t.Helper()
	testutil.RequireAilangOnPath(t)
}

// TestStampPromptHeader verifies issue #2617: rendering the active prompt
// displays the compiler version in the heading while preserving the prompt
// revision and leaving the underlying prompt bytes/hashes untouched.
func TestStampPromptHeader(t *testing.T) {
	tests := []struct {
		name            string
		content         string
		promptVersion   string
		compilerVersion string
		want            string
	}{
		{
			name:            "full active prompt stamps compiler version and prompt rev",
			content:         "# AILANG v0.16.21 - AI Teaching Prompt (with IFC Labels + Output Discipline)\n\nbody\n",
			promptVersion:   "v0.16.21",
			compilerVersion: "v1.1.0",
			want:            "# AILANG v1.1.0 (prompt rev v0.16.21) - AI Teaching Prompt (with IFC Labels + Output Discipline)\n\nbody\n",
		},
		{
			name:            "compact active prompt stamps compiler version and compact rev",
			content:         "# AILANG v0.16.21 compact syntax sheet\n\nbody\n",
			promptVersion:   "v0.16.21-compact",
			compilerVersion: "v1.1.0",
			want:            "# AILANG v1.1.0 (prompt rev v0.16.21-compact) compact syntax sheet\n\nbody\n",
		},
		{
			name:            "latest fallback uses heading token for prompt rev",
			content:         "# AILANG v0.16.21 - AI Teaching Prompt\n",
			promptVersion:   "latest",
			compilerVersion: "v1.2.0",
			want:            "# AILANG v1.2.0 (prompt rev v0.16.21) - AI Teaching Prompt\n",
		},
		{
			name:            "dev binary version is shown honestly",
			content:         "# AILANG v0.16.21 - AI Teaching Prompt\n",
			promptVersion:   "v0.16.21",
			compilerVersion: "dev",
			want:            "# AILANG dev (prompt rev v0.16.21) - AI Teaching Prompt\n",
		},
		{
			name:            "matching compiler and prompt version unchanged",
			content:         "# AILANG v0.16.21 - AI Teaching Prompt\n",
			promptVersion:   "v0.16.21",
			compilerVersion: "v0.16.21",
			want:            "# AILANG v0.16.21 - AI Teaching Prompt\n",
		},
		{
			name:            "already stamped header is idempotent",
			content:         "# AILANG v1.1.0 (prompt rev v0.16.21) - AI Teaching Prompt\n",
			promptVersion:   "v0.16.21",
			compilerVersion: "v1.1.0",
			want:            "# AILANG v1.1.0 (prompt rev v0.16.21) - AI Teaching Prompt\n",
		},
		{
			name:            "heading without leading version token preserves text",
			content:         "# AILANG AI Teaching Prompt\nbody\n",
			promptVersion:   "v0.16.21",
			compilerVersion: "v1.1.0",
			want:            "# AILANG v1.1.0 (prompt rev v0.16.21) - AI Teaching Prompt\nbody\n",
		},
		{
			name:            "non-AILANG heading untouched",
			content:         "# Python Reference\nbody\n",
			promptVersion:   "python",
			compilerVersion: "v1.1.0",
			want:            "# Python Reference\nbody\n",
		},
		{
			name:            "empty compiler version untouched",
			content:         "# AILANG v0.16.21 - AI Teaching Prompt\n",
			promptVersion:   "v0.16.21",
			compilerVersion: "",
			want:            "# AILANG v0.16.21 - AI Teaching Prompt\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stampPromptHeader(tt.content, tt.promptVersion, tt.compilerVersion); got != tt.want {
				t.Errorf("stampPromptHeader() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestIsActivePromptVersion verifies that only the active prompt (and its
// compact sibling) receive the stamped compiler-version heading.
func TestIsActivePromptVersion(t *testing.T) {
	if !isActivePromptVersion("") || !isActivePromptVersion("latest") {
		t.Fatal("empty and latest should be treated as active")
	}
	if !isActivePromptVersion("v0.16.21") || !isActivePromptVersion("v0.16.21-compact") {
		t.Fatal("active prompt and its compact sibling should be treated as active")
	}
	if isActivePromptVersion("v0.3.24") {
		t.Fatal("historical prompt v0.3.24 must not be stamped as active")
	}
}

// TestResolveCompactPromptVersion verifies that --compact resolves default/latest
// to an available *-compact version instead of failing on "<active>-compact",
// while still honouring explicit --version requests.
func TestResolveCompactPromptVersion(t *testing.T) {
	got, err := resolveCompactPromptVersion("latest")
	if err != nil {
		t.Fatalf("resolveCompactPromptVersion(latest) error: %v", err)
	}
	if !strings.HasSuffix(got, "-compact") {
		t.Fatalf("resolveCompactPromptVersion(latest) = %q, want *-compact suffix", got)
	}
	gotEmpty, err := resolveCompactPromptVersion("")
	if err != nil || gotEmpty != got {
		t.Fatalf("resolveCompactPromptVersion(\"\") = (%q, %v), want (%q, nil)", gotEmpty, err, got)
	}
	gotExplicit, err := resolveCompactPromptVersion("v0.7.4")
	if err != nil || gotExplicit != "v0.7.4-compact" {
		t.Fatalf("resolveCompactPromptVersion(v0.7.4) = (%q, %v), want (v0.7.4-compact, nil)", gotExplicit, err)
	}
	gotAlready, err := resolveCompactPromptVersion("v0.7.4-compact")
	if err != nil || gotAlready != "v0.7.4-compact" {
		t.Fatalf("resolveCompactPromptVersion(v0.7.4-compact) = (%q, %v), want (v0.7.4-compact, nil)", gotAlready, err)
	}
}

// TestPromptCommand_Help tests the --help flag
func TestPromptCommand_Help(t *testing.T) {
	skipIfBinaryNotAvailable(t)
	cmd := exec.Command("ailang", "prompt", "--help")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Command failed: %v\nOutput: %s", err, output)
	}

	outputStr := string(output)

	// Should contain usage information
	if !strings.Contains(outputStr, "Usage: ailang prompt") {
		t.Error("Help output missing usage line")
	}

	if !strings.Contains(outputStr, "--version") {
		t.Error("Help output missing --version flag")
	}

	if !strings.Contains(outputStr, "--list") {
		t.Error("Help output missing --list flag")
	}

	if !strings.Contains(outputStr, "--info") {
		t.Error("Help output missing --info flag")
	}
}

// TestPromptCommand_List tests the --list flag
func TestPromptCommand_List(t *testing.T) {
	skipIfBinaryNotAvailable(t)
	cmd := exec.Command("ailang", "prompt", "--list")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Command failed: %v\nOutput: %s", err, output)
	}

	outputStr := string(output)

	// Should list available versions
	if !strings.Contains(outputStr, "Available prompt versions") {
		t.Error("List output missing header")
	}

	// Should contain some known versions
	if !strings.Contains(outputStr, "v0.3.24") {
		t.Error("List output missing v0.3.24")
	}

	if !strings.Contains(outputStr, "v0.4.0") {
		t.Error("List output missing v0.4.0")
	}

	// Should mark active version
	if !strings.Contains(outputStr, "*") {
		t.Error("List output doesn't mark active version")
	}
}

// TestPromptCommand_Info tests the --info flag
func TestPromptCommand_Info(t *testing.T) {
	skipIfBinaryNotAvailable(t)
	cmd := exec.Command("ailang", "prompt", "--version", "v0.3.24", "--info")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Command failed: %v\nOutput: %s", err, output)
	}

	outputStr := string(output)

	// Should show metadata
	if !strings.Contains(outputStr, "Version:") {
		t.Error("Info output missing Version field")
	}

	if !strings.Contains(outputStr, "File:") {
		t.Error("Info output missing File field")
	}

	if !strings.Contains(outputStr, "Created:") {
		t.Error("Info output missing Created field")
	}

	if !strings.Contains(outputStr, "Description:") {
		t.Error("Info output missing Description field")
	}

	// Should contain version number
	if !strings.Contains(outputStr, "v0.3.24") {
		t.Error("Info output missing version number")
	}
}

// TestPromptCommand_Default tests getting the default/active prompt
func TestPromptCommand_Default(t *testing.T) {
	skipIfBinaryNotAvailable(t)
	cmd := exec.Command("ailang", "prompt")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Command failed: %v\nOutput: %s", err, output)
	}

	outputStr := string(output)

	// Should contain AILANG content
	if !strings.Contains(outputStr, "AILANG") {
		t.Error("Prompt output doesn't contain 'AILANG'")
	}

	// Should be substantial content (at least 1000 characters)
	if len(outputStr) < 1000 {
		t.Errorf("Prompt output too short (%d chars), expected >1000", len(outputStr))
	}
}

// TestPromptCommand_SpecificVersion tests getting a specific version
func TestPromptCommand_SpecificVersion(t *testing.T) {
	skipIfBinaryNotAvailable(t)
	cmd := exec.Command("ailang", "prompt", "--version", "v0.3.24")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Command failed: %v\nOutput: %s", err, output)
	}

	outputStr := string(output)

	// Should contain AILANG content
	if !strings.Contains(outputStr, "AILANG") {
		t.Error("Prompt output doesn't contain 'AILANG'")
	}

	// Should be substantial content
	if len(outputStr) < 1000 {
		t.Errorf("Prompt output too short (%d chars), expected >1000", len(outputStr))
	}
}

// TestPromptCommand_Latest tests the "latest" keyword
func TestPromptCommand_Latest(t *testing.T) {
	skipIfBinaryNotAvailable(t)
	cmd := exec.Command("ailang", "prompt", "--version", "latest")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Command failed: %v\nOutput: %s", err, output)
	}

	outputStr := string(output)

	// Should contain AILANG content
	if !strings.Contains(outputStr, "AILANG") {
		t.Error("Prompt output doesn't contain 'AILANG'")
	}

	// Should match default prompt (no version specified)
	cmdDefault := exec.Command("ailang", "prompt")
	defaultOutput, err := cmdDefault.CombinedOutput()
	if err != nil {
		t.Fatalf("Default command failed: %v", err)
	}

	if string(output) != string(defaultOutput) {
		t.Error("'latest' version doesn't match default version")
	}
}

// TestPromptCommand_InvalidVersion tests error handling for invalid version
func TestPromptCommand_InvalidVersion(t *testing.T) {
	skipIfBinaryNotAvailable(t)
	cmd := exec.Command("ailang", "prompt", "--version", "v99.99.99")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	err := cmd.Run()

	// Should exit with error
	if err == nil {
		t.Fatal("Command should have failed for invalid version")
	}

	stderrStr := stderr.String()

	// Should contain error message
	if !strings.Contains(stderrStr, "not found") && !strings.Contains(stderrStr, "Error") {
		t.Errorf("Error message doesn't mention version not found: %s", stderrStr)
	}
}

// TestPromptCommand_Piping tests that output is suitable for piping
func TestPromptCommand_Piping(t *testing.T) {
	skipIfBinaryNotAvailable(t)
	cmd := exec.Command("ailang", "prompt")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		t.Fatalf("Command failed: %v\nStderr: %s", err, stderr.String())
	}

	// Prompt content should go to stdout
	if stdout.Len() == 0 {
		t.Error("No output to stdout")
	}

	// Should not have error output (ignore Observatory background log messages)
	stderrStr := stderr.String()
	if stderrStr != "" && !strings.Contains(stderrStr, "Observatory:") {
		t.Errorf("Unexpected stderr output: %s", stderrStr)
	}
}

// TestPromptCommand_InfoWithoutVersion tests --info requires --version
func TestPromptCommand_InfoWithoutVersion(t *testing.T) {
	skipIfBinaryNotAvailable(t)
	// When --info is used without --version, it should default to latest
	cmd := exec.Command("ailang", "prompt", "--info")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Command failed: %v\nOutput: %s", err, output)
	}

	outputStr := string(output)

	// Should show info for latest/active version
	if !strings.Contains(outputStr, "Version:") {
		t.Error("Info output missing Version field")
	}

	// Should be marked as active
	if !strings.Contains(outputStr, "(active)") {
		t.Error("Info for latest should show (active) marker")
	}
}

// TestPromptCommand_InGlobalPath tests that ailang is in PATH
func TestPromptCommand_InGlobalPath(t *testing.T) {
	// This test verifies the binary is installed correctly (and is not a
	// stale install pre-dating the current sources).
	testutil.RequireAilangOnPath(t)

	// If we got here, ailang is in PATH
	// Run a simple command to verify it works
	cmd := exec.Command("ailang", "prompt", "--help")
	err := cmd.Run()
	if err != nil {
		t.Fatalf("ailang command failed even though it's in PATH: %v", err)
	}
}

// TestPromptCommand_EndsWithNewline tests that prompt ends with newline for piping
func TestPromptCommand_EndsWithNewline(t *testing.T) {
	skipIfBinaryNotAvailable(t)
	cmd := exec.Command("ailang", "prompt")
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("Command failed: %v", err)
	}

	// Note: Some prompts might not end with newline, but it's good practice
	// This test documents the behavior rather than enforcing it
	if len(output) > 0 && output[len(output)-1] != '\n' {
		t.Log("Note: Prompt doesn't end with newline (may affect piping)")
	}
}

// TestMain ensures we're running from project root and wires the platform
// backends the way main does (tests never call main).
func TestMain(m *testing.M) {
	if policyReceiptFixtureWorker() {
		return
	}
	testutil.ClearTelemetryEnv()
	registerPlatform()
	// The retired storage selectors are hard errors by design (M-V1-SIMPLIFY-S3
	// M3) — `ailang run` refuses them through the secret-approver gate — and a
	// developer's shell may still export one (CLAUDE.md told every session to).
	// The subprocess tests below inherit this environment; they must measure the
	// binary, not the shell.
	for _, v := range config.RemovedEnvNames() {
		_ = os.Unsetenv(v)
	}
	// AILANG_NO_CACHE disables the compile cache for every command since #1275,
	// and #1275's own workaround told developers to export it; the cache
	// tests here must see the cache. Tests that want it off set it themselves.
	_ = os.Unsetenv(config.EnvNoCache)
	// Check if we're in the project root
	if _, err := os.Stat("prompts/versions.json"); os.IsNotExist(err) {
		// Try to find project root
		if err := os.Chdir("../.."); err != nil {
			panic("Cannot find project root")
		}
	}

	removeCache := testutil.IsolateUserCache()
	code := m.Run()
	removeCache()
	if ailangBinPath != "" {
		_ = os.RemoveAll(filepath.Dir(ailangBinPath))
	}
	os.Exit(code)
}

func TestPromptMapCosts(t *testing.T) {
	for _, path := range []string{"../../prompts/v0.16.21.md", "prompts/v0.16.21.md", "../../docs/docs/prompts/current.md"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "| `M.lookup`") && strings.Contains(line, "O(1) on average") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s missing average constant-time map operations", path)
		}
	}
}
