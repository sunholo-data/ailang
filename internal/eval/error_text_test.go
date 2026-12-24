package eval

import (
	"errors"
	"fmt"
	"testing"
)

type placedError struct{}

func (placedError) Error() string            { return "bad (in f at a.ail:3)" }
func (placedError) TextWithoutPlace() string { return "bad" }

func TestErrorTextLeavesOutThePlace(t *testing.T) {
	for want, err := range map[string]error{
		"bad":       placedError{},
		"call: bad": fmt.Errorf("call: %w", placedError{}),
		"plain":     errors.New("plain"),
	} {
		if got := ErrorText(err); got != want {
			t.Errorf("ErrorText(%q) = %q, want %q", err, got, want)
		}
	}
}
