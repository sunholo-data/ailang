package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The tests below run the whole gate against a stand-in for ailang: this test
// binary, started again. It behaves like the real one on a program that prints
// two lines and calls itself twice. BREAK names one thing that its VM gets wrong.
const (
	breakEnv = "VM_PARITY_TEST_BREAK"
	program1 = "module p\nimport std/io (println)\nexport func main() -> () ! {IO, FS} {\n  println(\"a\"); println(\"b\")\n}\n" +
		"-- contract error: contract violation: ensures failed in f\nfunc f() -> int ensures { result > 0 } { 0 }\n"
)

func TestMain(m *testing.M) {
	if broken, ok := os.LookupEnv(breakEnv); ok {
		os.Exit(standIn(os.Args[1:], broken))
	}
	os.Exit(m.Run())
}

func standIn(args []string, broken string) int {
	flag := func(name string) string {
		if i := slices.Index(args, name); i >= 0 {
			return args[i+1]
		}
		return ""
	}
	onVM := slices.Contains(args, vm)
	if !onVM && broken != "both print c" && broken != "no deep trace" {
		broken = ""
	}
	engine, position := "evaluator", ""
	if onVM {
		engine, position = "vm", " (in p.main at p.ail:4)"
		fmt.Fprintln(os.Stderr, "✓ Running p.ail via bytecode VM")
	}
	src, _ := os.ReadFile(args[len(args)-1]) // #nosec G703 -- the test's own file
	caps, depth, tier := flag("--caps"), flag("--max-recursion-depth"), flag("--trace-tier")
	budget := 9
	if _, after, ok := strings.Cut(string(src), "IO @limit="); ok {
		_, _ = fmt.Sscanf(after, "%d", &budget)
	}
	if broken == "leaves the VM when traced" && tier != "" || broken == "leaves the VM for a deep trace" && tier == "deep" {
		engine = "evaluator"
	}
	show := func(s string) string {
		if os.Getenv("AILANG_TRACE_VALUES") == "off" && broken != "shows hidden values" {
			return "<redacted>"
		}
		return s
	}
	event := func(kind, payload string) {
		if tier != "" {
			fmt.Printf(`{"event":%q,"timestamp_ns":%d,"trace_id":"%d","span_id":"s%d"%s}`+"\n", kind, time.Now().UnixNano(), os.Getpid(), os.Getpid(), payload)
		}
	}
	end := func(refusal string) int {
		event("module_end", fmt.Sprintf(`,"module":{"name":"p","duration_ns":%d,"engine":%q,"engine_reason":"because"}`, time.Now().Nanosecond(), engine))
		if refusal != "" {
			fmt.Fprintf(os.Stderr, "Error: execution failed: %s%s\n", refusal, position)
			return 1
		}
		return 0
	}

	event("module_start", `,"module":{"name":"p"}`)
	if tier == "deep" && broken != "no deep trace" {
		name := "right"
		if broken == "deep trace" {
			name = "wrong"
		}
		event("function_enter", fmt.Sprintf(`,"function":{"name":%q}`, name))
	}
	if (depth == "1") != (broken == "recursion limit" && depth != "") {
		return end("RT_REC_003: max recursion depth " + depth + " exceeded")
	}
	if slices.Contains(args, "--verify-contracts") && broken != "ignores contracts" {
		return end("contract violation: ensures failed in f at p.ail:7:24: (result > 0)")
	}
	lines := []string{"a", "b"}
	if broken == "output" || broken == "both print c" {
		lines[1] = "c"
	}
	for i, line := range lines {
		if !strings.Contains(caps, "IO") && broken != "ignores a missing capability" {
			text := "effect 'IO' " + refusedCap
			if broken == "refusal text" {
				text = "effect 'IO' requires capability, but none provided!"
			}
			return end(text)
		}
		if i >= budget && broken != "ignores the budget" || broken == "charges twice" && 2*i+2 > budget {
			return end("effect 'IO' budget exhausted: semantic limit=1, used=1")
		}
		arg := show(line)
		if broken == "trace" && tier != "" {
			arg = "x"
		}
		event("effect", fmt.Sprintf(`,"effect":{"effect_name":"IO","op_name":"println","args":[%q]}`, arg))
		if tier != "" {
			fmt.Fprintln(os.Stderr, line)
		} else {
			fmt.Println(line)
		}
	}
	return end("")
}

// gateOn runs the gate in a directory with one program.
func gateOn(t *testing.T, broken string, write bool) (string, error) {
	t.Helper()
	t.Setenv(breakEnv, broken)
	out, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = out
	err = gate(os.Args[0], "", 8, 30*time.Second, write)
	os.Stdout = old
	_ = out.Close()
	text, readErr := os.ReadFile(out.Name())
	if readErr != nil {
		t.Fatal(readErr)
	}
	return string(text), err
}

