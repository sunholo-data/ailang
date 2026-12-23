package policy

import (
	"strings"
	"testing"
)

func TestResolve_FSReadOnly(t *testing.T) {
	data := []byte(`
allowed_caps = ["IO", "FS"]
fs_sandbox = "/tmp/sandbox"
fs_read_only = true
timeout_ms = 5000
`)
	p, err := Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if !p.FSReadOnly {
		t.Fatal("expected p.FSReadOnly == true")
	}
	r, err := Resolve(p, "digest")
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if !r.FSReadOnly {
		t.Fatal("expected r.FSReadOnly == true")
	}

	// fs_read_only without FS in allowed_caps must fail loudly.
	noFS := &Policy{
		AllowedCaps: []string{"IO"},
		FSReadOnly:  true,
		TimeoutMs:   5000,
	}
	if _, err := Resolve(noFS, "digest"); err == nil || !strings.Contains(err.Error(), "fs_read_only") {
		t.Fatalf("expected fs_read_only error without FS, got %v", err)
	}
}
