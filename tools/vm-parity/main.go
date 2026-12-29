// Command vm-parity runs every example and every program in tests/vm_corpus on
// both engines, the evaluator and the bytecode VM, and fails when they differ
// (M-VM-DEFAULT, Phase 1; M-VM-SINGLE-ENGINE, Phase 0). For each program it compares:
//
//   - output, exit code and error text, with almost everything granted
//   - the trace, with exactly the capabilities and the recursion depth it needs
//   - the trace with contracts checked, if the program has any
//   - the refusal when one needed capability is taken away
//   - the refusal when the budget of one effect is one too small, with values hidden
//   - the refusal when the recursion limit is one too small
//   - the deep trace, which has every function call
//   - the first two with the saved results in tests/vm_corpus/results.json
//
// It also fails when a program, or one function of it, leaves the VM: such a
// run would compare the evaluator with itself. Programs known to do that are
// listed with the reason in tests/vm_corpus/exceptions.json. Any other program
// must run on the VM from start to end, and an exception that no longer holds
// must be removed.
//
// No network and no keys: Net and Stream are never granted, AI is a stub, and API keys
// are taken out of the environment.
//
//	go run ./tools/vm-parity --bin bin/ailang            # the gate
//	go run ./tools/vm-parity --bin bin/ailang --write    # rewrite both files; review the diff
//	go run ./tools/vm-parity --bin bin/ailang --tests    # `ailang test`, on every file with tests
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const exceptionsFile = "tests/vm_corpus/exceptions.json"

// Exception says how a program may depart from "runs wholly on the VM".
type Exception struct {
	// Skip is why the outputs cannot be compared, such as a random UUID.
	Skip string `json:"skip,omitempty"`
	// NotRun is set for a program both engines refuse before it starts, for
	// example because it needs the network. It holds the refusal.
	NotRun string `json:"not_run,omitempty"`
	// Evaluator is why the whole program runs on the evaluator.
	Evaluator string `json:"evaluator,omitempty"`
	// Crosses maps each function that runs on the evaluator to the cause.
	Crosses map[string]string `json:"crosses,omitempty"`
	// Differs maps a check to a known difference between the engines. --write
	// never adds one: a person has to write down why.
	Differs map[string]Difference `json:"differs,omitempty"`
}

// Difference is a known difference. Any other one still fails the gate.
type Difference struct {
	Why  string `json:"why"`
	What string `json:"what"`
}

func (e Exception) empty() bool {
	return e.Skip == "" && e.NotRun == "" && e.Evaluator == "" && len(e.Crosses) == 0 && len(e.Differs) == 0
}

// program is one file and everything the gate found out about it.
type program struct {
	file     string
	known    Exception
	saved    *Result
	found    Exception
	result   Result
	checks   int
	calls    int // function events in its deep trace
	problems []string
}

func (p *program) fail(check string, problems []string) {
	for _, s := range problems {
		if check != "" {
			s = check + ": " + s
		}
		p.problems = append(p.problems, s)
	}
}

func main() {
	bin := flag.String("bin", "bin/ailang", "ailang binary to test")
	write := flag.Bool("write", false, "rewrite "+exceptionsFile+" and "+resultsFile+" from this run")
	parallel := flag.Int("parallel", min(max(6, runtime.NumCPU()), 12), "runs at once")
	timeout := flag.Duration("timeout", 0, "limit for one run (default 1m, or 3m with --tests)")
	only := flag.String("only", "", "only programs whose path contains this text")
	tests := flag.Bool("tests", false, "compare the reports of ailang test on every file with tests instead")
	flag.Parse()
	if *timeout == 0 {
		*timeout = defaultTimeout(*tests)
	}
	run := func() error { return gate(*bin, *only, *parallel, *timeout, *write) }
	if *tests {
		run = func() error { return gateTests(*bin, *only, *parallel, *timeout) }
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "vm-parity:", err)
		os.Exit(1)
	}
}

// defaultTimeout only has to end a run that hangs. With --tests one run is a whole
// file of properties: hof_types.ail takes 16 s on the evaluator on a Mac and went
// over a minute on busy CI runners.
func defaultTimeout(tests bool) time.Duration {
	if tests {
		return 3 * time.Minute
	}
	return time.Minute
}

