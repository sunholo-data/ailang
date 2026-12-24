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
	ai.GlobalProviderRegistry.Reset()
	defer ai.GlobalProviderRegistry.Reset()
	good := newOpenAISSEServer(t, nil)
	defer good.Close()
	refuses := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	defer refuses.Close()
	registerOpenAITestProvider(t, "good", good.URL, "")
	registerOpenAITestProvider(t, "refuses", refuses.URL, "")

	file := filepath.Join(t.TempDir(), "callstreams.ail")
	if err := os.WriteFile(file, []byte(callStreamProgram), 0o600); err != nil {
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
			o.Stream = runner.StreamOptions{AllowHTTP: true, AllowLocalhost: true, IdleTimeout: "3s", MaxDuration: "10s"}
		}
		r.errOut = captureStderr(t, func() {
			r.out = captureStdout(t, func() { r.code = runner.Run(context.Background(), o) })
		})
		r.out, r.errOut = noise.ReplaceAllString(r.out, ""), noise.ReplaceAllString(r.errOut, "")
		return r
	}
	const all = "IO,AI,Net,Stream"
	for _, tc := range []struct{ name, entry, caps, trace, want string }{
		{"output", "main", all, "", `Ok("Hello world")`},
		{"trace", "main", all, "jsonl", `"op_name":"streamCall"`},
		{"budget", "limited", all, "", "effect 'AI' budget exhausted: semantic limit=1, used=1"},
		{"no AI", "main", "IO,Net,Stream", "", "'AI' requires capability"},
		{"no Net", "main", "IO,AI,Stream", "", "'Net' requires capability"},
		{"no Stream", "main", "IO,AI,Net", "", "'Stream' requires capability"},
	} {
		vm := run(runner.Options{BytecodeMode: true, StrictBytecode: true}, tc.entry, tc.caps, tc.trace)
		ev := run(runner.Options{Evaluator: true}, tc.entry, tc.caps, tc.trace)
		if vm != ev {
			t.Errorf("%s differs\nVM:        %+v\nevaluator: %+v", tc.name, vm, ev)
		}
		if !strings.Contains(vm.out+vm.errOut, tc.want) {
			t.Errorf("%s: no %q in %+v", tc.name, tc.want, vm)
		}
	}
}
