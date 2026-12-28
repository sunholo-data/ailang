package effects

import (
	"bytes"
	"errors"
	"testing"
)

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

func TestRandBytes_Validation(t *testing.T) {
	ctx := NewEffContext([]string{})

	if _, err := ctx.RandBytes("_rand_bytes", -1); err == nil {
		t.Fatal("expected error for negative length")
	}
	if _, err := ctx.RandBytes("_rand_bytes", MaxRandomBytes+1); err == nil {
		t.Fatal("expected error for length exceeding MaxRandomBytes")
	}
	got, err := ctx.RandBytes("_rand_bytes", 0)
	if err != nil {
		t.Fatalf("RandBytes(0) unexpected error: %v", err)
	}
	if len(got) != 0 || got == nil {
		t.Fatalf("RandBytes(0) = %#v, want non-nil empty slice", got)
	}
}

func TestRandBytes_CSPRNGMode(t *testing.T) {
	ctx := NewEffContext([]string{})

	a, err := ctx.RandBytes("_rand_bytes", 32)
	if err != nil {
		t.Fatalf("os mode RandBytes(32) failed: %v", err)
	}
	b, err := ctx.RandBytes("_rand_bytes", 32)
	if err != nil {
		t.Fatalf("os mode RandBytes(32) second call failed: %v", err)
	}
	if len(a) != 32 || len(b) != 32 {
		t.Fatalf("unexpected lengths: %d, %d", len(a), len(b))
	}
	if bytes.Equal(a, b) {
		t.Fatal("two 32-byte CSPRNG draws should not be equal")
	}

	// Explicit crypto mode also uses crypto/rand.
	ctx.PushRandMode("crypto")
	defer ctx.PopRandMode("crypto")
	c, err := ctx.RandBytes("_rand_bytes", 24)
	if err != nil {
		t.Fatalf("crypto mode RandBytes(24) failed: %v", err)
	}
	if len(c) != 24 {
		t.Fatalf("crypto mode length = %d, want 24", len(c))
	}
}

func TestRandBytes_SeededModeDeterministic(t *testing.T) {
	draw := func(seed int64, n int) []byte {
		ctx := NewEffContext([]string{})
		ctx.SetSeededModeSeed(seed)
		ctx.PushRandMode("seeded")
		defer ctx.PopRandMode("seeded")
		out, err := ctx.RandBytes("_rand_bytes", n)
		if err != nil {
			t.Fatalf("seeded RandBytes(%d) failed: %v", n, err)
		}
		return out
	}

	a1 := draw(42, 32)
	a2 := draw(42, 32)
	b := draw(43, 32)

	if !bytes.Equal(a1, a2) {
		t.Fatalf("same seed produced different bytes:\n  %x\n  %x", a1, a2)
	}
	if bytes.Equal(a1, b) {
		t.Fatalf("different seeds produced identical bytes: %x", a1)
	}
}

func TestRandBytes_SeededNoSeedTypedError(t *testing.T) {
	ctx := NewEffContext([]string{})
	ctx.PushRandMode("seeded")
	defer ctx.PopRandMode("seeded")

	_, err := ctx.RandBytes("_rand_bytes", 16)
	if err == nil {
		t.Fatal("expected *SeededModeError when no seed is set")
	}
	var sme *SeededModeError
	if !errors.As(err, &sme) {
		t.Fatalf("expected *SeededModeError, got %T: %v", err, err)
	}
	if sme.Op != "_rand_bytes" {
		t.Errorf("SeededModeError.Op = %q, want _rand_bytes", sme.Op)
	}
}

func TestRandBytes_ReaderFailure(t *testing.T) {
	wantErr := errors.New("entropy exhausted")
	_, err := randBytesFromReader(failingReader{err: wantErr}, 16)
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped reader error %v, got %v", wantErr, err)
	}
}