func gate(bin, only string, parallel int, timeout time.Duration, write bool) error {
	if write && only != "" {
		return fmt.Errorf("--write needs every program; drop --only")
	}
	bin, err := filepath.Abs(bin)
	if err != nil {
		return err
	}
	known, saved := map[string]Exception{}, map[string]Result{}
	if err := readJSON(exceptionsFile, &known); err != nil {
		return err
	}
	if err := readJSON(resultsFile, &saved); err != nil && !(write && os.IsNotExist(err)) {
		return err
	}
	files, err := programFiles(only)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "vm-parity-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	r := newRunner(bin, parallel, timeout)
	programs := make([]*program, len(files))
	var wg sync.WaitGroup
	for i, file := range files {
		p := &program{file: file, known: known[file]}
		if res, ok := saved[file]; ok {
			p.saved = &res
		}
		programs[i] = p
		wg.Add(1)
		go func() {
			defer wg.Done()
			if p.known.Skip != "" {
				p.found = Exception{Skip: p.known.Skip}
				return
			}
			r.compare(p, filepath.Join(dir, fmt.Sprint(i)), write)
		}()
	}
	wg.Wait()
	return report(programs, known, saved, only, write)
}

func report(programs []*program, known map[string]Exception, saved map[string]Result, only string, write bool) error {
	onVM, checks, calls, failed := 0, 0, 0, 0
	have := map[string]bool{}
	exceptions, results := map[string]Exception{}, map[string]Result{}
	for _, p := range programs {
		have[p.file] = true
		if !write {
			p.fail("", departures(p.known, p.found))
		}
		if p.found.empty() {
			onVM++
		} else {
			exceptions[p.file] = p.found
		}
		if p.found.Skip == "" {
			results[p.file] = p.result
		}
		checks += p.checks
		calls += p.calls
		if len(p.problems) > 0 {
			failed++
			fmt.Printf("FAIL %s\n  %s\n", p.file, strings.Join(p.problems, "\n  "))
		}
	}
	if only == "" && !write {
		for f := range known {
			if !have[f] {
				failed++
				fmt.Printf("FAIL %s\n  listed in %s but there is no such program\n", f, exceptionsFile)
			}
		}
		for f := range saved {
			if !have[f] {
				failed++
				fmt.Printf("FAIL %s\n  saved in %s but there is no such program\n", f, resultsFile)
			}
		}
	}
	if write {
		if err := writeJSON(exceptionsFile, "  ", exceptions); err != nil {
			return err
		}
		if err := writeJSON(resultsFile, " ", results); err != nil {
			return err
		}
	}
	fmt.Printf("vm-parity: %d programs, %d wholly on the VM, %d with a listed exception, %d more checks, %d function events in deep traces, %d failed\n", len(programs), onVM, len(programs)-onVM, checks, calls, failed)
	if calls == 0 && only == "" {
		return fmt.Errorf("no deep trace has a function event, so none was compared")
	}
	if failed > 0 {
		return fmt.Errorf("%d program(s) failed. If the change is meant, run `make vm-parity-update` and explain it", failed)
	}
	return nil
}

