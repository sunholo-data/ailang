package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// grantedCaps leaves out Net and Stream on purpose. AI is answered by --ai-stub,
// which makes no request.
const grantedCaps = "AI,IO,FS,Clock,Rand,Env,Debug,Process,SharedMem,SharedIndex,Trace"

// Run is one program on one engine. In a traced run Stdout holds the
// normalised trace, one event on a line, and the program's own output is in Stderr.
type Run struct {
	Exit           int
	Stdout, Stderr string
	TimedOut       bool
	Trace          Trace
}

// setup is how a program is run, apart from the engine.
type setup struct {
	file, entry string
	caps        string // comma-separated grants
	depth       int    // --max-recursion-depth; 0 is the default
	tier        string // trace tier; "" records no trace
	hideValues  bool   // AILANG_TRACE_VALUES=off
	// steady seeds the random source, so that a trace can be compared with
	// another run and with a saved result. The clock stays real, because
	// a program that polls now() would never end on --virtual-time; readTrace
	// takes its values out.
	steady    bool
	contracts bool // --verify-contracts
}

// runner starts the binary under test, at most cap(slots) at once.
type runner struct {
	bin     string
	timeout time.Duration
	slots   chan struct{}
	env     []string
}

func newRunner(bin string, parallel int, timeout time.Duration) *runner {
	return &runner{bin: bin, timeout: timeout, slots: make(chan struct{}, parallel), env: withoutCredentials(os.Environ())}
}

const (
	evaluator = "--evaluator"
	vm        = "--bytecode"
)

func (s setup) args(engine string) []string {
	args := []string{"run", engine, "--verbose", "--relax-modules", "--ai-stub", "--caps", s.caps, "--entry", s.entry}
	if s.depth > 0 {
		args = append(args, "--max-recursion-depth", strconv.Itoa(s.depth))
	}
	if s.tier != "" {
		args = append(args, "--emit-trace", "jsonl", "--trace-tier", s.tier)
	}
	if s.steady {
		args = append(args, "--seed", "7")
	}
	if s.contracts {
		args = append(args, "--verify-contracts")
	}
	return append(args, s.file)
}

func (r *runner) run(s setup, engine string) Run {
	r.slots <- struct{}{}
	defer func() { <-r.slots }()
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()
	// #nosec G204 -- the binary under test and repository files
	cmd := exec.CommandContext(ctx, r.bin, s.args(engine)...)
	cmd.Env = r.env
	if s.hideValues {
		cmd.Env = append(append([]string{}, r.env...), "AILANG_TRACE_VALUES=off")
	}
	// Go answers SIGQUIT with the stack of every goroutine: what it hung on.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGQUIT) }
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil { // it never started
		return Run{Exit: -1, Stderr: fmt.Sprint(err)}
	}
	out := Run{Stdout: stdout.String(), Stderr: stderr.String(), TimedOut: ctx.Err() != nil, Exit: cmd.ProcessState.ExitCode()}
	if s.tier != "" {
		out.Trace = readTrace(out.Stdout)
		out.Stdout = strings.Join(out.Trace.Events, "\n")
	}
	return out
}

// both runs s on the evaluator and on the VM, at the same time if the program
// leaves nothing behind that the other run could see.
func (r *runner) both(s setup, atOnce bool) (onEval, onVM Run) {
	if !atOnce {
		onEval = r.run(s, evaluator)
		return onEval, r.run(s, vm)
	}
	done := make(chan struct{})
	go func() { onEval = r.run(s, evaluator); close(done) }()
	onVM = r.run(s, vm)
	<-done
	return onEval, onVM
}

// withoutCredentials drops API keys and tokens, so that no program can spend
// money, the settings that select a shared message or storage plane, and the
// settings that would change what a trace holds.
func withoutCredentials(env []string) []string {
	kept := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if strings.Contains(name, "API_KEY") || strings.Contains(name, "TOKEN") ||
			strings.HasPrefix(name, "AILANG_STORAGE") || strings.HasPrefix(name, "AILANG_MESSAGES") ||
			strings.HasPrefix(name, "AILANG_TRACE") || name == "AILANG_NO_TRACE" || strings.HasPrefix(name, "OTEL_") {
			continue
		}
		kept = append(kept, kv)
	}
	return kept
}
