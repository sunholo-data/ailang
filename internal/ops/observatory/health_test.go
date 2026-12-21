package observatory

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func captureLog(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	origOut := log.Writer()
	origFlags := log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	defer func() {
		log.SetOutput(origOut)
		log.SetFlags(origFlags)
	}()
	fn()
	return buf.String()
}

func TestCheckHealth_RateLimits2GBWarning(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "observatory.db")

	// First call emits the loud >2GB warning and writes the stamp file.
	out1 := captureLog(t, func() {
		checkHealthWithSizes(dbPath, 2100, 0)
	})
	if !strings.Contains(out1, "DB exceeds 2GB threshold") {
		t.Fatalf("expected >2GB warning on first call, got: %q", out1)
	}
	stamp := dbPath + SizeWarnStampSuffix
	if _, err := os.Stat(stamp); err != nil {
		t.Fatalf("expected stamp file %s to exist: %v", stamp, err)
	}

	// Second immediate call is suppressed.
	out2 := captureLog(t, func() {
		checkHealthWithSizes(dbPath, 2100, 0)
	})
	if out2 != "" {
		t.Fatalf("expected second immediate >2GB warning to be suppressed, got: %q", out2)
	}

	// Expired stamp (>24h old) warns again.
	old := time.Now().Add(-SizeWarnInterval - time.Minute)
	if err := os.Chtimes(stamp, old, old); err != nil {
		t.Fatalf("chtimes stamp: %v", err)
	}
	out3 := captureLog(t, func() {
		checkHealthWithSizes(dbPath, 2100, 0)
	})
	if !strings.Contains(out3, "DB exceeds 2GB threshold") {
		t.Fatalf("expected >2GB warning after stamp expired, got: %q", out3)
	}

	// A different DB path is rate-limited independently.
	otherDB := filepath.Join(tmp, "other.db")
	outOther := captureLog(t, func() {
		checkHealthWithSizes(otherDB, 2100, 0)
	})
	if !strings.Contains(outOther, "DB exceeds 2GB threshold") {
		t.Fatalf("expected >2GB warning for separate dbPath, got: %q", outOther)
	}
}

func TestCheckHealth_RateLimits200MBAndEscalatesTo2GB(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "observatory.db")

	out1 := captureLog(t, func() {
		checkHealthWithSizes(dbPath, 250, 0)
	})
	if !strings.Contains(out1, "warn threshold: 200MB") {
		t.Fatalf("expected 200MB warning on first call, got: %q", out1)
	}

	out2 := captureLog(t, func() {
		checkHealthWithSizes(dbPath, 250, 0)
	})
	if out2 != "" {
		t.Fatalf("expected repeat 200MB warning to be suppressed, got: %q", out2)
	}

	// Escalating from 250MB to >2GB must still warn immediately.
	out3 := captureLog(t, func() {
		checkHealthWithSizes(dbPath, 2500, 0)
	})
	if !strings.Contains(out3, "DB exceeds 2GB threshold") {
		t.Fatalf("expected escalation to >2GB to warn immediately, got: %q", out3)
	}

	// Subsequent 200MB and >2GB warnings are now both suppressed for 24h.
	out4 := captureLog(t, func() {
		checkHealthWithSizes(dbPath, 250, 0)
		checkHealthWithSizes(dbPath, 2500, 0)
	})
	if out4 != "" {
		t.Fatalf("expected warnings suppressed after danger stamp, got: %q", out4)
	}
}
