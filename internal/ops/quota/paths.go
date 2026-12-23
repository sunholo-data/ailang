package quota

import (
	"path/filepath"

	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
	"github.com/sunholo-data/ailang/pkg/statedir"
)

// Paths locates the per-user state tree for quota ledgers and provider
// observations. Injected rather than read from the environment directly so
// callers and tests can run against isolated fixture directories.
type Paths struct {
	Home string
	// StateDir is the per-user state tree (quota ledgers, provider quota
	// observations). DefaultPaths fills it from statedir.Dir(), which honours
	// AILANG_STATE_DIR; a fixture that sets only Home gets the default tree
	// beneath it. Read it through State, never directly.
	StateDir string
}

// DefaultPaths uses the real $HOME and statedir.Dir(). An unresolvable state
// directory is left empty, and State then yields the default tree beneath Home.
func DefaultPaths() Paths {
	home := config.Home()
	p := Paths{
		Home: home,
	}
	if d, err := statedir.Dir(); err == nil {
		p.StateDir = d
	}
	return p
}

// State joins elem beneath the per-user state directory.
func (p Paths) State(elem ...string) string {
	dir := p.StateDir
	if dir == "" {
		dir = statedir.UnderHome(p.Home)
	}
	return filepath.Join(append([]string{dir}, elem...)...)
}
