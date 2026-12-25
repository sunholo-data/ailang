package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var (
	entryLine  = regexp.MustCompile(`(?m)^export func (\w+)\(\)`)
	crossLine  = regexp.MustCompile(`^    (\S+)(?: at \S+)?: (.+)$`)
	moreLine   = regexp.MustCompile(`^    \.\.\. and (\d+) more$`)
	fellBack   = regexp.MustCompile(`bytecode path unavailable \((.*)\); falling back to evaluator`)
	ofModule   = regexp.MustCompile(`\bmodule \S+`)
	sourceLine = regexp.MustCompile(`(\.ail):\d+(:\d+)?`)
	vmPosition = regexp.MustCompile(`^ \(in \S+ at (\S+:\d+|line \d+)\)$|^ \(in \S+\)$`)
	// CACHE_INVALID comes from runs that share a compile cache, not from the program.
	statusLines = regexp.MustCompile(`^(→ |✓ Running |CACHE_INVALID )`)
	// This one can follow output that did not end its line.
	stoppedAt = regexp.MustCompile(`vm: \S+ stopped at ip \d+, op \S+\n`)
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
	one("the traced program ran on the evaluator", want.TracedOnEvaluator, got.TracedOnEvaluator)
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
		why := []string{fmt.Sprintf("timed out (evaluator: %v, VM: %v), so nothing was compared", onEval.TimedOut, onVM.TimedOut)}
		for _, r := range []Run{onEval, onVM} {
			if r.TimedOut {
				_, stacks, _ := strings.Cut(r.Stderr, "SIGQUIT")
				why = append(why, "it was here:\n"+stacks[:min(len(stacks), 8_000)])
			}
		}
		return why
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
		if sameErrorLine(a, b) {
			continue
		}
		out = append(out, fmt.Sprintf("error text\n    evaluator: %s\n    VM:        %s", a, b))
		break
	}
	return out
}

// sameErrorLine allows the VM to add a position.
func sameErrorLine(onEval, onVM string) bool {
	return onEval == onVM || strings.HasPrefix(onVM, onEval) && onEval != "" && vmPosition.MatchString(onVM[len(onEval):])
}

// programLines drops the status lines `run --verbose` prints about the engine.
func programLines(stderr string) []string {
	var out []string
	warning := false
	for _, line := range strings.Split(stoppedAt.ReplaceAllString(stderr, ""), "\n") {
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
