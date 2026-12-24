package runner

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/builtins"
)

const randModesProgram = `module randmodes
import std/io (println)
import std/list (mapE)
import std/rand (randInt, randFloat, randSeed)

func draw() -> int ! {Rand} = randInt(0, 1000000)
func seeded() -> int ! {Rand[mode=seeded]} = draw()
func crypto() -> bool ! {Rand[mode=crypto]} = draw() >= 0

func far(n: int) -> int ! {Rand} { let _ = @EVALUATOR_ONLY@; draw() }

export func cryptoOnly(n: int) -> () ! {IO, Rand[mode=crypto]} { println(show(crypto())); println(show(draw() >= 0)) }
export func moded(n: int) -> () ! {IO, Rand[mode=seeded]} {
  println(show([draw(), draw(), seeded()]));
  println(show(mapE(\x. randInt(0, x), [10, 100, 1000])));
  println(show(randFloat(0.0, 1.0)))
}
export func wide(n: int) -> () ! {IO, Rand[mode=seeded]} {
  println(show([randInt(0, 9223372036854775807), randInt(-9223372036854775807 - 1, 9223372036854775807), draw()]))
}
export func mixed(n: int) -> () ! {IO, Rand} {
  randSeed(n);
  println(show([draw(), far(1), draw(), far(2), draw()]))
}
`

// The first run of a file in a temporary folder prints this, a later one does not.
var modulePathWarning = regexp.MustCompile(`WARNING MOD010.*\n.*Auto-relaxed.*\n`)

// Both engines draw from one source per mode, so a seed gives one sequence on
// either engine, and also when one run uses both.
func TestRandSequenceIsTheSameOnBothEngines(t *testing.T) {
	file := writeProgram(t, "randmodes.ail", forceEvaluator(randModesProgram))
	for _, tc := range []struct {
		entry, seed, errOut string
		crosses             bool
	}{
		{entry: "cryptoOnly"},
		{entry: "moded", seed: "42"},
		{entry: "moded", errOut: "RAND_SEEDED_NO_SEED"},
		{entry: "wide", seed: "42"},
		{entry: "mixed", crosses: true},
	} {
		if tc.seed == "" {
			unsetenv(t, "AILANG_SEED")
		} else {
			t.Setenv("AILANG_SEED", tc.seed)
		}
		run := func(o Options) engineRun {
			builtins.SetRandSeed(5)
			o.Filename, o.Entry, o.Caps, o.ArgsJSON, o.Quiet = file, tc.entry, "IO,Rand", "9", true
			r := runWithDefault(t, true, o)
			r.errOut = modulePathWarning.ReplaceAllString(vmErrorPlace.ReplaceAllString(r.errOut, ""), "")
			o.EmitTrace = "jsonl"
			builtins.SetRandSeed(5)
			trace := traceNoise.ReplaceAllString(runWithDefault(t, true, o).out, "")
			if tc.entry == "cryptoOnly" { // the draws differ by design
				trace = regexp.MustCompile(`"result":"\d+"`).ReplaceAllString(trace, "")
			}
			r.out += trace
			return r
		}
		want := run(Options{Evaluator: true})
		if (want.code > 0) != (tc.errOut != "") || !strings.Contains(want.errOut, tc.errOut) {
			t.Fatalf("%s: evaluator: %+v", tc.entry, want)
		}
		vm := Options{BytecodeMode: true, StrictBytecode: !tc.crosses}
		if tc.crosses {
			vm.BytecodeMode = false // the default engine, which bridges
		}
		if got := run(vm); got != want {
			t.Errorf("%s, AILANG_SEED=%q differs\nVM:        %+v\nevaluator: %+v", tc.entry, tc.seed, got, want)
		}
	}
}

func writeProgram(t *testing.T, name, source string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(file, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// unsetenv removes name for this test and puts it back afterwards.
func unsetenv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

const drainProgram = `module drains
import std/io (println)
import std/cognition (sendMsg, subscribeMsg, drain)

export func main() -> () ! {IO, Msg, Cog} {
  subscribeMsg("m", \msg. { let r = sendMsg("log", "saw ${msg.payload}"); () });
  let r = sendMsg("m", "one");
  println(show([drain(0), drain(0)]))
}
`

// drain calls back into the program. The callback comes from subscribeMsg,
// which still needs the evaluator, so this runs on the default engine.
func TestDrainCallsBackOnTheDefaultEngine(t *testing.T) {
	p := effectProgram{name: "drains"}
	want := p.runSource(t, Options{Evaluator: true, Entry: "main", Caps: "IO,Msg,Cog"}, drainProgram)
	got := p.runSource(t, Options{Entry: "main", Caps: "IO,Msg,Cog"}, drainProgram)
	if got != want || want.out != "[1, 0]\n" {
		t.Errorf("default engine %+v, evaluator %+v", got, want)
	}
}
