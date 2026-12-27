// Command shardtest runs the tests of slow packages split across processes.
//
// The tests of cmd/ailang, internal/pipeline and internal/runner change the
// process environment and working directory, so they cannot use t.Parallel and
// `go test` runs each package on about one core. Separate processes do not
// share that state. shardtest builds each test binary once, splits its tests
// into shards and runs several shards at a time.
//
// Every test still runs: shardtest fails when a test the binary lists does not
// report a result, so a bad split cannot pass by running less.
//
// Shards are balanced by the durations of the previous run, kept in the user
// cache directory. A missing or stale file only makes the split less even.
//
// It is a Go program, not an AILANG one, because it tests the AILANG toolchain
// and must work when that toolchain is broken.
//
// Each shard gets its share of the cores as GOMAXPROCS, unless that is already
// set. Left at the default, every process (and every ailang it starts) uses all
// cores, and the shards slow each other down: on 8 cores, 4 shards of
// internal/runner took 118 s, and 52 s with GOMAXPROCS=2 (2026-12-27).
//
// Exit codes: 0 all passed, 1 a test failed or did not report, 2 usage, build
// or listing error.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type testPkg struct {
	path, dir, bin string
	tests          []string
}

type shard struct {
	pkg   *testPkg
	tests []string
	cost  float64
}

type result struct {
	status  string // PASS, FAIL or SKIP
	seconds float64
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("shardtest", flag.ContinueOnError)
	fs.SetOutput(stderr)
	procs := fs.Int("p", max(1, runtime.NumCPU()/2), "shards to run at the same time")
	split := fs.Int("shards", 0, "shards per package (default: the value of -p)")
	timeout := fs.Duration("timeout", 20*time.Minute, "time limit of one shard (as in build.yml; a busy laptop needs it)")
	timings := fs.String("timings", defaultTimings(), "file of test durations used to balance shards")
	slowest := fs.Int("slowest", 10, "how many of the slowest tests to list")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 || *procs < 1 || *split < 0 || *timeout <= 0 {
		fmt.Fprintln(stderr, "usage: shardtest [flags] package...")
		return 2
	}
	if *split == 0 {
		*split = *procs
	}
	tmp, err := os.MkdirTemp("", "shardtest-")
	if err != nil {
		fmt.Fprintln(stderr, "shardtest:", err)
		return 2
	}
	defer os.RemoveAll(tmp)
	pkgs, err := build(fs.Args(), tmp)
	if err != nil {
		fmt.Fprintln(stderr, "shardtest:", err)
		return 2
	}

	known := loadTimings(*timings)
	var shards []shard
	for _, p := range pkgs {
		shards = append(shards, plan(p, *split, known)...)
	}
	// Longest first, so that a long shard does not start last.
	sort.SliceStable(shards, func(i, j int) bool { return shards[i].cost > shards[j].cost })

	env := shardEnv(os.Environ(), runtime.NumCPU(), *procs)
	start := time.Now()
	all := map[string]result{}
	bad := 0
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, *procs)
	for _, s := range shards {
		slots <- struct{}{}
		wg.Add(1)
		go func(s shard) {
			defer wg.Done()
			defer func() { <-slots }()
			out, err := runShard(s, *timeout, env)
			got := parseResults(out)
			problems := verdict(s, got, err)
			mu.Lock()
			defer mu.Unlock()
			for name, r := range got {
				all[s.pkg.path+"."+name] = r
			}
			if len(problems) > 0 {
				bad++
				fmt.Fprintf(stdout, "%s\nFAIL\t%s (shard of %d tests)\n", out, s.pkg.path, len(s.tests))
				for _, p := range problems {
					fmt.Fprintf(stdout, "\t%s\n", p)
				}
			}
		}(s)
	}
	wg.Wait()

	report(stdout, pkgs, all, *slowest)
	fmt.Fprintf(stdout, "%d shards, %d at a time, %.0fs\n", len(shards), *procs, time.Since(start).Seconds())
	if err := saveTimings(*timings, known, all); err != nil {
		fmt.Fprintln(stderr, "shardtest: durations not saved:", err)
	}
	if bad > 0 {
		fmt.Fprintf(stdout, "FAIL: %d shard(s) failed\n", bad)
		return 1
	}
	return 0
}

// build compiles the test binary of every package the patterns name and lists
// its tests.
func build(patterns []string, tmp string) ([]*testPkg, error) {
	out, err := output("", "go", append([]string{"list", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}\t{{.Dir}}{{end}}"}, patterns...)...)
	if err != nil {
		return nil, err
	}
	var pkgs []*testPkg
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		path, dir, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok {
			continue
		}
		p := &testPkg{path: path, dir: dir, bin: filepath.Join(tmp, strconv.Itoa(len(pkgs))+".test.exe")}
		if _, err := output("", "go", "test", "-c", "-o", p.bin, path); err != nil {
			return nil, err
		}
		list, err := output(dir, p.bin, "-test.list", ".")
		if err != nil {
			return nil, err
		}
		if p.tests = testNames(list); len(p.tests) > 0 {
			pkgs = append(pkgs, p)
		}
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("no tests in %s", strings.Join(patterns, " "))
	}
	return pkgs, nil
}

func output(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w\n%s%s", filepath.Base(name), strings.Join(args, " "), err, out, stderr.String())
	}
	return string(out), nil
}

