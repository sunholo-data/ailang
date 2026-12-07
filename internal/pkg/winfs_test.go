package pkg

import (
	"fmt"
	"io/fs"
	"testing"
)

// The access-denied a delete-pending or mid-rename file gives on Windows is
// contention; the same error elsewhere, and any other error, is not.
func TestIsWindowsTransient(t *testing.T) {
	denied := fmt.Errorf("open x.lock: %w", fs.ErrPermission)
	exists := fmt.Errorf("open x.lock: %w", fs.ErrExist)
	cases := []struct {
		goos string
		err  error
		want bool
	}{
		{"windows", denied, true},
		{"windows", exists, false},
		{"windows", nil, false},
		{"linux", denied, false},
		{"darwin", denied, false},
	}
	for _, c := range cases {
		if got := isWindowsTransient(c.goos, c.err); got != c.want {
			t.Errorf("isWindowsTransient(%q, %v) = %v, want %v", c.goos, c.err, got, c.want)
		}
	}
}
