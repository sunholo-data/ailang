package opsconfig

import (
	"testing"
	"time"
)

func TestParseAITimeout(t *testing.T) {
	valid := []struct {
		in   string
		want time.Duration
	}{
		{"", 0},
		{"   ", 0},
		{"30s", 30 * time.Second},
		{"2m", 2 * time.Minute},
		{"1m30s", 90 * time.Second},
		{"500ms", 500 * time.Millisecond},
		{"120", 120 * time.Second},
		{" 45 ", 45 * time.Second},
	}
	for _, tc := range valid {
		got, err := ParseAITimeout(tc.in)
		if err != nil {
			t.Errorf("ParseAITimeout(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseAITimeout(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}

	invalid := []string{"0", "0s", "-5s", "-10", "bogus", "12.5", "10d"}
	for _, in := range invalid {
		got, err := ParseAITimeout(in)
		if err == nil {
			t.Errorf("ParseAITimeout(%q) = %v, want error", in, got)
		}
	}
}

func TestAITimeoutEnv(t *testing.T) {
	t.Setenv(EnvAITimeout, "")
	if got, err := AITimeout(); err != nil || got != 0 {
		t.Fatalf("unset: got (%v, %v), want (0, nil)", got, err)
	}

	t.Setenv(EnvAITimeout, "45s")
	if got, err := AITimeout(); err != nil || got != 45*time.Second {
		t.Fatalf("45s: got (%v, %v), want (45s, nil)", got, err)
	}

	t.Setenv(EnvAITimeout, "90")
	if got, err := AITimeout(); err != nil || got != 90*time.Second {
		t.Fatalf("90: got (%v, %v), want (90s, nil)", got, err)
	}

	t.Setenv(EnvAITimeout, "not-a-duration")
	if _, err := AITimeout(); err == nil {
		t.Fatal("invalid AILANG_AI_TIMEOUT: expected error, got nil")
	}
}
