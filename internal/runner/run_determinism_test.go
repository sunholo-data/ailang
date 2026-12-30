package runner

import (
	"strings"
	"testing"
)

const determinismProgram = `module determinism
import std/io (println)
import std/clock (now, sleep)
import std/rand (randInt, randFloat, randBool)

func pinned() -> int ! {Rand[mode=seeded]} = randInt(0, 1000000000)

export func draws() -> () ! {IO, Rand} {
  println(show([randInt(0, 1000000000), randInt(0, 1000000000)]));
  println(show(randFloat(0.0, 1.0)));
  println(show(randBool()))
}
export func seeded() -> () ! {IO, Rand[mode=seeded]} = println(show([pinned(), pinned()]))
export func times() -> () ! {IO, Clock} {
  println(show(now()));
  sleep(3000);
  println(show(now()))
}
export func realTime() -> () ! {IO, Clock} = println(show(now() > 1000000000000))
`

// eachEngine runs the test on the VM and on the evaluator.
func eachEngine(t *testing.T, test func(t *testing.T, run func(Options) engineRun)) {
	t.Helper()
	unsetenv(t, "AILANG_SEED")
	file := writeProgram(t, "determinism.ail", determinismProgram)
	for _, engine := range []struct {
		name string
		opts Options
	}{
		{"vm", Options{BytecodeMode: true, StrictBytecode: true}},
		{"evaluator", Options{Evaluator: true}},
	} {
		t.Run(engine.name, func(t *testing.T) {
			test(t, func(o Options) engineRun {
				o.Filename, o.Caps, o.ArgsJSON, o.Quiet = file, "IO,Rand,Clock", "null", true
				o.BytecodeMode, o.StrictBytecode, o.Evaluator = engine.opts.BytecodeMode, engine.opts.StrictBytecode, engine.opts.Evaluator
				r := runWithDefault(t, true, o)
				if r.code != 0 {
					t.Fatalf("%s: %+v", o.Entry, r)
				}
				return r
			})
		})
	}
}

// --seed used to print a line and change nothing.
func TestSeedOptionMakesDrawsRepeatable(t *testing.T) {
	eachEngine(t, func(t *testing.T, run func(Options) engineRun) {
		for _, entry := range []string{"draws", "seeded"} {
			first := run(Options{Entry: entry, Seed: 7}).out
			if again := run(Options{Entry: entry, Seed: 7}).out; again != first {
				t.Errorf("%s: seed 7 gave %q, then %q", entry, first, again)
			}
			if other := run(Options{Entry: entry, Seed: 8}).out; other == first {
				t.Errorf("%s: seeds 7 and 8 both gave %q", entry, first)
			}
			zero := run(Options{Entry: entry, SeedSet: true}).out
			if again := run(Options{Entry: entry, SeedSet: true}).out; again != zero {
				t.Errorf("%s: seed 0 gave %q, then %q", entry, zero, again)
			}
		}
		if a, b := run(Options{Entry: "draws"}).out, run(Options{Entry: "draws"}).out; a == b {
			t.Errorf("two runs without a seed both gave %q", a)
		}
	})
}

// --seed beats AILANG_SEED, the way flags beat the environment elsewhere.
func TestSeedOptionBeatsEnvironment(t *testing.T) {
	eachEngine(t, func(t *testing.T, run func(Options) engineRun) {
		want := run(Options{Entry: "seeded", Seed: 7}).out
		t.Setenv("AILANG_SEED", "99")
		if got := run(Options{Entry: "seeded", Seed: 7}).out; got != want {
			t.Errorf("with AILANG_SEED=99, --seed 7 gave %q, want %q", got, want)
		}
	})
}

// --virtual-time used to print a line and change nothing.
func TestVirtualTimeOption(t *testing.T) {
	eachEngine(t, func(t *testing.T, run func(Options) engineRun) {
		got := strings.Fields(run(Options{Entry: "times", VirtualTime: true}).out)
		if len(got) < 2 || got[0] != "0" || got[1] != "3000" {
			t.Errorf("now, sleep three seconds, now = %v, want 0 and 3000", got)
		}
		// The two flags are separate: a seed does not stop the clock.
		if out := run(Options{Entry: "realTime", Seed: 7}).out; !strings.HasPrefix(out, "true") {
			t.Errorf("--seed alone: real time = %q, want true", out)
		}
	})
}

// Each --batch input starts from the same seed and the same virtual instant,
// so its output does not depend on its place in the list.
func TestBatchItemsAreIndependentlyDeterministic(t *testing.T) {
	eachEngine(t, func(t *testing.T, run func(Options) engineRun) {
		for entry, o := range map[string]Options{
			"draws": {Seed: 7},
			"times": {VirtualTime: true},
		} {
			o.Entry = entry
			one := run(o).out
			o.Batch, o.ProgramArgs = true, []string{"a", "b"}
			if got := run(o).out; got != one+one {
				t.Errorf("%s: batch of two = %q, want %q twice", entry, got, one)
			}
		}
	})
}
