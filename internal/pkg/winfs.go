package pkg

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"runtime"
	"syscall"
	"time"
)

// Windows reports ERROR_ACCESS_DENIED, not "not found" or "exists", for a path
// another process is in the middle of renaming over or deleting: a file in the
// delete-pending state cannot be opened or re-created until the last handle on
// it closes. While the replacing rename itself holds the file it reports
// ERROR_SHARING_VIOLATION ("being used by another process"), which Go does not
// map to fs.ErrPermission. In a checkout shared by parallel agents both are
// contention, not a permission problem: an O_EXCL lock whose holder just
// released it, or a source file an atomic writer is replacing. Unix never
// reports either this way.
func windowsTransient(err error) bool {
	return isWindowsTransient(runtime.GOOS, err)
}

// WindowsTransient is windowsTransient for the compile cache, whose entries one
// process may remove or replace while another opens them.
func WindowsTransient(err error) bool { return windowsTransient(err) }

// errSharingViolation is Windows' ERROR_SHARING_VIOLATION. It is only ever
// compared under goos == "windows": 32 is EPIPE on Unix.
const errSharingViolation = syscall.Errno(32)

func isWindowsTransient(goos string, err error) bool {
	if goos != "windows" || err == nil {
		return false
	}
	var errno syscall.Errno
	return errors.Is(err, fs.ErrPermission) || (errors.As(err, &errno) && errno == errSharingViolation)
}

// readFileShared is os.ReadFile through openShared: for a file another
// process may be atomically replacing (checkpoint HEAD, a lease record).
func readFileShared(path string) ([]byte, error) {
	f, err := openShared(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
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
