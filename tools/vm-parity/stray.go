package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// One difference is in every program that calls println without importing it.
// The evaluator's own copy of that function (registerBuiltins in
// internal/eval/eval_typed_helpers.go) checks the capability and the budget,
// but writes to the process's stdout itself: the call is not in the trace, and
// the text lands between the events. The VM records it like any other println.
//
// It is listed once, for all programs, and the gate still compares everything:
// what the evaluator printed there must be exactly what the VM recorded and
// printed in addition.
const (
	everyProgram   = "*"
	preludePrintln = "println without an import, in a trace"
	strayPrefix    = "not an event: "
)

func strayOutput(onEval, onVM Run) bool {
	a, _ := splitTrace(onEval)
	b, _ := splitTrace(onVM)
	return len(a) > len(b)
}

// splitTrace separates printed lines from events. Both engines print the result
// of the entry function, after everything else.
func splitTrace(r Run) (printed, events []string) {
	for _, e := range r.Trace.Events {
		if text, ok := strings.CutPrefix(e, strayPrefix); ok {
			printed = append(printed, text)
		} else {
			events = append(events, e)
		}
	}
	return printed, events
}

// asIfRecorded returns the evaluator's run as it would be if the evaluator
// recorded and redirected every println, or an error if the VM's additional
// events and output are anything else.
func asIfRecorded(onEval, onVM Run) (Run, error) {
	stray, recorded := splitTrace(onEval)
	result, onVMEvents := splitTrace(onVM)
	if n := len(stray) - len(result); slices.Equal(stray[n:], result) {
		stray = stray[:n]
	} else {
		return onEval, fmt.Errorf("the result differs: evaluator %.200q, VM %.200q", stray[n:], result)
	}
	added, ok := added(recorded, onVMEvents)
	if !ok || len(added) == 0 {
		return onEval, errors.New("the evaluator's events are not all in the VM's trace: " + firstDifference(strings.Join(recorded, "\n"), strings.Join(onVMEvents, "\n")))
	}
	for _, e := range added {
		if !strings.Contains(e, `"effect_name":"IO","op_name":"println"`) {
			return onEval, errors.New("only the VM recorded this event: " + e)
		}
	}
	// As in programLines, blank lines and status lines are not compared.
	stray = programLines(strings.Join(stray, "\n"))
	printed, ok := addedErrorLines(programLines(onEval.Stderr), programLines(onVM.Stderr))
	if !ok || !slices.Equal(printed, stray) {
		return onEval, fmt.Errorf("the evaluator printed other lines than the VM: %s", firstDifference(strings.Join(stray, "\n"), strings.Join(printed, "\n")))
	}
	if text, whole := printedText(added); whole && !slices.Equal(programLines(text), stray) {
		return onEval, fmt.Errorf("the VM recorded other lines than it printed: %s", firstDifference(strings.Join(stray, "\n"), strings.Join(programLines(text), "\n")))
	}
	onEval.Trace.Events = onVM.Trace.Events
	onEval.Stdout, onEval.Stderr = onVM.Stdout, onVM.Stderr
	return onEval, nil
}

// printedText joins the arguments of println events. whole is false if the
// trace does not hold them in full.
func printedText(events []string) (text string, whole bool) {
	var b strings.Builder
	for _, e := range events {
		var event struct {
			Effect struct {
				Args []string `json:"args"`
			} `json:"effect"`
		}
		if json.Unmarshal([]byte(e), &event) != nil || len(event.Effect.Args) != 1 {
			return "", false
		}
		arg := event.Effect.Args[0]
		if strings.HasPrefix(arg, "<redacted:") || strings.Contains(arg, "[REDACTED]") || len(arg) >= wholeValue {
			return "", false
		}
		b.WriteString(arg + "\n")
	}
	return b.String(), true
}

// wholeValue is a length that no trace value is cut to.
const wholeValue = 500

// added returns the elements of all that are not in part, which must hold the
// others in the same order.
func added(part, all []string) ([]string, bool) {
	var out []string
	for _, x := range all {
		if len(part) > 0 && x == part[0] {
			part = part[1:]
		} else {
			out = append(out, x)
		}
	}
	return out, len(part) == 0
}

// addedErrorLines is added, with the VM's position allowed at the end of a line.
func addedErrorLines(onEval, onVM []string) ([]string, bool) {
	vmLines := slices.Clone(onVM)
	for i, line := range vmLines {
		for _, e := range onEval {
			if sameErrorLine(e, line) {
				vmLines[i] = e
			}
		}
	}
	return added(onEval, vmLines)
}

// sharedDifference checks the entry for all programs and returns the failures.
func sharedDifference(programs []*program, known map[string]Exception, only string) int {
	listed, ok := known[everyProgram].Differs[preludePrintln]
	stray := slices.IndexFunc(programs, func(p *program) bool { return p.stray })
	switch {
	case stray >= 0 && (!ok || listed.Why == ""):
		fmt.Printf("FAIL %s\n  the evaluator printed into the trace instead of recording println, and %s has no reason for %q\n", programs[stray].file, exceptionsFile, preludePrintln)
	case stray < 0 && ok && only == "":
		fmt.Printf("FAIL %s\n  the evaluator records every println now; remove %q\n", everyProgram, preludePrintln)
	default:
		return 0
	}
	return 1
}
