package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestPlanKeepsEveryTestOnce(t *testing.T) {
	p := &testPkg{path: "p", tests: []string{"TestA", "TestB", "TestC", "TestD", "TestE"}}
	for n := 1; n <= 7; n++ {
		var got []string
		shards := plan(p, n, map[string]float64{"p.TestB": 9})
		for _, s := range shards {
			if len(s.tests) == 0 {
				t.Errorf("n=%d: empty shard", n)
			}
			got = append(got, s.tests...)
		}
		sort.Strings(got)
		if strings.Join(got, " ") != strings.Join(p.tests, " ") {
			t.Errorf("n=%d: planned %v", n, got)
		}
	}
}

func TestPlanBalancesByDuration(t *testing.T) {
	p := &testPkg{path: "p", tests: []string{"TestSmall1", "TestBig", "TestSmall2", "TestSmall3"}}
	shards := plan(p, 2, map[string]float64{"p.TestBig": 30, "p.TestSmall1": 10, "p.TestSmall2": 10, "p.TestSmall3": 10})
	if len(shards) != 2 || shards[0].cost != 30 || shards[1].cost != 30 {
		t.Errorf("uneven split: %+v", shards)
	}
}

func TestVerdict(t *testing.T) {
	s := shard{tests: []string{"TestA", "TestB"}}
	const a, b = "--- PASS: TestA (0.10s)\n", "--- SKIP: TestB (0.00s)\n"
	for _, c := range []struct {
		name, out string
		err       error
		want      string
	}{
		{"passed", a + b, nil, ""},
		{"output before the result", a + "no newline--- PASS: TestB (0.00s)\n", nil, ""},
		{"a test that never ran", a, nil, "TestB: no result"},
		{"a subtest is not the test", a + "    --- PASS: TestB/sub (0.00s)\n", nil, "TestB: no result"},
		{"failed", a + "--- FAIL: TestB (0.00s)\n", errors.New("exit"), "TestB: failed"},
		{"all passed but the binary did not", a + b, errors.New("exit status 3"), "exit status 3"},
	} {
		if got := strings.Join(verdict(s, parseResults(c.out), c.err), "; "); (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// The whole program over a throwaway module: a green run, a failing test, and
// a test that ends the process early and so hides the ones after it.
func TestRunEndToEnd(t *testing.T) {
	for _, c := range []struct {
		name, body, want string
		code             int
	}{
		{"green", "", "4 tests, 3 passed, 1 skipped, 0 failed, 0 without a result", 0},
		{"failure", `t.Fatal("planted")`, "TestB: failed", 1},
		{"early exit", `os.Exit(0)`, "TestB: no result", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, text string) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write("go.mod", "module planted\n\ngo 1.21\n")
			write("p_test.go", `package planted

import ("os"; "testing")

var _ = os.Exit

func TestA(t *testing.T) {}
func TestB(t *testing.T) { `+c.body+` }
func TestC(t *testing.T) { t.Skip() }
func FuzzD(f *testing.F) { f.Add(1); f.Fuzz(func(*testing.T, int) {}) }
func BenchmarkE(b *testing.B) {}
`)
			t.Chdir(dir)
			t.Setenv("GOWORK", "off")
			timings := filepath.Join(dir, "cache", "timings.json")
			var out, errOut bytes.Buffer
			if code := run([]string{"-p", "2", "-timings", timings, "."}, &out, &errOut); code != c.code {
				t.Errorf("exit %d, want %d", code, c.code)
			}
			if !strings.Contains(out.String(), c.want) {
				t.Errorf("want %q in:\n%s%s", c.want, out.String(), errOut.String())
			}
			if known := loadTimings(timings); len(known) == 0 {
				t.Error("no durations saved")
			}
		})
	}
}

func TestShardEnv(t *testing.T) {
	for _, c := range []struct {
		env         []string
		cpus, procs int
		want        string
	}{
		{[]string{"A=1"}, 8, 4, "A=1 GOMAXPROCS=2"},
		{[]string{"A=1"}, 2, 4, "A=1 GOMAXPROCS=1"},
		{[]string{"GOMAXPROCS=8"}, 8, 4, "GOMAXPROCS=8"},
	} {
		if got := strings.Join(shardEnv(c.env, c.cpus, c.procs), " "); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{{}, {"-p", "0", "./x"}, {"-timings", "", "./does-not-exist"}} {
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}
