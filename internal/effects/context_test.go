package effects

import (
	"os"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

func TestNewCapability(t *testing.T) {
	cap := NewCapability("IO")

	if cap.Name != "IO" {
		t.Errorf("expected Name='IO', got %q", cap.Name)
	}

	if cap.Meta == nil {
		t.Error("expected Meta map to be initialized")
	}

	if len(cap.Meta) != 0 {
		t.Errorf("expected empty Meta map, got %d entries", len(cap.Meta))
	}
}

func TestNewEffContext(t *testing.T) {
	ctx := NewEffContext([]string{})

	if ctx.Caps == nil {
		t.Error("expected Caps map to be initialized")
	}

	// Debug is auto-granted as a ghost effect
	if !ctx.HasCap("Debug") {
		t.Error("expected Debug capability to be auto-granted (ghost effect)")
	}
	if ctx.Debug == nil {
		t.Error("expected DebugContext to be initialized")
	}
	if len(ctx.Caps) != 1 {
		t.Errorf("expected only Debug capability auto-granted, got %d", len(ctx.Caps))
	}

	// Environment should be loaded
	if ctx.Env.TZ == "" {
		t.Error("expected TZ to have default value")
	}
}

func TestGrantCapability(t *testing.T) {
	ctx := NewEffContext([]string{})

	ioCap := NewCapability("IO")
	ctx.Grant(ioCap)

	if !ctx.HasCap("IO") {
		t.Error("expected IO capability to be granted")
	}

	if ctx.HasCap("FS") {
		t.Error("expected FS capability to not be granted")
	}
}

func TestGrantMultipleCapabilities(t *testing.T) {
	ctx := NewEffContext([]string{})

	ctx.Grant(NewCapability("IO"))
	ctx.Grant(NewCapability("FS"))
	ctx.Grant(NewCapability("Net"))

	caps := []string{"IO", "FS", "Net"}
	for _, name := range caps {
		if !ctx.HasCap(name) {
			t.Errorf("expected %s capability to be granted", name)
		}
	}

	// +1 for auto-granted Debug ghost effect
	if len(ctx.Caps) != 4 {
		t.Errorf("expected 4 capabilities (3 + Debug ghost), got %d", len(ctx.Caps))
	}
}

func TestGrantIdempotent(t *testing.T) {
	ctx := NewEffContext([]string{})

	ctx.Grant(NewCapability("IO"))
	ctx.Grant(NewCapability("IO")) // Grant same cap twice

	// 1 IO + 1 auto-granted Debug = 2
	if len(ctx.Caps) != 2 {
		t.Errorf("expected 2 capabilities (IO + Debug ghost), got %d", len(ctx.Caps))
	}
}

func TestRequireCap_Success(t *testing.T) {
	ctx := NewEffContext([]string{})
	ctx.Grant(NewCapability("IO"))

	err := ctx.RequireCap("IO")
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
}

func TestRequireCap_Missing(t *testing.T) {
	ctx := NewEffContext([]string{})

	err := ctx.RequireCap("IO")
	if err == nil {
		t.Error("expected error for missing capability")
	}

	capErr, ok := err.(*CapabilityError)
	if !ok {
		t.Errorf("expected *CapabilityError, got %T", err)
	}

	if capErr.Effect != "IO" {
		t.Errorf("expected Effect='IO', got %q", capErr.Effect)
	}
}

func TestCapabilityError_Message(t *testing.T) {
	err := NewCapabilityError("FS")
	msg := err.Error()

	expectedSubstrings := []string{
		"effect 'FS'",
		"requires capability",
		"Hint: Run with --caps FS",
	}

	for _, substr := range expectedSubstrings {
		if !contains(msg, substr) {
			t.Errorf("expected error message to contain %q, got: %s", substr, msg)
		}
	}
}

// #2507: an explicit narrow grant now routinely reaches the runtime capability
// error, so the hint must name the whole list to re-run with (granted plus the
// missing effect, sorted, Debug omitted), not just the missing effect.
func TestCapabilityError_HintKeepsGrantedCaps(t *testing.T) {
	ctx := NewEffContext(nil)
	ctx.Grant(NewCapability("IO"))
	ctx.Grant(NewCapability("Env"))

	err := ctx.RequireCap("FS")
	if err == nil {
		t.Fatal("expected a capability error for FS")
	}
	want := "effect 'FS' requires capability, but none provided\nHint: Run with --caps Env,FS,IO"
	if err.Error() != want {
		t.Fatalf("RequireCap hint:\n got %q\nwant %q", err.Error(), want)
	}

	// The Net operations check HasCap themselves and build their error
	// through the same helper.
	_, netErr := netHTTPGet(ctx, []eval.Value{&eval.StringValue{Value: "https://example.com"}})
	if netErr == nil || !contains(netErr.Error(), "Hint: Run with --caps Env,IO,Net") {
		t.Fatalf("httpGet without Net: hint must keep Env,IO, got %v", netErr)
	}

	// With nothing but the ghost Debug granted, the hint is just the effect.
	if got := NewEffContext(nil).RequireCap("FS").Error(); !contains(got, "Hint: Run with --caps FS") || contains(got, "Debug") {
		t.Fatalf("bare context hint: %q", got)
	}
}

func TestLoadEffEnv_Defaults(t *testing.T) {
	// Clear environment variables
	os.Unsetenv("AILANG_SEED")
	os.Unsetenv("TZ")
	os.Unsetenv("LANG")
	os.Unsetenv("AILANG_FS_SANDBOX")

	env, seedSet := loadEffEnv()

	if env.Seed != 0 {
		t.Errorf("expected default Seed=0, got %d", env.Seed)
	}
	if seedSet {
		t.Errorf("expected seedSet=false when AILANG_SEED unset, got true")
	}

	if env.TZ != "UTC" {
		t.Errorf("expected default TZ='UTC', got %q", env.TZ)
	}

	if env.Locale != "C" {
		t.Errorf("expected default Locale='C', got %q", env.Locale)
	}

	if env.Sandbox != "" {
		t.Errorf("expected default Sandbox='', got %q", env.Sandbox)
	}
}

func TestLoadEffEnv_FromEnvironment(t *testing.T) {
	// Set environment variables
	os.Setenv("AILANG_SEED", "42")
	os.Setenv("TZ", "America/New_York")
	os.Setenv("LANG", "en_US.UTF-8")
	os.Setenv("AILANG_FS_SANDBOX", "/tmp/sandbox")

	defer func() {
		os.Unsetenv("AILANG_SEED")
		os.Unsetenv("TZ")
		os.Unsetenv("LANG")
		os.Unsetenv("AILANG_FS_SANDBOX")
	}()

	env, seedSet := loadEffEnv()

	if env.Seed != 42 {
		t.Errorf("expected Seed=42, got %d", env.Seed)
	}
	if !seedSet {
		t.Errorf("expected seedSet=true when AILANG_SEED=42, got false")
	}

	if env.TZ != "America/New_York" {
		t.Errorf("expected TZ='America/New_York', got %q", env.TZ)
	}

	if env.Locale != "en_US.UTF-8" {
		t.Errorf("expected Locale='en_US.UTF-8', got %q", env.Locale)
	}

	if env.Sandbox != "/tmp/sandbox" {
		t.Errorf("expected Sandbox='/tmp/sandbox', got %q", env.Sandbox)
	}
}

func TestLoadEffEnv_InvalidSeed(t *testing.T) {
	os.Setenv("AILANG_SEED", "invalid")
	defer os.Unsetenv("AILANG_SEED")

	env, seedSet := loadEffEnv()

	// Should default to 0 on parse error
	if env.Seed != 0 {
		t.Errorf("expected Seed=0 for invalid input, got %d", env.Seed)
	}
	// Invalid seed → treated as unset (no silent fallback to a valid seed).
	if seedSet {
		t.Errorf("expected seedSet=false for invalid AILANG_SEED, got true")
	}
}

func TestCapabilityMetadata(t *testing.T) {
	cap := NewCapability("FS")
	cap.Meta["sandbox"] = "/tmp"
	cap.Meta["max_bytes"] = 1048576

	if cap.Meta["sandbox"] != "/tmp" {
		t.Errorf("expected sandbox='/tmp', got %v", cap.Meta["sandbox"])
	}

	if cap.Meta["max_bytes"] != 1048576 {
		t.Errorf("expected max_bytes=1048576, got %v", cap.Meta["max_bytes"])
	}
}

// Helper function
func contains(s, substr string) bool {
	return len(s) >= len(substr) && findSubstring(s, substr)
}

func findSubstring(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
