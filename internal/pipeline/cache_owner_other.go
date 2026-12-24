//go:build !unix

package pipeline

import "io/fs"

// untrustedOwner has no owner to read off unix. On Windows the access rules of
// the user's profile protect the cache directory.
func untrustedOwner(fs.FileInfo) string { return "" }

func foreignToRoot(fs.FileInfo) string { return "" }
