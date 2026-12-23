package eval_harness

import "github.com/sunholo-data/ailang/internal/prompt"

// prompt_frozen.go — re-exports of prompt.FrozenMarker and prompt.IsHexSHA256
// kept for eval_harness callers after M-PLATFORM-SPLIT S3 consolidated the
// canonical definitions in internal/prompt.

// FrozenMarker records that a prompt version's bytes are immutable because the
// version has been used in at least one banked eval baseline. Decision D-41(c).
type FrozenMarker = prompt.FrozenMarker

// IsHexSHA256 reports whether s is exactly 64 lowercase hex characters.
func IsHexSHA256(s string) bool {
	return prompt.IsHexSHA256(s)
}
