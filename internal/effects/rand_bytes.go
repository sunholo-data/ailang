package effects

import (
	cryptorand "crypto/rand"
	"fmt"
	"io"
)

// MaxRandomBytes bounds a single randomBytes allocation to 16 MiB to guard
// against accidental OOM from untrusted or erroneous lengths.
const MaxRandomBytes = 16 << 20

// SeededBytes fills a fresh n-byte slice deterministically from the per-context
// seeded PRNG for Rand[mode=seeded]. Returns *SeededModeError when no seed was
// configured (no silent fallback). Guarded by the randModeState mutex so
// concurrent draws on a shared EffContext are safe.
func (ctx *EffContext) SeededBytes(op string, n int) ([]byte, error) {
	if n < 0 {
		return nil, fmt.Errorf("randomBytes: length must be non-negative, got %d", n)
	}
	if n > MaxRandomBytes {
		return nil, fmt.Errorf("randomBytes: length %d exceeds maximum %d", n, MaxRandomBytes)
	}
	if n == 0 {
		return []byte{}, nil
	}
	if !ctx.seedSet {
		return nil, &SeededModeError{Op: op}
	}
	src, err := ctx.seededSourceOrErr(op)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, n)
	st := ctx.randModeStateFor()
	st.mu.Lock()
	_, readErr := src.r.Read(buf)
	st.mu.Unlock()
	if readErr != nil {
		return nil, fmt.Errorf("randomBytes: seeded read failed: %w", readErr)
	}
	return buf, nil
}

// RandBytes returns n random bytes respecting the active Rand mode on ctx:
//   - "seeded": deterministic per-context PRNG from AILANG_SEED (fails loudly
//     with *SeededModeError if no seed was provided).
//   - "os" / "crypto": OS CSPRNG via crypto/rand.Reader.
//
// Callers in builtins must enforce ctx.RequireCapWithBudget("Rand", "") before
// calling RandBytes.
func (ctx *EffContext) RandBytes(op string, n int) ([]byte, error) {
	if n < 0 {
		return nil, fmt.Errorf("randomBytes: length must be non-negative, got %d", n)
	}
	if n > MaxRandomBytes {
		return nil, fmt.Errorf("randomBytes: length %d exceeds maximum %d", n, MaxRandomBytes)
	}
	if n == 0 {
		return []byte{}, nil
	}
	if ctx.CurrentRandMode() == "seeded" {
		return ctx.SeededBytes(op, n)
	}
	return randBytesFromReader(cryptorand.Reader, n)
}

func randBytesFromReader(r io.Reader, n int) ([]byte, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, fmt.Errorf("randomBytes: failed to read entropy: %w", err)
	}
	return buf, nil
}
