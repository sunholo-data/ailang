package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// M-VM-FULL-COVERAGE, package E, through the command itself: recorded AI
// answers (--ai-stub-fixtures), a policy run, and std/secret with a fake
// 1Password. The programs that need Go stubs are in internal/runner.

var (
	cliTraceNoise = regexp.MustCompile(`,?"(timestamp_ns|duration_ns)":\d+|,?"(trace_id|span_id|parent_span_id)":"[^"]*"|,"engine":"[a-z]+","engine_reason":"[^"]*"`)
	cliPlace      = regexp.MustCompile(` \(in [^()]* at [^()]*\)`)
)

// quietProviders removes every key and exporter, so that a mistake in a test
// cannot reach a provider.
func quietProviders(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasSuffix(name, "_API_KEY") || strings.HasSuffix(name, "_TOKEN") || strings.HasPrefix(name, "OTEL_") || strings.HasPrefix(name, "AILANG_STORAGE") {
			t.Setenv(name, "")
		}
	}
	t.Setenv("GOOGLE_CLOUD_PROJECT", "")
}

const recordedAIProgram = `module recorded
import std/ai (step, stepWithStreamOptionsRecorded, stepWithUsage, callMediaResult, runTools, Message, TextDelta, UsageDetail)
import std/result (Ok, Err)
import std/io (println)

pure func user(text: string) -> Message = { role: "user", content: text, tool_calls: [], tool_call_id: "", media: [] }
export func main() -> () ! {IO, AI} {
  println(show(step("m", [user("hello")], [])));
  println(show(stepWithUsage("m", [user("hello")], [], [], "")));
  println(show(stepWithStreamOptionsRecorded("m", [user("hello")], [], [], "", \e. match e { TextDelta(s) => println(s), UsageDetail(u) => println(show(u)), _ => () })));
  println(show(callMediaResult("look", [], "")));
  println(show(runTools("m", [user("use a tool")], [], \c. "hello", 3)));
  match step("m", [user("too long")], []) { Err(e) => println("${e.code} ${show(e.retryable)}"), Ok(_) => println("?") };
  println(show(step("m", [user("not recorded")], [])))
}
`

const recordedAIFixtures = `{"version": 1, "fixtures": [
  {"kind": "text", "prompt": "hello", "response": "Hi there", "input_tokens": 12, "output_tokens": 4, "cache_read_input_tokens": 9},
  {"kind": "text", "prompt": "use a tool", "response": "", "tool_calls": [{"id": "c1", "name": "lookup", "arguments": "{}"}]},
  {"kind": "media", "prompt": "look", "response": "a cube", "input_tokens": 3, "output_tokens": 2},
  {"kind": "text", "prompt": "too long", "error": {"code": "ContextLength", "message": "too many tokens"}}
]}`

func TestRecordedAIAnswersMatchOnBothEngines(t *testing.T) {
	quietProviders(t)
	bin, dir := cliTestBin(t), t.TempDir()
	writeFile(t, filepath.Join(dir, "recorded.ail"), recordedAIProgram)
	writeFile(t, filepath.Join(dir, "fixtures.json"), recordedAIFixtures)
	run := func(engine string, more ...string) cliResult {
		args := append([]string{"run", "--quiet", engine, "--caps", "IO,AI", "--ai-stub", "--ai-stub-fixtures", "fixtures.json"}, more...)
		r := runCLIIn(t, bin, t.TempDir(), dir, append(args, "recorded.ail")...)
		r.stdout = cliTraceNoise.ReplaceAllString(r.stdout, "")
		return r
	}
	for _, more := range [][]string{nil, {"--emit-trace", "jsonl", "--budget-report", "json"}} {
		got, want := run("--strict-bytecode", more...), run("--evaluator", more...)
		if got != want {
			t.Errorf("%v differs\nVM:        %+v\nevaluator: %+v", more, got, want)
		}
		for _, s := range []string{"input_tokens: 12", "cache_read_input_tokens: 9", "a cube", `tool_call_id: "c1"`, "ContextLength false", "E_AI_STUB_FIXTURE_MISS"} {
			if !strings.Contains(got.stdout+got.stderr, s) {
				t.Errorf("%v: no %q in %+v", more, s, got)
			}
		}
	}
}