func inCorpus(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	for name, text := range map[string]string{
		"examples/runnable/p.ail": program1, "tests/vm_corpus/programs/q.ail": program1, exceptionsFile: "{}",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := gateOn(t, "", true); err != nil {
		t.Fatalf("--write: %v\n%s", err, out)
	}
}

// TST-ONEENG-01 and -02: every comparison fails when the VM alone is wrong.
func TestEachComparisonCanFail(t *testing.T) {
	inCorpus(t)
	for _, tc := range []struct {
		broken string
		want   []string
	}{
		{"", nil},
		{"output", []string{"output differs at line 2"}},
		{"trace", []string{"exactly enough: output differs at line 2"}},
		{"shows hidden values", []string{"IO budget one too small: output differs"}},
		{"ignores a missing capability", []string{"without IO: exit code: evaluator 1, VM 0"}},
		{"refusal text", []string{"without IO: error text"}},
		{"ignores contracts", []string{"contracts checked: exit code: evaluator 1, VM 0"}},
		{"ignores the budget", []string{"IO budget one too small: exit code: evaluator 1, VM 0"}},
		{"charges twice", []string{"IO budget one too small: output differs", "IO budget one too small: error text"}},
		{"recursion limit", []string{"exactly enough: exit code: evaluator 0, VM 1", "one call less deep: exit code: evaluator 1, VM 0"}},
		{"leaves the VM when traced", []string{`exactly enough: the traced run left the VM (engine "evaluator"): because`}},
		{"leaves the VM for a deep trace", []string{`deep trace: the traced run left the VM (engine "evaluator"): because`}},
		{"deep trace", []string{"deep trace: output differs"}},
		{"both print c", []string{"saved result: output, line 2", "saved trace"}},
	} {
		t.Run(tc.broken, func(t *testing.T) {
			out, err := gateOn(t, tc.broken, false)
			if (err != nil) != (tc.want != nil) {
				t.Fatalf("error %v\n%s", err, out)
			}
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("no %q in:\n%s", w, out)
				}
			}
		})
	}
}

// Two engines that both stopped recording calls would still agree.
func TestDeepTracesMustHaveCalls(t *testing.T) {
	inCorpus(t)
	if out, err := gateOn(t, "no deep trace", false); err == nil || !strings.Contains(err.Error(), "no deep trace has a function event") {
		t.Errorf("error %v\n%s", err, out)
	}
}

func TestMeasuredNeeds(t *testing.T) {
	inCorpus(t)
	saved := map[string]Result{}
	if err := readJSON(resultsFile, &saved); err != nil {
		t.Fatal(err)
	}
	got := saved["examples/runnable/p.ail"]
	if len(got.Uses) != 1 || got.Uses["IO"] != 2 || got.Depth != 2 || got.Trace == "" || !slices.Equal(got.Stdout, []string{"a", "b"}) {
		t.Errorf("measured %+v", got)
	}
}

// A listed difference holds for one check and one difference only.
func TestListedDifferences(t *testing.T) {
	const what = "exit code: evaluator 1, VM 0"
	list := func(d Difference) *program {
		return &program{known: Exception{Differs: map[string]Difference{"without IO": d}}}
	}
	for _, tc := range []struct {
		name, check string
		listed      Difference
		now         []string
		want        string
	}{
		{"as listed", "without IO", Difference{"#1", what}, []string{what}, ""},
		{"another one", "without IO", Difference{"#1", what}, []string{"exit code: evaluator 1, VM 2"}, "another difference"},
		{"fixed", "without IO", Difference{"#1", what}, nil, "agree now"},
		{"no reason", "without IO", Difference{"", what}, []string{what}, "does not say why"},
		{"another check", "without FS", Difference{"#1", what}, []string{what}, what},
	} {
		p := list(tc.listed)
		p.settle(tc.check, tc.now)
		got := strings.Join(p.problems, "\n")
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A check whose refusal no longer happens tests nothing, so it must fail.
func TestARefusalMustHappen(t *testing.T) {
	r := Run{Trace: Trace{Engine: "evaluator"}}
	v := r
	v.Trace.Engine = "vm"
	got := judge(check{refusal: refusedCap}, r, v)
	if len(got) != 1 || !strings.Contains(got[0], "tests nothing") {
		t.Errorf("got %q", got)
	}
}

func TestNormalisedTrace(t *testing.T) {
	line := func(time, trace, span, parent string) string {
		return `{"event":"effect","timestamp_ns":` + time + `,"trace_id":"` + trace + `","span_id":"` + span + `","parent_span_id":"` + parent + `","effect":{"effect_name":"IO"}}` + "\n"
	}
	a := readTrace(line("1", "t", "x", "r") + line("2", "t", "y", "x"))
	same := readTrace(line("8", "u", "p", "q") + line("9", "u", "o", "p"))
	otherShape := readTrace(line("8", "u", "p", "q") + line("9", "u", "o", "q"))
	if !slices.Equal(a.Events, same.Events) {
		t.Errorf("times or ids are left:\n%q\n%q", a.Events, same.Events)
	}
	if slices.Equal(a.Events, otherShape.Events) {
		t.Error("a span with another parent was not seen")
	}
	if a.Uses["IO"] != 2 {
		t.Errorf("uses %v", a.Uses)
	}
	if got := readTrace("oops\n").Events; len(got) != 1 || !strings.Contains(got[0], "oops") {
		t.Errorf("a line that is not an event was lost: %q", got)
	}
}

func TestWithBudget(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"export func main() -> () ! {IO, FS} = f()", "export func main() -> () ! {IO @limit=3, FS} = f()"},
		{"export func main() -> () !{FS, IO @limit=9 @min=1} {", "export func main() -> () !{FS, IO @limit=3 @min=1} {"},
		{"export func main() -> () ! {IO[a=b]} {", "export func main() -> () ! {IO[a=b] @limit=3} {"},
		{"func f() -> () ! {IO} = g()\nexport func main() -> int { 1 }\nfunc h() -> () ! {IO} = g()", ""},
		{"export func main() -> () ! {FS} {", ""},
	} {
		got, ok := withBudget(tc.src, "main", "IO", 3)
		if ok != (tc.want != "") || got != tc.want {
			t.Errorf("%s\ngot  %q\nwant %q", tc.src, got, tc.want)
		}
	}
}

func TestSearch(t *testing.T) {
	for want := 1; want < 70; want++ {
		if got := search(1000, func(n int) bool { return n >= want }); got != want {
			t.Errorf("got %d, want %d", got, want)
		}
	}
	if got := search(1000, func(int) bool { return false }); got != 0 {
		t.Errorf("no limit is enough: got %d", got)
	}
}