func programFiles(only string) ([]string, error) {
	var files []string
	for _, pattern := range []string{"examples/runnable/*.ail", "tests/vm_corpus/*/*.ail"} {
		m, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		if len(m) == 0 {
			return nil, fmt.Errorf("no programs match %s; run from the repository root", pattern)
		}
		for _, f := range m {
			if f = filepath.ToSlash(f); strings.Contains(f, only) {
				files = append(files, f)
			}
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no program path contains %q", only)
	}
	sort.Strings(files)
	return files, nil
}

// compare runs every check of a program and records what it found in p.
func (r *runner) compare(p *program, dir string, write bool) {
	data, err := os.ReadFile(p.file)
	if err != nil {
		p.fail("", []string{err.Error()})
		return
	}
	src := string(data)
	entry := entryOf(src)
	base := setup{file: p.file, entry: entry, caps: grantedCaps}
	atOnce := leavesNothingBehind(declared(src, entry))
	onEval, onVM := r.both(base, atOnce)
	p.found = observe(onVM.Stderr, entry)
	p.found.Differs = p.known.Differs
	p.fail("", differences(onEval, onVM))
	p.result = outcome(onEval)
	if write {
		if again := r.run(base, evaluator); len(p.result.unlike(outcome(again))) > 0 {
			p.result.Stdout, p.result.Stderr, p.result.Varies = nil, nil, "the output changes from run to run"
		}
		if strings.Contains(src, `listDir("examples/`) {
			p.result.Stdout, p.result.Stderr, p.result.Varies = nil, nil, "it lists the examples, which changes with every new example"
		}
	}
	started := p.found.NotRun == "" && p.found.Evaluator == ""
	if started && write {
		if p.result.Needs, err = r.measure(p.file, entry, src, dir); err != nil {
			p.fail("", []string{err.Error()})
		}
	} else if p.saved != nil {
		p.result.Needs, p.result.Varies, p.result.Trace = p.saved.Needs, p.saved.Varies, p.saved.Trace
	}
	if !write {
		if p.saved == nil {
			p.fail("", []string{"no saved result; run `make vm-parity-update` and review the diff"})
			return
		}
		p.fail("saved result", p.saved.unlike(p.result))
	}
	if !started {
		return
	}
	checks, err := checksFor(p.file, entry, src, p.result.Needs, dir)
	if err != nil {
		p.fail("", []string{err.Error()})
		return
	}
	r.runChecks(p, checks, atOnce, write)
}

func (r *runner) runChecks(p *program, checks []check, atOnce, write bool) {
	p.checks = len(checks)
	runs := make([][2]Run, len(checks))
	var wg sync.WaitGroup
	for i, c := range checks {
		one := func() { runs[i][0], runs[i][1] = r.both(c.setup, atOnce) }
		if !atOnce {
			one()
			continue
		}
		wg.Add(1)
		go func() { defer wg.Done(); one() }()
	}
	wg.Wait()
	for i, c := range checks {
		onEval, onVM := runs[i][0], runs[i][1]
		if c.name == exactly {
			p.checkSavedTrace(savedTrace(onVM), func() Run { return r.run(c.setup, vm) }, write)
		}
		if c.name == deepTrace {
			p.calls = min(onEval.Trace.Calls, onVM.Trace.Calls)
		}
		problems := judge(c, onEval, onVM)
		if c.name == contracts && !onVM.TimedOut {
			// A clause that does not compile leaves its function to the evaluator.
			for n, why := range observe(onVM.Stderr, "").Crosses {
				if p.found.Crosses[n] == "" {
					problems = append(problems, n+" ran on the evaluator: "+why)
				}
			}
		}
		p.settle(c.name, problems)
	}
	for name := range p.known.Differs {
		if !slices.ContainsFunc(checks, func(c check) bool { return c.name == name }) {
			p.fail(name, []string{"a difference is listed, but there is no such check"})
		}
	}
}

// checkSavedTrace compares the trace with the saved one, or saves it.
func (p *program) checkSavedTrace(now string, again func() Run, write bool) {
	switch {
	case write && p.result.Varies == "" && now == savedTrace(again()):
		p.result.Trace = now
	case write || p.saved.Trace == "":
	case p.saved.Trace != now:
		p.fail("saved trace", []string{fmt.Sprintf("saved %s, now %s", p.saved.Trace, now)})
	}
}

// settle fails the check, unless exactly this difference is listed.
func (p *program) settle(name string, problems []string) {
	listed, ok := p.known.Differs[name]
	if !ok {
		p.fail(name, problems)
		return
	}
	got := portable(strings.Join(problems, "\n"))
	switch {
	case listed.Why == "":
		p.fail(name, []string{"the listed difference does not say why"})
	case got == "":
		p.fail(name, []string{"the engines agree now; remove the listed difference"})
	case got != listed.What:
		p.fail(name, []string{fmt.Sprintf("another difference than the listed one\n    listed: %s\n    now:    %s", listed.What, got)})
	}
}
