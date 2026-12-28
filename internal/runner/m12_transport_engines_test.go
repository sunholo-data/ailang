package runner

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/ai"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newInMemoryTransportClient() *http.Client {
	return &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			hdr := make(http.Header)
			switch r.URL.Path {
			case "/v1/echo":
				body, _ := io.ReadAll(r.Body)
				hdr.Set("Content-Type", "application/json")
				hdr.Set("X-Auth-Seen", r.Header.Get("Authorization"))
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader(`{"echo":` + string(body) + `}`)),
				}, nil
			case "/v1/sse":
				hdr.Set("Content-Type", "text/event-stream")
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader("event: delta\ndata: one\n\nevent: delta\ndata: stop\n\nevent: delta\ndata: skipped\n\n")),
				}, nil
			default:
				hdr.Set("Content-Type", "text/plain")
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader("missing")),
				}, nil
			}
		}),
	}
}

func TestM12_SelectEventsFoldAndAITransport_BothEngines(t *testing.T) {
	noProviderKeys(t)
	source := `module m12check
import std/io (println)
import std/result (Result, Ok, Err)
import std/stream (asyncReadStdinLines, selectEventsFold, SourceText, Closed)
import std/ai (AIError)
import std/ai/transport (AIHttpHeader, AIHttpReply, SseFrame, SseEvent, SseLine, FoldStep, Continue, Stop, AIUsageSummary, postJson, postSseFold, reportUsage)

func foldStdin() -> (string, string) ! {Stream} {
  let src = asyncReadStdinLines("in", 1);
  let (acc, reason) = selectEventsFold([src], { idleTimeoutMs: 500, maxDurationMs: 2000 }, "", \acc evt. match evt {
    SourceText(_, line) => if line == "STOP" then ("${acc}|STOP", false) else ("${acc}${line},", true),
    _ => (acc, true)
  });
  (acc, show(reason))
}

func runTransportPure() -> string ! {AI} {
  let r = postJson("", "/echo", "{\"ok\":true}", [{ name: "X-Vendor", value: "v1" }]);
  let j = match r {
    Ok(rep) => "status=${show(rep.status)} body=${rep.body}",
    Err(e) => "err=${e.code}"
  };
  let s = postSseFold("", "/sse", "{}", [], "", \acc fr. match fr {
    SseEvent(ev) => if ev.data == "stop" then Ok(Stop("${acc}${ev.data}")) else Ok(Continue("${acc}${ev.data}+")),
    SseLine(ln) => Ok(Continue("${acc}${ln}"))
  });
  let sv = match s {
    Ok(v) => v,
    Err(e) => "err=${e.code}"
  };
  let _ = reportUsage({
    model: "gpt-6-luna",
    input_tokens: 11,
    output_tokens: 7,
    reasoning_tokens: 3,
    cache_read_input_tokens: 2,
    cache_creation_input_tokens: 1,
    finish_reason: "stop"
  });
  "${j}|sse=${sv}"
}

func runTransportEffectful() -> string ! {AI, IO} {
  let s = postSseFold("", "/sse", "{}", [], "", \acc fr. match fr {
    SseEvent(ev) => {
      println("frame:${ev.event_type}:${ev.data}");
      if ev.data == "stop" then Ok(Stop("${acc}${ev.data}")) else Ok(Continue("${acc}${ev.data}+"))
    },
    SseLine(ln) => Ok(Continue("${acc}${ln}"))
  });
  match s { Ok(v) => v, Err(e) => "err=${e.code}" }
}

func zeroUsageOnly() -> () ! {AI @limit=0} {
  reportUsage({
    model: "m",
    input_tokens: 1,
    output_tokens: 2,
    reasoning_tokens: 0,
    cache_read_input_tokens: 0,
    cache_creation_input_tokens: 0,
    finish_reason: "stop"
  })
}

export func main() -> () ! {IO, Stream, AI} {
  let (facc, freason) = foldStdin();
  println("fold=${facc}|reason=${freason}");
  println(runTransportPure());
  println("eff=${runTransportEffectful()}");
  zeroUsageOnly();
  println("usage_ok=true")
}
`
	file := filepath.Join(t.TempDir(), "m12check.ail")
	if err := os.WriteFile(file, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(opts Options) (engineRun, *effects.AIUsageSummary) {
		in, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.WriteString("a\nb\nSTOP\nc\n")
		_ = w.Close()
		defer in.Close()
		oldStdin := os.Stdin
		os.Stdin = in
		defer func() { os.Stdin = oldStdin }()

		var aiCtx *effects.AIContext
		opts.Filename = file
		opts.Entry = "main"
		opts.Caps = "IO,Stream,AI"
		opts.ArgsJSON = "null"
		opts.Quiet = true
		opts.AIHandler = func(ctx *effects.EffContext, _ *ai.AIRoutingPolicy, _ *ai.Attribution) error {
			aiCtx = effects.NewAIContext(effects.NewStubAIHandler()).
				WithPrimaryProvider("openai").
				WithPrimaryTransport(&ai.TransportTarget{
					Provider:   "openai",
					BaseURL:    "https://mock.local/v1",
					HTTPClient: newInMemoryTransportClient(),
					AuthHeaders: func() (http.Header, error) {
						return http.Header{"Authorization": []string{"Bearer host-secret"}}, nil
					},
				})
			ctx.AI = aiCtx
			return nil
		}
		res := runWithDefault(t, true, opts)
		var usage *effects.AIUsageSummary
		if aiCtx != nil {
			usage = aiCtx.LastReportedUsage()
		}
		return res, usage
	}

	vmRes, vmUsage := run(Options{BytecodeMode: true, StrictBytecode: true})
	evRes, evUsage := run(Options{Evaluator: true})

	if vmRes.code != 0 || evRes.code != 0 {
		t.Fatalf("nonzero exit:\nVM (%d): %s\n%s\nEV (%d): %s\n%s",
			vmRes.code, vmRes.out, vmRes.errOut, evRes.code, evRes.out, evRes.errOut)
	}
	if vmRes.out != evRes.out {
		t.Fatalf("output mismatch:\nVM:\n%s\nEV:\n%s", vmRes.out, evRes.out)
	}
	for _, want := range []string{
		"fold=a,b,|STOP|reason=HandlerStopped",
		`status=200 body={"echo":{"ok":true}}|sse=one+stop`,
		"frame:delta:one\nframe:delta:stop\n",
		"eff=one+stop",
		"usage_ok=true",
	} {
		if !strings.Contains(vmRes.out, want) {
			t.Errorf("missing %q in output:\n%s", want, vmRes.out)
		}
	}
	if vmUsage == nil || vmUsage.Model != "m" || vmUsage.InputTokens != 1 || evUsage == nil || evUsage.Model != "m" {
		t.Errorf("unexpected LastReportedUsage: vm=%+v ev=%+v", vmUsage, evUsage)
	}
}
