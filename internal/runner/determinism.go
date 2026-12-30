package runner

import (
	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/effects"
)

// seeded reports whether the caller asked for a seed. An embedded caller may set
// Seed alone; the CLI also sets SeedSet, so that --seed 0 counts.
func (o Options) seeded() bool { return o.SeedSet || o.Seed != 0 }

// applyDeterminism connects --seed and --virtual-time to one execution.
//
// The seed goes to both reproducible sources of std/rand: the default one and
// the one of Rand[mode=seeded], where it beats AILANG_SEED. Rand[mode=crypto],
// uuid4 and unseeded randomBytes stay unpredictable: they make secrets. The two
// flags are independent, so a seed alone leaves the clock real.
//
// Each --batch input calls this again, so its output does not depend on its
// place in the list.
func applyDeterminism(effCtx *effects.EffContext, opts Options) {
	if opts.seeded() {
		effCtx.SetSeededModeSeed(int64(opts.Seed))
		builtins.SetRandSeed(int64(opts.Seed))
	}
	if opts.VirtualTime {
		effCtx.EnableVirtualTime()
	}
}
