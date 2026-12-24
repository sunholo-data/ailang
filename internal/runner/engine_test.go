package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TST-VMDEF-02: every flag row of the engine table in M-VM-DEFAULT, under both
// defaults. The rows that depend on the program are in TestEngineOfProgram.
func TestSelectEngine(t *testing.T) {
	for _, tc := range []struct {
		name           string
		opts           Options
		now, vmDefault EngineChoice
	}{
		{"no flags", Options{}, EngineChoice{EngineEvaluator, "default", false}, EngineChoice{EngineVM, "default", true}},
		{"--evaluator", Options{Evaluator: true}, EngineChoice{EngineEvaluator, "--evaluator", false}, EngineChoice{EngineEvaluator, "--evaluator", false}},
		{"--bytecode", Options{BytecodeMode: true}, EngineChoice{EngineVM, "--bytecode", false}, EngineChoice{EngineVM, "--bytecode", false}},
		{"--strict-bytecode", Options{BytecodeMode: true, StrictBytecode: true}, EngineChoice{EngineVM, "--strict-bytecode", false}, EngineChoice{EngineVM, "--strict-bytecode", false}},
		{"--verify-contracts", Options{VerifyContracts: true}, EngineChoice{EngineEvaluator, "default", false}, EngineChoice{EngineEvaluator, "--verify-contracts runs on the evaluator (#2616)", false}},
	} {
		if got := SelectEngine(tc.opts, false); got != tc.now {
			t.Errorf("%s today: %+v, want %+v", tc.name, got, tc.now)
		}
		if got := SelectEngine(tc.opts, true); got != tc.vmDefault {
			t.Errorf("%s with the VM as default: %+v, want %+v", tc.name, got, tc.vmDefault)
		}
	}
	if !defaultToVM {
		t.Error("a plain `ailang run` no longer uses the VM (M-VM-DEFAULT, F1)")
	}
}

const engineProgram = `module engines
import std/io (println)
import std/env (getEnvOr)
import std/clock (sleep, now)
import std/rand (randInt, randSeed)
import std/net (httpGet)
import std/debug (log)
import std/list (map, foldl, takeFlatMap)

func fact(n: int) -> int ! {} requires { n >= 0 } ensures { result >= 1 } = if n == 0 then 1 else n * fact(n - 1)
func first(n: int) -> [int] = takeFlatMap(1, \x. [x, x], [n]) -- takeFlatMap has no VM implementation

export func plain(n: int) -> int ! {IO} { println("n=${show(n)}"); fact(n) }
export func crosses(n: int) -> int ! {IO} { println(show(first(n))); n + 1 }
export func evalOnlyEntry(n: int) -> [int] ! {} = takeFlatMap(1, \x. [x, x], [n])
export func roll(n: int) -> int ! {Rand} { randSeed(n); randInt(1, 1000000) }
export func env(n: int) -> string ! {Env} = getEnvOr("VMDEF_TEST_VAR", "unset")
export func nap(n: int) -> int ! {Clock} { sleep(n); n }
export func today(n: int) -> bool ! {Clock} = now() > n
export func note(n: int) -> int ! {Debug} { log("noted"); n }
export func fetch(url: string) -> string ! {Net} = httpGet(url)
export func divide(n: int) -> int ! {IO} { println("before"); 7 / n }
export func modulo(n: int) -> int ! {IO} = 100 % n
export func inMap(n: int) -> [int] ! {IO} = map(\x. x / n, [1, 2])
export func inFold(n: int) -> int ! {IO} = foldl(\a x. a + x % n, 0, [1])
export func badContract(n: int) -> int ! {IO} = fact(0 - 1)
`

