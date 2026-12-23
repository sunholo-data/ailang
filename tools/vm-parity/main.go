// Command vm-parity runs every example and every program in tests/vm_corpus on
// both engines, the evaluator and the bytecode VM, and fails when they differ
// in output, exit code or error text (M-VM-DEFAULT, Phase 1).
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
//	go run ./tools/vm-parity --bin bin/ailang --write    # rewrite the exceptions; review the diff
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
}

func (e Exception) empty() bool {
	return e.Skip == "" && e.NotRun == "" && e.Evaluator == "" && len(e.Crosses) == 0
}

// Run is one program on one engine.
type Run struct {
	Exit           int
	Stdout, Stderr string
	TimedOut       bool
}

func main() {
	bin := flag.String("bin", "bin/ailang", "ailang binary to test")
	write := flag.Bool("write", false, "rewrite "+exceptionsFile+" from this run")
	parallel := flag.Int("parallel", 6, "programs at once")
	timeout := flag.Duration("timeout", 60*time.Second, "limit for one run")
	only := flag.String("only", "", "only programs whose path contains this text")
	flag.Parse()
	if err := gate(*bin, *only, *parallel, *timeout, *write); err != nil {
		fmt.Fprintln(os.Stderr, "vm-parity:", err)
		os.Exit(1)
	}
}

func gate(bin, only string, parallel int, timeout time.Duration, write bool) error {
	bin, err := filepath.Abs(bin)
	if err != nil {
		return err
	}
	known := map[string]Exception{}
	data, err := os.ReadFile(exceptionsFile)
	if err != nil && !write {
		return err
	}
	if err == nil {
		if err := json.Unmarshal(data, &known); err != nil {
			return fmt.Errorf("%s: %w", exceptionsFile, err)
		}
	}
	files, err := programs(only)
	if err != nil {
		return err
	}

	found := make([]Exception, len(files))
	problems := make([][]string, len(files))
	var wg sync.WaitGroup
	slots := make(chan struct{}, parallel)
	for i, file := range files {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			if skip := known[file].Skip; skip != "" {
				found[i] = Exception{Skip: skip}
				return
			}
			found[i], problems[i] = compareFile(bin, file, timeout)
		}()
	}
	wg.Wait()

	onVM, failed := 0, 0
	for i, file := range files {
		if !write {
			problems[i] = append(problems[i], departures(known[file], found[i])...)
		}
		if found[i].empty() {
			onVM++
		}
		if len(problems[i]) > 0 {
			failed++
			fmt.Printf("FAIL %s\n  %s\n", file, strings.Join(problems[i], "\n  "))
		}
	}
	if only == "" {
		have := map[string]bool{}
		for _, f := range files {
			have[f] = true
		}
		for f := range known {
			if !have[f] && !write {
				failed++
				fmt.Printf("FAIL %s\n  listed in %s but there is no such program\n", f, exceptionsFile)
			}
		}
	}
	if write {
		if only != "" {
			return fmt.Errorf("--write needs every program; drop --only")
		}
		if err := writeExceptions(files, found); err != nil {
			return err
		}
	}
	fmt.Printf("vm-parity: %d programs, %d wholly on the VM, %d with a listed exception, %d failed\n", len(files), onVM, len(files)-onVM, failed)
	if failed > 0 {
		return fmt.Errorf("%d program(s) failed. If a program had to leave the VM, run `make vm-parity-update` and explain it in the change", failed)
	}
	return nil
}

