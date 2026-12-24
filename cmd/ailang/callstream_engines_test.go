package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/runner"
	"github.com/sunholo-data/ailang/pkg/ai"
)

const callStreamProgram = `module callstreams
import std/io (println)
import std/ai/streaming (callStream)

func ask(provider: string) -> string ! {AI, Net, Stream} = show(callStream(provider, "m", "[{\"role\":\"user\",\"content\":\"hi\"}]"))
export func main() -> () ! {IO, AI, Net, Stream} { println(ask("good")); println(ask("refuses")); println(ask("none")) }
func two() -> () ! {AI @limit=1, Net, Stream} { let a = ask("good"); let b = ask("good"); () }
export func limited() -> () ! {IO, AI, Net, Stream} { println("before"); two(); println("after") }
`

// std/ai/streaming.callStream needs three capabilities. Its operation is
// registered here, not in internal/effects, so its program is here too; the
// other AI builtins are in internal/runner/effect_builtins_engines_test.go.
func TestAICallStreamMatchesOnBothEngines(t *testing.T) {
	streamTestProviders(t)
	const all = "IO,AI,Net,Stream"
	matchEngines(t, callStreamProgram, []engineCase{
		{name: "output", entry: "main", caps: all, want: `Ok("Hello world")`},
		{name: "trace", entry: "main", caps: all, trace: "jsonl", want: `"op_name":"streamCall"`},
		{name: "budget", entry: "limited", caps: all, want: "effect 'AI' budget exhausted: semantic limit=1, used=1"},
		{name: "no AI", entry: "main", caps: "IO,Net,Stream", want: "'AI' requires capability"},
		{name: "no Net", entry: "main", caps: "IO,AI,Stream", want: "'Net' requires capability"},
		{name: "no Stream", entry: "main", caps: "IO,AI,Net", want: "'Stream' requires capability"},
	})
}

const streamCallProgram = `module streamcalls
import std/io (println)
import std/ai/streaming (openaiCompatStream, anthropicStream, onEvent, runEventLoop, disconnect)
import std/stream (StreamEvent, StreamConn, SSEData, Closed, StreamErrorKind, ConnectionFailed)
import std/result (Result, Ok, Err)

func open(provider: string) -> Result[StreamConn, StreamErrorKind] ! {AI, Net, Stream} = openaiCompatStream(provider, "m", "[{\"role\":\"user\",\"content\":\"hi\"}]")
func ask(provider: string) -> string ! {AI, Net, Stream} = match open(provider) { Ok(_) => "open", Err(ConnectionFailed(m)) => "failed ${m}", Err(e) => show(e) }
export func opens() -> () ! {IO, AI, Net, Stream} { println(ask("good")); println(ask("refuses")); println(ask("none")); println(show(anthropicStream("good", "m", "not json"))) }
func two() -> () ! {AI @limit=1, Net, Stream} { let a = ask("good"); let b = ask("good"); () }
export func limited() -> () ! {IO, AI, Net, Stream} { println("before"); two(); println("after") }
func handler(e: StreamEvent) -> bool ! {IO} = match e { SSEData(_, data) => if data == "[DONE]" then false else { println(data); true }, Closed(_, _) => false, _ => true }
export func main() -> () ! {IO, AI, Net, Stream} = match open("good") { Ok(conn) => { onEvent(conn, handler); runEventLoop(conn); disconnect(conn); println("done") }, Err(e) => println(show(e)) }
`

// The connection _ai_stream_call returns is opened on the VM and works in
// std/stream, whichever engine runs that.
func TestAIStreamCallMatchesOnBothEngines(t *testing.T) {
	streamTestProviders(t)
	const all = "IO,AI,Net,Stream"
	matchEngines(t, streamCallProgram, []engineCase{
		{name: "opens", entry: "opens", caps: all, want: "open\n"},
		{name: "not registered", entry: "opens", caps: all, want: "ProviderNotFound"},
		{name: "trace", entry: "opens", caps: all, trace: "jsonl", want: `"op_name":"streamCall"`},
		{name: "budget", entry: "limited", caps: all, want: "effect 'AI' budget exhausted: semantic limit=1, used=1"},
		{name: "no AI", entry: "opens", caps: "IO,Net,Stream", want: "'AI' requires capability"},
		{name: "no Net", entry: "opens", caps: "IO,AI,Stream", want: "'Net' requires capability"},
		{name: "no Stream", entry: "opens", caps: "IO,AI,Net", want: "'Stream' requires capability"},
		{name: "event loop", entry: "main", caps: all, crosses: true, want: `{"choices":[{"delta":{"content":" world"}}]}` + "\ndone"},
	})
}

type engineCase struct {
	name, entry, caps, trace, want string
	crosses                        bool // the program may use the evaluator for a function
}

func streamTestProviders(t *testing.T) {
	t.Helper()
	ai.GlobalProviderRegistry.Reset()
	t.Cleanup(ai.GlobalProviderRegistry.Reset)
	good := newOpenAISSEServer(t, nil)
	t.Cleanup(good.Close)
	refuses := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	t.Cleanup(refuses.Close)
	registerOpenAITestProvider(t, "good", good.URL, "")
	registerOpenAITestProvider(t, "refuses", refuses.URL, "")
}

// matchEngines runs every case on the VM and on the evaluator.
func matchEngines(t *testing.T, program string, cases []engineCase) {
	t.Helper()
	name, _, _ := strings.Cut(strings.TrimPrefix(program, "module "), "\n")
	file := filepath.Join(t.TempDir(), name+".ail")
	if err := os.WriteFile(file, []byte(program), 0o600); err != nil {
		t.Fatal(err)
	}
	noise := regexp.MustCompile(`,?"(timestamp_ns|duration_ns)":\d+|,?"(trace_id|span_id|parent_span_id)":"[^"]*"|,"engine":"[a-z]+","engine_reason":"[^"]*"| \(in [^()]* at [^()]*\)|WARNING MOD010.*\n.*Auto-relaxed.*\n`)
	type result struct {
		code        int
		out, errOut string
	}
	run := func(o runner.Options, entry, caps, trace string) (r result) {
		o.Filename, o.Entry, o.Caps, o.EmitTrace = file, entry, caps, trace
		o.ArgsJSON, o.Quiet, o.RelaxModules, o.Print = "null", true, true, true
		if strings.Contains(caps, "Stream") {
			o.Stream = runner.StreamOptions{AllowHTTP: true, AllowLocalhost: true, IdleTimeout: "60s", MaxDuration: "120s"}
		}
		r.errOut = captureStderr(t, func() {
			r.out = captureStdout(t, func() { r.code = runner.Run(context.Background(), o) })
		})
		r.out, r.errOut = noise.ReplaceAllString(r.out, ""), noise.ReplaceAllString(r.errOut, "")
		return r
	}
	for _, tc := range cases {
		onVM := runner.Options{BytecodeMode: true, StrictBytecode: true}
		if tc.crosses {
			onVM = runner.Options{} // the default: the VM, and no warning about functions that cross
		}
		vm := run(onVM, tc.entry, tc.caps, tc.trace)
		ev := run(runner.Options{Evaluator: true}, tc.entry, tc.caps, tc.trace)
		if vm != ev {
			t.Errorf("%s differs\nVM:        %+v\nevaluator: %+v", tc.name, vm, ev)
		}
		if !strings.Contains(vm.out+vm.errOut, tc.want) {
			t.Errorf("%s: no %q in %+v", tc.name, tc.want, vm)
		}
	}
}