// testNames keeps what `go test` runs by default: tests, examples and the seed
// corpus of fuzz targets, not benchmarks.
func testNames(list string) []string {
	var names []string
	for _, line := range strings.Split(list, "\n") {
		line = strings.TrimSpace(line)
		for _, prefix := range []string{"Test", "Example", "Fuzz"} {
			if strings.HasPrefix(line, prefix) {
				names = append(names, line)
				break
			}
		}
	}
	return names
}

// plan splits a package into at most n shards, giving the longest remaining
// test to the shard with the least work. A test with no known duration counts
// as the package's mean.
func plan(p *testPkg, n int, known map[string]float64) []shard {
	sum, count := 0.0, 0
	for _, t := range p.tests {
		if d, ok := known[p.path+"."+t]; ok {
			sum += d
			count++
		}
	}
	mean := 1.0
	if count > 0 {
		mean = sum / float64(count)
	}
	cost := func(t string) float64 {
		if d, ok := known[p.path+"."+t]; ok {
			return d
		}
		return mean
	}
	tests := append([]string(nil), p.tests...)
	sort.SliceStable(tests, func(i, j int) bool { return cost(tests[i]) > cost(tests[j]) })
	shards := make([]shard, min(n, len(tests)))
	for _, t := range tests {
		least := 0
		for i := range shards {
			if shards[i].cost < shards[least].cost ||
				shards[i].cost == shards[least].cost && len(shards[i].tests) < len(shards[least].tests) {
				least = i
			}
		}
		shards[least].pkg = p
		shards[least].tests = append(shards[least].tests, t)
		shards[least].cost += cost(t)
	}
	return shards
}

// shardEnv adds each shard's share of the cores, unless the caller chose one.
func shardEnv(env []string, cpus, procs int) []string {
	for _, kv := range env {
		if strings.HasPrefix(kv, "GOMAXPROCS=") {
			return env
		}
	}
	return append(env, fmt.Sprintf("GOMAXPROCS=%d", max(1, cpus/procs)))
}

func runShard(s shard, timeout time.Duration, env []string) (string, error) {
	// The test binary enforces the limit itself and prints its goroutines; the
	// context is for a binary that cannot.
	ctx, cancel := context.WithTimeout(context.Background(), timeout+time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.pkg.bin, "-test.v", "-test.timeout", timeout.String(),
		"-test.run", "^("+strings.Join(s.tests, "|")+")$")
	cmd.Dir = s.pkg.dir
	cmd.Env = env
	cmd.WaitDelay = 10 * time.Second
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// A result can follow output that a test printed without a newline.
var resultLine = regexp.MustCompile(`--- (PASS|FAIL|SKIP): ([^\s/]+) \(([0-9.]+)s\)`)

func parseResults(out string) map[string]result {
	got := map[string]result{}
	for _, m := range resultLine.FindAllStringSubmatch(out, -1) {
		sec, _ := strconv.ParseFloat(m[3], 64)
		got[m[2]] = result{m[1], sec}
	}
	return got
}

// verdict lists what is wrong with a shard; none means it passed.
func verdict(s shard, got map[string]result, err error) []string {
	var problems []string
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			problems = append(problems, "test binary: "+err.Error())
		}
	}
	for _, t := range s.tests {
		switch r, ok := got[t]; {
		case !ok:
			problems = append(problems, t+": no result")
		case r.status == "FAIL":
			problems = append(problems, t+": failed")
		}
	}
	if err != nil && len(problems) == 0 {
		problems = append(problems, "test binary: "+err.Error())
	}
	return problems
}

func report(w io.Writer, pkgs []*testPkg, all map[string]result, slowest int) {
	var names []string
	for _, p := range pkgs {
		count, sum := map[string]int{}, 0.0
		for _, t := range p.tests {
			if r, ok := all[p.path+"."+t]; ok {
				count[r.status]++
				sum += r.seconds
				names = append(names, p.path+"."+t)
			}
		}
		fmt.Fprintf(w, "%s: %d tests, %d passed, %d skipped, %d failed, %d without a result, %.0fs of test time\n", p.path,
			len(p.tests), count["PASS"], count["SKIP"], count["FAIL"],
			len(p.tests)-count["PASS"]-count["SKIP"]-count["FAIL"], sum)
	}
	sort.SliceStable(names, func(i, j int) bool { return all[names[i]].seconds > all[names[j]].seconds })
	if n := min(max(slowest, 0), len(names)); n > 0 {
		fmt.Fprintln(w, "slowest tests:")
		for _, name := range names[:n] {
			fmt.Fprintf(w, "  %6.1fs %s\n", all[name].seconds, name)
		}
	}
}

func defaultTimings() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "ailang-shardtest", "timings.json")
}

func loadTimings(file string) map[string]float64 {
	known := map[string]float64{}
	if data, err := os.ReadFile(file); err == nil {
		if json.Unmarshal(data, &known) != nil {
			return map[string]float64{}
		}
	}
	return known
}

func saveTimings(file string, known map[string]float64, all map[string]result) error {
	if file == "" {
		return nil
	}
	for name, r := range all {
		if r.status == "PASS" {
			known[name] = r.seconds
		}
	}
	data, err := json.MarshalIndent(known, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o644)
}