func programs(only string) ([]string, error) {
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

func writeExceptions(files []string, found []Exception) error {
	out := map[string]Exception{}
	for i, f := range files {
		if !found[i].empty() {
			out[f] = found[i]
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return err
	}
	return os.WriteFile(exceptionsFile, buf.Bytes(), 0o644) // #nosec G306 -- a tracked source file
}

// compareFile runs file on both engines. It returns how the VM run departed
// from "wholly on the VM" and every difference between the two.
func compareFile(bin, file string, timeout time.Duration) (Exception, []string) {
	src, err := os.ReadFile(file) // #nosec G304 -- a repository file from programs()
	if err != nil {
		return Exception{}, []string{err.Error()}
	}
	entry := entryOf(string(src))
	onEval := runOn(bin, file, entry, "--evaluator", timeout)
	onVM := runOn(bin, file, entry, "--bytecode", timeout)
	return observe(onVM.Stderr, entry), differences(onEval, onVM)
}

var (
	entryLine  = regexp.MustCompile(`(?m)^export func (\w+)\(\)`)
	crossLine  = regexp.MustCompile(`^    (\S+)(?: at \S+)?: (.+)$`)
	moreLine   = regexp.MustCompile(`^    \.\.\. and (\d+) more$`)
	fellBack   = regexp.MustCompile(`bytecode path unavailable \((.*)\); falling back to evaluator`)
	sourceLine = regexp.MustCompile(`(\.ail):\d+(:\d+)?`)
	vmPosition = regexp.MustCompile(`^ \(in \S+ at (\S+:\d+|line \d+)\)$|^ \(in \S+\)$`)
	// CACHE_INVALID comes from runs that share a compile cache, not from the program.
	statusLines = regexp.MustCompile(`^(→ |✓ Running |vm: \S+ stopped at ip |CACHE_INVALID )`)
)

func entryOf(src string) string {
	if strings.Contains(src, "export func main(") {
		return "main"
	}
	if m := entryLine.FindStringSubmatch(src); m != nil {
		return m[1]
	}
	return "main"
}

// observe reads from the VM run's own messages which engine ran what.
func observe(stderr, entry string) Exception {
	if m := fellBack.FindStringSubmatch(stderr); m != nil {
		return Exception{Evaluator: sourceLine.ReplaceAllString(m[1], "$1")}
	}
	if !strings.Contains(stderr, " via bytecode VM") {
		return Exception{NotRun: firstError(stderr)}
	}
	var e Exception
	for _, line := range strings.Split(stderr, "\n") {
		name, why := "", ""
		if m := moreLine.FindStringSubmatch(line); m != nil {
			name, why = "...", m[1]+" more"
		} else if m := crossLine.FindStringSubmatch(line); m != nil {
			name, why = m[1], sourceLine.ReplaceAllString(m[2], "$1")
		} else {
			continue
		}
		if name == entry || strings.HasSuffix(name, "."+entry) {
			return Exception{Evaluator: why}
		}
		if e.Crosses == nil {
			e.Crosses = map[string]string{}
		}
		e.Crosses[name] = why
	}
	return e
}

func firstError(stderr string) string {
	for _, line := range strings.Split(stderr, "\n") {
		if strings.Contains(line, "rror") || strings.Contains(line, "requires capability") {
			return sourceLine.ReplaceAllString(strings.TrimSpace(line), "$1")
		}
	}
	return "it never started and gave no error"
}

// departures compares what a program did with what the list allows.
func departures(want, got Exception) []string {
	var out []string
	one := func(what, want, got string) {
		switch {
		case want == got:
		case want == "":
			out = append(out, fmt.Sprintf("%s: %s", what, got))
		case got == "":
			out = append(out, fmt.Sprintf("no longer true, remove it from the list: %s: %s", what, want))
		default:
			out = append(out, fmt.Sprintf("%s changed\n    listed: %s\n    now:    %s", what, want, got))
		}
	}
	one("both engines refused it before it started", want.NotRun, got.NotRun)
	one("the whole program ran on the evaluator", want.Evaluator, got.Evaluator)
	names := map[string]bool{}
	for n := range want.Crosses {
		names[n] = true
	}
	for n := range got.Crosses {
		names[n] = true
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	for _, n := range sorted {
		one(n+" ran on the evaluator", want.Crosses[n], got.Crosses[n])
	}
	return out
}

// differences lists how the VM run differs from the evaluator's. The VM may add
// a position to the end of an error line; anything else is a difference.
func differences(onEval, onVM Run) []string {
	var out []string
	if onEval.TimedOut || onVM.TimedOut {
		return []string{fmt.Sprintf("timed out (evaluator: %v, VM: %v), so nothing was compared", onEval.TimedOut, onVM.TimedOut)}
	}
	if onEval.Exit != onVM.Exit {
		out = append(out, fmt.Sprintf("exit code: evaluator %d, VM %d", onEval.Exit, onVM.Exit))
	}
	if onEval.Stdout != onVM.Stdout {
		out = append(out, "output differs at "+firstDifference(onEval.Stdout, onVM.Stdout))
	}
	e, v := programLines(onEval.Stderr), programLines(onVM.Stderr)
	for i := 0; i < len(e) || i < len(v); i++ {
		a, b := lineAt(e, i), lineAt(v, i)
		if a == b || strings.HasPrefix(b, a) && a != "" && vmPosition.MatchString(b[len(a):]) {
			continue
		}
		out = append(out, fmt.Sprintf("error text\n    evaluator: %s\n    VM:        %s", a, b))
		break
	}
	return out
}

// programLines drops the status lines `run --verbose` prints about the engine.
func programLines(stderr string) []string {
	var out []string
	warning := false
	for _, line := range strings.Split(stderr, "\n") {
		if strings.Contains(line, "evaluator-only function(s) reachable from") {
			warning = true
			continue
		}
		if warning && (crossLine.MatchString(line) || moreLine.MatchString(line)) {
			continue
		}
		warning = false
		if line == "" || statusLines.MatchString(line) || fellBack.MatchString(line) {
			continue
		}
		out = append(out, line)
	}
	return out
}

func lineAt(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return ""
}

func firstDifference(a, b string) string {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := 0; i < len(x) || i < len(y); i++ {
		if lineAt(x, i) != lineAt(y, i) || i >= len(x) || i >= len(y) {
			return fmt.Sprintf("line %d\n    evaluator: %.200s\n    VM:        %.200s", i+1, lineAt(x, i), lineAt(y, i))
		}
	}
	return "no line"
}

// grantedCaps leaves out Net and Stream on purpose. AI is answered by --ai-stub,
// which makes no request.
const grantedCaps = "AI,IO,FS,Clock,Rand,Env,Debug,Process,SharedMem,SharedIndex,Trace"

func runOn(bin, file, entry, engine string, timeout time.Duration) Run {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	// #nosec G204 -- the binary under test and repository files
	cmd := exec.CommandContext(ctx, bin, "run", engine, "--verbose", "--relax-modules", "--ai-stub", "--caps", grantedCaps, "--entry", entry, file)
	cmd.Env = withoutCredentials(os.Environ())
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil { // it never started
		return Run{Exit: -1, Stderr: fmt.Sprint(err)}
	}
	return Run{Stdout: stdout.String(), Stderr: stderr.String(), TimedOut: ctx.Err() != nil, Exit: cmd.ProcessState.ExitCode()}
}

// withoutCredentials drops API keys and tokens, so that no program can spend money.
func withoutCredentials(env []string) []string {
	kept := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if !strings.Contains(name, "API_KEY") && !strings.Contains(name, "TOKEN") {
			kept = append(kept, kv)
		}
	}
	return kept
}
