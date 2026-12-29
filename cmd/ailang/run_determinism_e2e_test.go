package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The flags reach the run, and --seed 0 is a seed rather than "no seed".
func TestRunSeedAndVirtualTimeFlags(t *testing.T) {
	bin := buildAilang(t)
	file := filepath.Join(t.TempDir(), "repeatable.ail")
	if err := os.WriteFile(file, []byte(`module repeatable
import std/io (println)
import std/clock (now, sleep)
import std/rand (randInt)

export func main() -> () ! {IO, Rand, Clock} {
  println(show(randInt(0, 1000000000)));
  sleep(3000);
  println(show(now()))
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(seed string) string {
		t.Helper()
		out, errOut, code := runAilangBin(t, bin, "run", "--caps", "IO,Rand,Clock", "--seed", seed, "--virtual-time", file)
		if code != 0 {
			t.Fatalf("--seed %s: exit %d\n%s%s", seed, code, out, errOut)
		}
		return out
	}
	zero := run("0")
	if again := run("0"); again != zero {
		t.Errorf("--seed 0 --virtual-time gave %q, then %q", zero, again)
	}
	if other := run("7"); other == zero {
		t.Errorf("--seed 0 and --seed 7 both gave %q", zero)
	}
}
