package effects

import "fmt"

// ErrCodeFSReadOnly is the structured error code emitted when a mutating FS
// operation is attempted while FS is granted in read-only mode (FS[mode=read]
// or policy fs_read_only = true).
const ErrCodeFSReadOnly = "E_FS_READ_ONLY"

// FSReadOnly reports whether filesystem mutations are forbidden on ctx.
func (ctx *EffContext) FSReadOnly() bool {
	return ctx != nil && ctx.Env.FSReadOnly
}

// fsReadOnlyError builds the fail-loud refusal for a mutating FS operation.
func (ctx *EffContext) fsReadOnlyError(opOrPath string) error {
	return fmt.Errorf("%s: %s refused because FS is granted in read-only mode (remove mode=read or fs_read_only to allow writes)", ErrCodeFSReadOnly, opOrPath)
}
