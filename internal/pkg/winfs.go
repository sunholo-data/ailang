package pkg

import (
	"errors"
	"io/fs"
	"os"
	"runtime"
	"time"
)

// Windows reports ERROR_ACCESS_DENIED, not "not found" or "exists", for a path
// another process is in the middle of renaming over or deleting: a file in the
// delete-pending state cannot be opened or re-created until the last handle on
// it closes. In a checkout shared by parallel agents that is contention, not a
// permission problem: an O_EXCL lock whose holder just released it, or a source
// file an atomic writer is replacing. Unix never reports it this way.
func windowsTransient(err error) bool {
	return isWindowsTransient(runtime.GOOS, err)
}

func isWindowsTransient(goos string, err error) bool {
	return goos == "windows" && errors.Is(err, fs.ErrPermission)
}

// openShared opens a file another process may be atomically replacing,
// retrying for up to ~200ms while Windows reports the transient access-denied.
// A denial that outlasts that is returned as it is: it is a real permission
// problem, not contention.
func openShared(path string) (*os.File, error) {
	for attempt := 0; ; attempt++ {
		f, err := os.Open(path)
		if err == nil || !windowsTransient(err) || attempt >= 200 {
			return f, err
		}
		time.Sleep(time.Millisecond)
	}
}