// A script without a module line only runs on the evaluator. --bytecode says so
// and --strict-bytecode refuses; both used to say nothing.
func TestScriptWithoutModuleNamesItsEngine(t *testing.T) {
	file := filepath.Join(t.TempDir(), "script.ail")
	if err := os.WriteFile(file, []byte("1 + 41\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		opts        Options
		code        int
		out, errOut string
	}{
		{"default", Options{}, 0, "42\n", ""},
		{"--bytecode", Options{BytecodeMode: true}, 0, "42\n", "falling back to evaluator"},
		{"--strict-bytecode", Options{BytecodeMode: true, StrictBytecode: true}, 1, "", "without a module line"},
	} {
		tc.opts.Filename, tc.opts.Entry, tc.opts.Quiet = file, "main", true
		report := filepath.Join(t.TempDir(), "engine")
		t.Setenv("AILANG_ENGINE_REPORT", report)
		r := runWithDefault(t, true, tc.opts)
		if ran, _ := os.ReadFile(report); r.code == 0 && string(ran) != EngineEvaluator {
			t.Errorf("%s: reported engine %q", tc.name, ran)
		}
		if r.code != tc.code || r.out != tc.out || !strings.Contains(r.errOut, tc.errOut) || tc.errOut == "" && strings.Contains(r.errOut, "evaluator") {
			t.Errorf("%s: %+v, want exit %d, output %q, stderr with %q", tc.name, r, tc.code, tc.out, tc.errOut)
		}
	}
}

type engineRun struct {
	code        int
	out, errOut string
}

func writeEngineProgram(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "engines.ail")
	if err := os.WriteFile(file, []byte(engineProgram), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// runWithDefault runs opts with the VM as the default engine or not.
func runWithDefault(t *testing.T, vmDefault bool, opts Options) engineRun {
	t.Helper()
	defer func(old bool) { defaultToVM = old }(defaultToVM)
	defaultToVM = vmDefault
	opts.RelaxModules, opts.Print = true, true
	if opts.ArgsJSON == "" {
		opts.ArgsJSON = "3"
	}
	var r engineRun
	r.code, r.out, r.errOut = captureRunStreams(t, func() int { return Run(context.Background(), opts) })
	return r
}

var (
	traceEngine = regexp.MustCompile(`"engine":"([a-z]+)","engine_reason":"([^"]*)"`)
	traceNoise  = regexp.MustCompile(`,?"(timestamp_ns|duration_ns)":\d+|,?"(trace_id|span_id|parent_span_id)":"[^"]*"|,"engine":"[a-z]+","engine_reason":"[^"]*"`)
)

// TST-VMDEF-02, the rows that depend on the program: the trace says which
// engine ran the entry function and why.
func TestEngineOfProgram(t *testing.T) {
	file := writeEngineProgram(t)
	for _, tc := range []struct {
		name, entry, caps, tier, engine, reason, stderr string
		verbose                                         bool
	}{
		{name: "everything compiles", entry: "plain", caps: "IO", engine: "vm", reason: "default"},
		{name: "one function crosses, quietly", entry: "crosses", caps: "IO", engine: "vm", reason: "default; 1 function(s) on the evaluator"},
		{name: "--verbose names it", entry: "crosses", caps: "IO", verbose: true, engine: "vm", reason: "default; 1 function(s)", stderr: "takeFlatMap"},
		{name: "the entry cannot run on the VM, quietly", entry: "evalOnlyEntry", caps: "IO", engine: "evaluator"},
		{name: "--verbose names the entry", entry: "evalOnlyEntry", caps: "IO", verbose: true, engine: "evaluator", stderr: "evalOnlyEntry"},
		{name: "deep trace", entry: "plain", caps: "IO", tier: "deep", engine: "evaluator", reason: "deep trace tier"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := filepath.Join(t.TempDir(), "engine")
			t.Setenv("AILANG_ENGINE_REPORT", report)
			r := runWithDefault(t, true, Options{Filename: file, Entry: tc.entry, Caps: tc.caps, TraceTier: tc.tier, EmitTrace: "jsonl", Quiet: !tc.verbose})
			m := traceEngine.FindStringSubmatch(r.out)
			if r.code != 0 || m == nil || m[1] != tc.engine || !strings.Contains(m[2], tc.reason) {
				t.Fatalf("rc=%d engine=%v, want %s (%s)\nstdout=%s\nstderr=%s", r.code, m, tc.engine, tc.reason, r.out, r.errOut)
			}
			if ran, _ := os.ReadFile(report); string(ran) != tc.engine {
				t.Errorf("reported engine %q, want %q", ran, tc.engine)
			}
			warned := strings.Contains(r.errOut, "evaluator")
			if tc.stderr == "" && warned || !strings.Contains(r.errOut, tc.stderr) {
				t.Errorf("stderr = %q, want it to name %q", r.errOut, tc.stderr)
			}
		})
	}
}

// The built-ins M-VM-DEFAULT wired run on the VM. A lost one would still give the
// right answer, through the evaluator, so only the trace can show it.
func TestWiredBuiltinsStayOnVM(t *testing.T) {
	file := writeEngineProgram(t)
	for _, tc := range []struct{ entry, caps, arg string }{
		{"env", "Env", "1"}, {"nap", "Clock", "1"}, {"today", "Clock", "1"}, {"note", "Debug", "1"}, {"fetch", "Net", `"http://127.0.0.1:1/"`},
	} {
		r := runWithDefault(t, true, Options{Filename: file, Entry: tc.entry, Caps: tc.caps, ArgsJSON: tc.arg, EmitTrace: "jsonl", Quiet: true})
		if m := traceEngine.FindStringSubmatch(r.out); r.code != 0 || m == nil || m[1] != EngineVM || m[2] != "default" {
			t.Errorf("%s: rc=%d engine %v, want wholly on the VM\n%s%s", tc.entry, r.code, m, r.out, r.errOut)
		}
	}
}

// A run too short for a coarse clock (Windows) has no duration_ns at all.
func TestTraceNoiseIgnoresAMissingDuration(t *testing.T) {
	const timed = `{"event":"module_end","timestamp_ns":5,"span_id":"a","module":{"name":"m","duration_ns":7,"engine":"vm","engine_reason":"default"}}`
	const untimed = `{"event":"module_end","timestamp_ns":6,"span_id":"b","module":{"name":"m","engine":"evaluator","engine_reason":"--evaluator"}}`
	if a, b := traceNoise.ReplaceAllString(timed, ""), traceNoise.ReplaceAllString(untimed, ""); a != b {
		t.Errorf("%s\n%s", a, b)
	}
}

// TST-VMDEF-03: a run flag means the same with the VM as the default as with
// --evaluator. Each case also compares output, exit code and error text.
func TestRunFlagsAgreeAcrossEngines(t *testing.T) {
	t.Setenv("VMDEF_TEST_VAR", "from the environment")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = w.Write([]byte("hello from " + r.URL.Path))
	}))
	defer server.Close()
	file := writeEngineProgram(t)
	local := NetOptions{AllowHTTP: true, AllowLocalhost: true}

	for _, tc := range []struct {
		name string
		opts Options
		want string // in stdout or stderr
	}{
		{"plain", Options{Entry: "plain", Caps: "IO"}, "n=3"},
		{"crossing", Options{Entry: "crosses", Caps: "IO"}, "[3]"},
		{"seeded random numbers", Options{Entry: "roll", Caps: "Rand"}, ""},
		{"clock", Options{Entry: "today", Caps: "Clock"}, "true"},
		{"sleep", Options{Entry: "nap", Caps: "Clock", ArgsJSON: "1"}, "1"},
		{"environment", Options{Entry: "env", Caps: "Env"}, "from the environment"},
		{"missing capability", Options{Entry: "env"}, "Env"},
		{"debug log", Options{Entry: "note", Caps: "Debug"}, "3"},
		{"http", Options{Entry: "fetch", Caps: "Net", Net: local, ArgsJSON: `"` + server.URL + `/x"`}, "hello from /x"},
		{"http refused", Options{Entry: "fetch", Caps: "Net", ArgsJSON: `"` + server.URL + `/x"`}, "E_NET_PROTOCOL_BLOCKED"},
		{"limit reached", Options{Entry: "plain", Caps: "IO", MaxRecursionDepth: 2}, "RT_REC_003"},
		{"limit not reached", Options{Entry: "plain", Caps: "IO", MaxRecursionDepth: 3}, "n=3"},
		{"contracts hold", Options{Entry: "plain", Caps: "IO", VerifyContracts: true}, "n=3"},
		{"contract fails", Options{Entry: "badContract", Caps: "IO", VerifyContracts: true}, "contract violation"},
		{"division", Options{Entry: "divide", Caps: "IO", ArgsJSON: "0"}, "RT001: integer division by zero at "},
		{"modulo", Options{Entry: "modulo", Caps: "IO", ArgsJSON: "0"}, "RT001: integer modulo by zero at "},
		{"division in map", Options{Entry: "inMap", Caps: "IO", ArgsJSON: "0"}, "_list_map: callback error at index 0: RT001"},
		{"modulo in foldl", Options{Entry: "inFold", Caps: "IO", ArgsJSON: "0"}, "_list_foldl: callback error at index 0: RT001"},
		{"standard trace", Options{Entry: "plain", Caps: "IO", EmitTrace: "jsonl", TraceTier: "standard"}, `"println"`},
		{"deep trace", Options{Entry: "plain", Caps: "IO", EmitTrace: "jsonl", TraceTier: "deep"}, "function_enter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.opts.Filename, tc.opts.Quiet = file, true
			onVM := runWithDefault(t, true, tc.opts)
			tc.opts.Evaluator = true
			onEval := runWithDefault(t, true, tc.opts)
			for _, r := range []*engineRun{&onVM, &onEval} {
				r.out = traceNoise.ReplaceAllString(r.out, "")
				var kept []string
				for _, line := range strings.Split(r.errOut, "\n") {
					// The fallback line is the one gap 1 allows; the module-path
					// notice is printed once per process.
					if !strings.Contains(line, "falling back to evaluator") && !strings.Contains(line, "MOD010") && !strings.Contains(line, "Auto-relaxed") {
						kept = append(kept, line)
					}
				}
				r.errOut = strings.Join(kept, "\n")
			}
			if onVM != onEval {
				t.Errorf("engines differ\n     vm: %+v\n   eval: %+v", onVM, onEval)
			}
			if !strings.Contains(onEval.out+onEval.errOut, tc.want) {
				t.Errorf("want %q in %+v", tc.want, onEval)
			}
		})
	}
}
