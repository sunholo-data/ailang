package pipeline

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/testutil"
)

// TestJWT_DecodeExample runs the jwt_decode.ail example through the full pipeline
// and verifies correct output.
func TestJWT_DecodeExample(t *testing.T) {
	binary := testutil.FindAilangBinary(t)

	cmd := exec.Command(binary, "run", "--caps", "IO", "--entry", "main",
		"examples/runnable/jwt_decode.ail")
	cmd.Dir = findProjectRoot(t)
	cmd.Env = append(os.Environ(), "OTEL_SDK_DISABLED=true")

	output, err := cmd.CombinedOutput()
	out := string(output)

	if err != nil {
		t.Fatalf("jwt_decode.ail failed: %v\nOutput: %s", err, out)
	}

	// Verify each expected output line
	expected := []string{
		"JWT decoded successfully!",
		`Subject: Some("1234567890")`,
		`Name: Some("Test User")`,
		"Expired at 1700000000: false",
		"Issuer matches: true",
		"Audience matches: true",
	}
	for _, want := range expected {
		if !strings.Contains(out, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, out)
		}
	}
}

// TestJWT_DecodeInvalidToken verifies that decodeJWT returns Err for malformed tokens.
func TestJWT_DecodeInvalidToken(t *testing.T) {
	binary := testutil.FindAilangBinary(t)

	// Create a temporary test file that tries to decode an invalid JWT
	tempDir := t.TempDir()
	testFile := tempDir + "/jwt_invalid.ail"
	err := os.WriteFile(testFile, []byte(`module jwt_invalid
import std/jwt (decodeJWT)
import std/result (Result, Ok, Err)

export func main() -> () ! {IO} = {
  match decodeJWT("not-a-jwt") {
    Err(e) => println("Error: ${e}"),
    Ok(_) => println("BUG: should not succeed")
  }
}
`), 0644)
	if err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	cmd := exec.Command(binary, "run", "--caps", "IO", "--entry", "main", testFile)
	cmd.Dir = findProjectRoot(t)
	cmd.Env = append(os.Environ(), "OTEL_SDK_DISABLED=true")

	output, err := cmd.CombinedOutput()
	out := string(output)
	if err != nil {
		t.Fatalf("jwt_invalid.ail failed: %v\nOutput: %s", err, out)
	}

	if !strings.Contains(out, "Error:") {
		t.Errorf("expected error output for invalid JWT, got:\n%s", out)
	}
	if strings.Contains(out, "BUG") {
		t.Errorf("invalid JWT should not decode successfully, got:\n%s", out)
	}
}

// TestJWT_InvalidUTF8SegmentIsAnError: a segment whose bytes are not UTF-8 is
// not JSON text (RFC 7519 section 7.2), even where the bad byte sits inside a
// JSON string and the parser would otherwise accept it.
func TestJWT_InvalidUTF8SegmentIsAnError(t *testing.T) {
	binary := testutil.FindAilangBinary(t)
	segment := func(raw string) string { return base64.RawURLEncoding.EncodeToString([]byte(raw)) }
	good := segment(`{"sub":"a"}`)
	bad := segment("{\"sub\":\"a\xff\"}")

	file := filepath.Join(t.TempDir(), "jwt_utf8.ail")
	src := `module jwt_utf8
import std/jwt (decodeJWT)

func show(token: string) -> () ! {IO} =
  match decodeJWT(token) {
    Err(e) => println("Error: ${e}"),
    Ok(_) => println("ok")
  }

export func main() -> () ! {IO} = {
  show("` + good + "." + good + `.AA");
  show("` + good + "." + bad + `.AA");
  show("` + bad + "." + good + `.AA")
}
`
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "run", "--quiet", "--caps", "IO", "--entry", "main", file)
	cmd.Dir = findProjectRoot(t)
	cmd.Env = append(os.Environ(), "OTEL_SDK_DISABLED=true")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run failed: %v\n%s", err, output)
	}
	want := "ok\nError: invalid UTF-8 in payload\nError: invalid UTF-8 in header\n"
	if !strings.Contains(string(output), want) {
		t.Errorf("got:\n%s\nwant:\n%s", output, want)
	}
}

// findProjectRoot walks up from the current directory to find the project root.
func findProjectRoot(t *testing.T) string {
	t.Helper()
	// Look for go.mod file starting from common locations
	candidates := []string{
		".",
		"../..",
		"../../..",
		"../../../..",
	}
	for _, dir := range candidates {
		if _, err := os.Stat(dir + "/go.mod"); err == nil {
			abs, _ := os.Getwd()
			if dir == "." {
				return abs
			}
			// Return absolute path
			full := abs + "/" + dir
			return full
		}
	}
	t.Fatal("could not find project root (go.mod)")
	return ""
}