// Under a policy the AI budget is the operator's, and it holds for a stream and
// for the calls its callback makes.
func TestPolicyBudgetHoldsForAIStepsOnBothEngines(t *testing.T) {
	quietProviders(t)
	bin, dir := buildAilang(t), t.TempDir()
	policy := writePolicyWithAI(t, dir, `"IO", "AI"`, "stub")
	text := readFile(t, policy)
	writeFile(t, policy, text+"[budgets]\nAI = 2\n")
	file := writeAil(t, dir, "prog.ail", `module prog
import std/ai (step, stepWithStream, StreamChunk, ContentDelta)
import std/io (println)
func inner(c: StreamChunk) -> () ! {IO, AI} = match c { ContentDelta(_) => { let _ = step("", [], []); println("inner") }, _ => () }
export func main() -> () ! {IO, AI} { let _ = stepWithStream("", [], [], [], inner); println("two used"); let _ = step("", [], []); println("three used") }
`)
	run := func(engine string) cliResult {
		out, errOut, code := runAilangBin(t, bin, "run", "--policy", policy, engine, file)
		return cliResult{stdout: out, stderr: cliPlace.ReplaceAllString(errOut, ""), exitCode: code}
	}
	vm, ev := run("--strict-bytecode"), run("--evaluator")
	if vm.stdout != ev.stdout || vm.exitCode != ev.exitCode {
		t.Errorf("differs\nVM:        %+v\nevaluator: %+v", vm, ev)
	}
	for _, r := range []cliResult{vm, ev} {
		if r.exitCode != 1 || r.stdout != "inner\ntwo used\n" || !strings.Contains(r.stderr, "E_BUDGET_OPERATOR") {
			t.Errorf("the third AI call must fail with E_BUDGET_OPERATOR: %+v", r)
		}
	}
}

const cliSecretMarker = "MARKER_FAKE_NOT_A_REAL_SECRET_88"

// No output of the command holds a resolved secret, also with --verbose, when
// the program fails, and in a trace.
func TestCLINeverShowsASecret(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake op is a shell script")
	}
	quietProviders(t)
	bin, dir := cliTestBin(t), t.TempDir()
	op := filepath.Join(dir, "bin", "op")
	writeFile(t, op, "#!/bin/sh\necho "+cliSecretMarker+"\n")
	if err := os.Chmod(op, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(op)+string(os.PathListSeparator)+os.Getenv("PATH"))
	writeFile(t, filepath.Join(dir, "vault.ail"), `module vault
import std/secret (secret)
import std/string (length)
import std/io (println)
import std/ai (stepWithStream)
func use(k: string<secret>, n: int) -> int ! {IO} { println("length ${show(length(k))}"); 1 / n }
export func main() -> () ! {IO, Secret, AI} {
  let k = secret("op://Fake/item/field", "a test")
  let _ = stepWithStream("", [{ role: "user", content: k, tool_calls: [], tool_call_id: "", media: [] }], [], [], \c. println(show(use(k, 0))));
  println(show(use(k, length(k) - 32)))
}
`)
	run := func(args ...string) cliResult {
		args = append(append([]string{"run"}, args...), "--caps", "IO,Secret,AI", "--ai-stub", "vault.ail")
		r := runCLIIn(t, bin, t.TempDir(), dir, args...)
		if strings.Contains(r.stdout+r.stderr, cliSecretMarker) {
			t.Errorf("%v shows the secret: %+v", args, r)
		}
		return r
	}
	want := run("--evaluator", "--quiet")
	if want.exitCode != 1 || strings.Count(want.stdout, "length 32\n") != 3 || !strings.Contains(want.stderr, "division by zero") {
		t.Fatalf("the program did not get the secret: %+v", want)
	}
	for _, args := range [][]string{{"--quiet"}, {"--strict-bytecode", "--quiet"}, {"--strict-bytecode", "--verbose"}, {"--verbose"}} {
		got := run(args...)
		if got.stdout != want.stdout || got.exitCode != want.exitCode || !strings.Contains(cliPlace.ReplaceAllString(got.stderr, ""), strings.TrimSpace(want.stderr)) {
			t.Errorf("%v differs\ngot  %+v\nwant %+v", args, got, want)
		}
	}
	for _, args := range [][]string{{"--verbose"}, {"--bytecode"}, {"--evaluator", "--trace-tier", "deep"}, {"--trace-tier", "deep"}} {
		if r := run(append(args, "--emit-trace", "jsonl")...); r.exitCode != 1 || !strings.Contains(r.stdout, `"op_name":"stepWithStream"`) || !strings.Contains(r.stdout, `"engine":"evaluator"`) {
			t.Errorf("%v: want the evaluator's trace: %+v", args, r)
		}
	}
	if r := run("--strict-bytecode", "--emit-trace", "jsonl"); r.exitCode != 1 || !strings.Contains(r.stderr, "M-TRACE-LABEL-AWARE") || strings.Contains(r.stdout+r.stderr, "length") {
		t.Errorf("--strict-bytecode must refuse a trace of a secret: %+v", r)
	}
}
