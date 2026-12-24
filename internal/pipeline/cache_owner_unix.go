//go:build unix

package pipeline

import (
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// untrustedOwner says why code read from this file or directory must not run,
// or "": it has to belong to the user or to root, and nobody else may write it.
func untrustedOwner(info fs.FileInfo) string {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return untrustedOwnerOf(int(st.Uid), os.Geteuid(), info.Mode().Perm())
}

// foreignToRoot says why root should not create files in this directory.
func foreignToRoot(info fs.FileInfo) string {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return foreignToRootOf(int(st.Uid), os.Geteuid())
}

func foreignToRootOf(owner, user int) string {
	if user != 0 || owner == 0 {
		return ""
	}
	return fmt.Sprintf("it belongs to user %d, and root keeps no cache there", owner)
}

func untrustedOwnerOf(owner, user int, perm fs.FileMode) string {
	if owner != user && owner != 0 {
		return fmt.Sprintf("it belongs to user %d, not to you (user %d) or root", owner, user)
	}
	if perm&0o022 != 0 {
		return fmt.Sprintf("its mode %04o lets other users write it", perm)
	}
	return ""
}
