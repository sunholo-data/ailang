package effects_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/runner"
)

// std/web on the VM (M-VM-FULL-COVERAGE, package E). The address of its backend
// is private to internal/effects, so this program is here and not with the
// others of the package in internal/runner. An external test package may import
// the runner.

const webKeyMarker = "sk-ollama-MARKER-not-a-real-key-5b1e"

const webProgram = `module webprogram
import std/web (webSearch, webFetch)
import std/net (NetError, Transport, DisallowedHost)
import std/io (println)

export func search(q: string) -> () ! {IO, Net} = match webSearch(q, 3) { Ok(rs) => println(show(rs)), Err(Transport(m)) => println("transport ${m}"), Err(e) => println("other ${show(e)}") }
export func fetch(u: string) -> () ! {IO, Net} = match webFetch(u) { Ok(p) => println("${p.title}: ${show(p.links)} ${p.content}"), Err(DisallowedHost(h)) => println("not allowed ${h}"), Err(e) => println(show(e)) }
export func tooMany(q: string) -> () ! {IO, Net} { println("before"); println(show(webSearch(q, 99))) }
func two(q: string) -> () ! {IO, Net @limit=1} { search(q); search(q) }
export func limited(q: string) -> () ! {IO, Net} { two(q); println("after") }
`

func captured(t *testing.T, run func() int) (code int, out, errOut string) {
	t.Helper()
	read := func(f **os.File) func() string {
		old := *f
		tmp, err := os.Create(filepath.Join(t.TempDir(), "stream"))
		if err != nil {
			t.Fatal(err)
		}
		*f = tmp
		return func() string {
			*f = old
			defer tmp.Close()
			data, err := os.ReadFile(tmp.Name())
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
	}
	stdout, stderr := read(&os.Stdout), read(&os.Stderr)
	defer func() { out, errOut = stdout(), stderr() }()
	return run(), "", ""
}

func TestWebMatchesOnBothEngines(t *testing.T) {
	t.Setenv(config.EnvOllamaAPIKey, webKeyMarker)
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sent = append(sent, r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(body))
		switch {
		case strings.Contains(string(body), "refuse"):
			http.Error(w, "key "+webKeyMarker+" refused", http.StatusUnauthorized)
		case strings.Contains(string(body), "garbage"):
			fmt.Fprint(w, "{")
		case r.URL.Path == "/api/web_search":
			fmt.Fprint(w, `{"results":[{"title":"Ä","url":"https://a.example","content":"one"},{"title":"","url":"","content":""}]}`)
		default:
			fmt.Fprint(w, `{"title":"Page","content":"text","links":["https://b.example"]}`)
		}
	}))
	defer srv.Close()
	defer effects.SetWebBaseURL(srv.URL)()
	file := filepath.Join(t.TempDir(), "webprogram.ail")
	if err := os.WriteFile(file, []byte(webProgram), 0o600); err != nil {
		t.Fatal(err)
	}
	noise := regexp.MustCompile(`,?"(timestamp_ns|duration_ns)":\d+|,?"(trace_id|span_id|parent_span_id)":"[^"]*"|,"engine":"[a-z]+","engine_reason":"[^"]*"|WARNING MOD010.*\n.*Auto-relaxed.*\n`)
	place := regexp.MustCompile(` \(in [^()]* at [^()]*\)`)
	type result struct {
		code              int
		out, errOut, sent string
	}
	run := func(o runner.Options) result {
		sent = nil
		o.Filename, o.RelaxModules, o.Quiet, o.Print = file, true, true, true
		var r result
		r.code, r.out, r.errOut = captured(t, func() int { return runner.Run(context.Background(), o) })
		if strings.Contains(r.out+r.errOut, webKeyMarker) {
			t.Errorf("%s shows the key:\n%s%s", o.Entry, r.out, r.errOut)
		}
		r.out, r.errOut = noise.ReplaceAllString(r.out, ""), place.ReplaceAllString(noise.ReplaceAllString(r.errOut, ""), "")
		r.sent = strings.Join(sent, "\n")
		return r
	}
	for _, tc := range []struct {
		entry, arg, want, caps, hosts string
		code, sent                    int
	}{
		{entry: "search", arg: "ailang", want: `[{content: "one", title: "Ä", url: "https://a.example"}`, sent: 1},
		{entry: "fetch", arg: "https://c.example", want: `Page: ["https://b.example"] text`, sent: 1},
		{entry: "search", arg: "refuse", want: "backend returned HTTP 401", sent: 1},
		{entry: "fetch", arg: "garbage", want: "malformed fetch response", sent: 1},
		{entry: "fetch", arg: "x", hosts: "ollama.com", want: "not allowed 127.0.0.1"},
		{entry: "search", arg: "", want: "query must not be empty", code: 1},
		{entry: "tooMany", arg: "x", want: "max must be 1..10, got 99", code: 1},
		{entry: "limited", arg: "x", want: "'Net' budget exhausted: semantic limit=1, used=1", code: 1, sent: 1},
		{entry: "search", arg: "x", caps: "IO", want: "'Net' requires capability", code: 1},
	} {
		for _, trace := range []string{"", "jsonl"} {
			o := runner.Options{Entry: tc.entry, ArgsJSON: fmt.Sprintf("%q", tc.arg), Caps: "IO,Net", EmitTrace: trace, BudgetReport: "json"}
			if tc.caps != "" {
				o.Caps = tc.caps
			}
			o.Net = runner.NetOptions{AllowHTTP: true, AllowLocalhost: true, AllowDomains: tc.hosts}
			vm, ev := o, o
			vm.BytecodeMode, vm.StrictBytecode, ev.Evaluator = true, true, true
			got, want := run(vm), run(ev)
			if got != want {
				t.Errorf("%s(%q) trace %q differs\nVM:        %+v\nevaluator: %+v", tc.entry, tc.arg, trace, got, want)
			}
			if got.code != tc.code || !strings.Contains(got.out+got.errOut, tc.want) || strings.Count(got.sent, webKeyMarker) != tc.sent {
				t.Errorf("%s(%q) trace %q: want exit %d, %q and %d requests, got %+v", tc.entry, tc.arg, trace, tc.code, tc.want, tc.sent, got)
			}
		}
	}
}
