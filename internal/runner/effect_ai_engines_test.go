package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	ailtrace "github.com/sunholo-data/ailang/internal/trace"
	"github.com/sunholo-data/ailang/pkg/ai"
)

// M-VM-FULL-COVERAGE, package E: AI steps, streams and media, and HTTP requests
// with options. Each program runs on the VM (--strict-bytecode) and on the
// evaluator. Output, errors, exit code, trace, budget use and what the provider
// received must match. The provider is a script in this file and the web server
// is local. Secrets are in secret_engines_test.go, std/web in
// internal/effects/web_engines_test.go, and _ai_stream_call in
// cmd/ailang/callstream_engines_test.go.

// scriptedAI answers by the model's name and records every request.
type scriptedAI struct {
	*effects.StubAIHandler
	requests []string
	route    *ailtrace.ResolvedRoute
}

func (h *scriptedAI) LastRoutingMetadata() *ailtrace.ResolvedRoute { return h.route }

func (h *scriptedAI) reply(op, model string, onChunk func(ai.StreamChunk), rest ...any) (*ai.Response, error) {
	request, err := json.Marshal(rest)
	if err != nil {
		return nil, err
	}
	h.requests = append(h.requests, op+" "+model+" "+string(request))
	h.route = &ailtrace.ResolvedRoute{RequestedModel: model, ResolvedModel: model + "-1", PromptTokens: 11, CompletionTokens: 7, CachedTokens: 5, CostUSD: "0.0123"}
	send := func(chunks ...ai.StreamChunk) {
		if onChunk != nil {
			for _, c := range chunks {
				onChunk(c)
			}
		}
	}
	usage := ai.StreamUsage{InputTokens: 11, OutputTokens: 7, ReasoningTokens: 3, CacheReadInputTokens: 5, CacheCreationInputTokens: 2}
	switch model {
	case "long":
		return nil, ai.NewAIError(ai.CodeContextLength, "too many tokens", false)
	case "busy":
		return nil, ai.NewAIError(ai.CodeRateLimit, "slow down", true)
	case "odd":
		return nil, errors.New("something else")
	case "cut": // the stream breaks off after two chunks
		send(ai.StreamThinkingDelta{Text: "hm"}, ai.StreamContentDelta{Text: "par"})
		return nil, ai.NewAIError(ai.CodeConnectionFailed, "stream ended early", true)
	}
	resp := &ai.Response{Text: "Hällo", FinishReason: "stop", Model: model, InputTokens: 11, OutputTokens: 7, ReasonTokens: 3, CacheReadInputTokens: 5, CacheCreationInputTokens: 2}
	if model == "tools" {
		resp.Text, resp.FinishReason = "", "tool_calls"
		resp.ToolCalls = []ai.ToolCall{{ID: "c1", Name: "add", Arguments: `{"a":1}`}, {ID: "c2", Name: "sub", Arguments: `{}`}}
	}
	send(ai.StreamThinkingDelta{Text: "hm"}, ai.StreamContentDelta{Text: "Häl"}, ai.StreamContentDelta{Text: "lo"}, usage)
	return resp, nil
}

func (h *scriptedAI) Step(model string, m []ai.Message, t []ai.ToolSchema) (*ai.Response, error) {
	return h.reply("step", model, nil, m, t)
}
func (h *scriptedAI) StepWithCache(model string, m []ai.Message, t []ai.ToolSchema, c []ai.CacheBreakpoint) (*ai.Response, error) {
	return h.reply("cache", model, nil, m, t, c)
}
func (h *scriptedAI) StepWithOptions(model string, m []ai.Message, t []ai.ToolSchema, c []ai.CacheBreakpoint, o ai.StepOptions) (*ai.Response, error) {
	return h.reply("options", model, nil, m, t, c, o)
}
func (h *scriptedAI) StepWithStream(model string, m []ai.Message, t []ai.ToolSchema, c []ai.CacheBreakpoint, on func(ai.StreamChunk)) (*ai.Response, error) {
	return h.reply("stream", model, on, m, t, c)
}
func (h *scriptedAI) StepWithStreamOptions(model string, m []ai.Message, t []ai.ToolSchema, c []ai.CacheBreakpoint, o ai.StepOptions, on func(ai.StreamChunk)) (*ai.Response, error) {
	return h.reply("streamOptions", model, on, m, t, c, o)
}
func (h *scriptedAI) CallMediaResult(prompt string, media []ai.MediaPart, options string) (*ai.Response, error) {
	return h.reply("media", prompt, nil, media, options)
}

const aiPreamble = `import std/ai (step, stepWithCache, stepWithOptions, stepWithUsage, stepWithStream, stepWithStreamRecorded, stepWithStreamOptions, stepWithStreamOptionsRecorded, callMediaResult, runTools, Message, ToolCall, ToolSchema, MediaPart, Image, File, StreamChunk, ContentDelta, ThinkingDelta, Usage, AIStreamEvent, TextDelta, ReasonDelta, UsageDetail)
import std/result (Result, Ok, Err)
import std/io (exit)
import std/net (httpRequestWith, httpRequestBytesWith, Transport)
import std/bytes (fromString)
import std/list (map)

type Seen = Kept(string, StreamChunk) | Lost
pure func user(text: string) -> Message = { role: "user", content: text, tool_calls: [], tool_call_id: "", media: [] }
pure func talk() -> [Message] = [{ role: "system", content: "be brief", tool_calls: [], tool_call_id: "", media: [] },
  { role: "user", content: "add 1 — ünïcode", tool_calls: [], tool_call_id: "", media: [Image({ source: "iVBORw0KGgo=", mime: "image/png", resolution: "low" })] },
  { role: "assistant", content: "", tool_calls: [{ id: "c0", name: "add", arguments: "{}" }], tool_call_id: "", media: [] },
  { role: "tool", content: "2", tool_calls: [], tool_call_id: "c0", media: [] }]
pure func adder() -> [ToolSchema] = [{ name: "add", description: "adds", parameters: "{\"type\":\"object\"}" }]
pure func chunkText(c: StreamChunk) -> string = match c { ContentDelta(s) => "text ${s}", ThinkingDelta(s) => "thought ${s}", Usage(u) => "usage ${show(u.output_tokens)}/${show(u.cache_read_input_tokens)}" }
pure func eventText(e: AIStreamEvent) -> string = match e { TextDelta(s) => "text ${s}", ReasonDelta(s) => "thought ${s}", UsageDetail(u) => "usage ${show(u.reasoning_tokens)}" }
func say(c: StreamChunk) -> () ! {IO} = println(chunkText(c))
func sayEvent(e: AIStreamEvent) -> () ! {IO} = println(eventText(e))
func stopAt(c: StreamChunk) -> () ! {IO} = match c { ContentDelta(s) => { println("stopping"); exit(7) }, _ => println(chunkText(c)) }
func breakAt(c: StreamChunk) -> () ! {IO} = match c { ContentDelta(s) => { println("dividing"); println(show(1 / (length(s) - length(s)))) }, _ => println(chunkText(c)) }
func once(c: StreamChunk) -> () ! {IO @limit=0} = println(chunkText(c))
pure func deep(n: int) -> int = if n == 0 then 0 else 1 + deep(n - 1)
func digs(c: StreamChunk) -> () ! {IO} = println(show(deep(1000000)))
func nested(c: StreamChunk) -> () ! {AI, IO} = match c { ContentDelta(s) => { let _ = stepWithStream("inner", [user(s)], [], [], say); () }, _ => () }
pure func code[a](r: Result[a, { code: string, message: string, retryable: bool }]) -> string = match r {
  Ok(_) => "ok", Err(e) => if e.code == "ContextLength" then "shorten: ${e.message}" else if e.retryable then "retry ${e.code}" else "give up: ${e.code} ${e.message}" }
`

// httpTimedOut finds Go's text for a timeout, which depends on what notices it first.
var httpTimedOut = regexp.MustCompile(`(/never\\+": )[^\\]*`)

type hostProgram struct {
	name    string
	uses    []string
	effects string // the row without IO
	body    string // main's body
	want    string // must be in the output or the error
	code    int
}

const errorCalls = `println(code(step(MODEL, [user("x")], []))); println(code(stepWithCache(MODEL, [user("x")], [], []))); println(code(stepWithOptions(MODEL, [user("x")], [], [], ""))); println(code(stepWithUsage(MODEL, [user("x")], [], [], ""))); println(code(stepWithStream(MODEL, [user("x")], [], [], say))); println(code(stepWithStreamOptions(MODEL, [user("x")], [], [], "", sayEvent))); println(show(stepWithStreamRecorded(MODEL, [user("x")], [], [], say))); println(show(stepWithStreamOptionsRecorded(MODEL, [user("x")], [], [], "", sayEvent))); println(code(callMediaResult(MODEL, [], "")))`

var aiSteps = []string{"ai_step", "ai_step_with_cache", "ai_step_with_options", "ai_step_with_usage", "ai_step_with_stream", "ai_step_with_stream_options", "ai_step_with_stream_recorded", "ai_step_with_stream_options_recorded", "ai_call_media_result"}

var hostPrograms = []hostProgram{
	{name: "step", uses: []string{"ai_step"}, effects: "AI", want: `finish_reason: "stop"`,
		body: `println(show(step("m", talk(), adder()))); println(show(step("tools", talk(), adder())))`},
	{name: "cache", uses: []string{"ai_step_with_cache"}, effects: "AI", want: "cache_read_input_tokens: 5",
		body: `println(show(stepWithCache("m", talk(), adder(), [{ position: "system", ttl: "5m" }])))`},
	{name: "options", uses: []string{"ai_step_with_options", "ai_step_with_usage"}, effects: "AI", want: "reasoning_tokens: 3",
		body: `println(show(stepWithOptions("m", talk(), [], [], "{\"reasoning_effort\":\"high\"}"))); println(show(stepWithUsage("m", talk(), [], [], "{\"max_output_tokens\":9}"))); println(show(stepWithUsage("m", [], [], [], "{\"no\":1}")))`},
	{name: "stream", uses: []string{"ai_step_with_stream"}, effects: "AI", want: "thought hm\ntext Häl\ntext lo\nusage 7/5\nOk(",
		body: `let r = stepWithStream("m", talk(), adder(), [], say); println(show(r))`},
	{name: "streamClosure", uses: []string{"ai_step_with_stream"}, effects: "AI", want: "1:hm",
		body: `let tag = show(length("x")); let r = stepWithStream("tools", [user("x")], [], [], \c. match c { ThinkingDelta(s) => println("${tag}:${s}"), _ => () }); println(show(r))`},
	{name: "recorded", uses: []string{"ai_step_with_stream_recorded"}, effects: "AI", want: `Kept("text Häl", ContentDelta("Häl"))`,
		body: `let r = stepWithStreamRecorded("m", talk(), [], [], say); println(show(r)); println(show(map(\c. Kept(chunkText(c), c), r.chunks))); println(show(r.chunks == [ContentDelta("x")]))`},
	{name: "streamOptions", uses: []string{"ai_step_with_stream_options", "ai_step_with_stream_options_recorded"}, effects: "AI", want: "usage 3",
		body: `println(show(stepWithStreamOptions("m", talk(), [], [], "{\"max_output_tokens\":4}", sayEvent))); let r = stepWithStreamOptionsRecorded("m", [], adder(), [], "", sayEvent); println(show(r)); println(show(map(eventText, r.events)))`},
	{name: "media", uses: []string{"ai_call_media_result"}, effects: "AI", want: "output_tokens: 7",
		body: `println(show(callMediaResult("look", [Image({ source: "iVBORw0KGgo=", mime: "image/png", resolution: "" }), File({ uri: "gs://b/v.mp4", mime: "video/mp4", resolution: "low", options: "{\"fps\":1}" })], ""))); println(show(callMediaResult("look", [File({ uri: "", mime: "", resolution: "", options: "" })], "")))`},
	{name: "runTools", uses: []string{"ai_step"}, effects: "AI", want: "step budget exhausted",
		body: `println(show(runTools("tools", [user("go")], adder(), \c. "did ${c.name} ${c.arguments}", 3)))`},

	{name: "tooLong", uses: aiSteps, effects: "AI", want: "shorten: too many tokens", body: strings.ReplaceAll(errorCalls, "MODEL", `"long"`)},
	{name: "rateLimit", uses: aiSteps, effects: "AI", want: "retry RateLimit", body: strings.ReplaceAll(errorCalls, "MODEL", `"busy"`)},
	{name: "otherError", uses: aiSteps, effects: "AI", want: "retry Internal", body: strings.ReplaceAll(errorCalls, "MODEL", `"odd"`)},
	{name: "brokenStream", uses: aiSteps, effects: "AI", want: "retry ConnectionFailed", body: strings.ReplaceAll(errorCalls, "MODEL", `"cut"`)},

	{name: "callbackExits", uses: []string{"ai_step_with_stream"}, effects: "AI", want: "thought hm\nstopping\n", code: 7,
		body: `let _ = stepWithStream("m", [], [], [], stopAt); println("not reached")`},
	// The host records a failed callback in the trace and goes on with the stream.
	{name: "callbackFails", uses: []string{"ai_step_with_stream", "ai_step_with_stream_recorded"}, effects: "AI", want: "dividing\nusage 7/5\nok\nthought hm\ndividing\n{chunks: [",
		body: `println(code(stepWithStream("m", [], [], [], breakAt))); println(show(stepWithStreamRecorded("cut", [], [], [], breakAt))); println("after")`},
	{name: "callbackOverBudget", uses: []string{"ai_step_with_stream"}, effects: "AI", want: "ok\nafter",
		body: `println(code(stepWithStream("m", [], [], [], once))); println("after")`},
	{name: "callbackTooDeep", uses: []string{"ai_step_with_stream"}, effects: "AI", want: "ok\nafter 100",
		body: `println(code(stepWithStream("m", [], [], [], digs))); println("after ${show(deep(100))}")`},
	{name: "callbackStreams", uses: []string{"ai_step_with_stream"}, effects: "AI", want: "text Häl\ntext lo",
		body: `println(code(stepWithStream("m", [], [], [], nested)))`},

	{name: "httpWith", uses: []string{"net_httpRequestWith"}, effects: "Net", want: "POST /echo [1] body",
		body: `println(show(httpRequestWith("POST", "URL/echo", [{ name: "X-One", value: "1" }], "body", { timeoutMs: 20000 }))); println(show(httpRequestWith("GET", "URL/gone", [], "", { timeoutMs: 20000 })))`},
	{name: "httpBytesWith", uses: []string{"net_httpRequestBytesWith"}, effects: "Net", want: "PUT /echo [] raw",
		body: `println(show(httpRequestBytesWith("PUT", "URL/echo", [], fromString("raw"), { timeoutMs: 20000 })))`},
	{name: "httpErrors", uses: []string{"net_httpRequestWith", "net_httpRequestBytesWith"}, effects: "Net", want: "timeoutMs",
		body: `println(show(httpRequestWith("GET", "URL/echo", [], "", { timeoutMs: 0 }))); println(show(httpRequestBytesWith("GET", "URL/echo", [], fromString(""), { timeoutMs: 0 - 1 }))); println(show(httpRequestWith("GET", "http://blocked.example/", [], "", { timeoutMs: 20000 }))); println(show(httpRequestWith("GET", "URL/echo", [{ name: "Host", value: "x" }], "", { timeoutMs: 20000 }))); println(show(httpRequestWith("GET", "URL/big", [], "", { timeoutMs: 20000 })))`},
	// Go words a timeout in two ways, so the message is not compared.
	{name: "httpTimeout", uses: []string{"net_httpRequestWith", "net_httpRequestBytesWith"}, effects: "Net", want: "no answer\nno answer",
		body: `println(match httpRequestWith("GET", "URL/never", [], "", { timeoutMs: 30 }) { Err(Transport(_)) => "no answer", _ => "?" }); println(match httpRequestBytesWith("GET", "URL/never", [], fromString(""), { timeoutMs: 30 }) { Err(Transport(_)) => "no answer", _ => "?" })`},
}

func (p hostProgram) source(url string) string {
	body := strings.ReplaceAll(p.body, "URL", url)
	return fmt.Sprintf(`module hostprogram
import std/io (println)
import std/string (length)
%s
export func main() -> () ! {IO, %s} { %s }
func budget() -> () ! {IO, %s @limit=0} { %s }
export func limited() -> () ! {IO, %s} { println("before"); budget(); println("after") }
`, aiPreamble, p.effects, body, p.effects, body, p.effects)
}

type hostRun struct {
	engineRun
	requests string // what the AI provider received
}

var localPort = regexp.MustCompile(`127\.0\.0\.1:\d+`)

func runHost(t *testing.T, source string, opts Options) hostRun {
	t.Helper()
	opts.Filename = filepath.Join(t.TempDir(), "hostprogram.ail")
	if err := os.WriteFile(opts.Filename, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	script := &scriptedAI{StubAIHandler: effects.NewStubAIHandler()}
	opts.ArgsJSON, opts.Quiet = "null", true
	opts.AIHandler = func(ctx *effects.EffContext, _ *ai.AIRoutingPolicy, _ *ai.Attribution) error {
		ctx.AI = effects.NewAIContext(script)
		return nil
	}
	if strings.Contains(opts.Caps, "Net") {
		opts.Net = NetOptions{AllowHTTP: true, AllowLocalhost: true, AllowDomains: "127.0.0.1", MaxBytes: "1000"}
	}
	r := hostRun{engineRun: runWithDefault(t, true, opts), requests: strings.Join(script.requests, "\n")}
	for _, s := range []*string{&r.out, &r.errOut} {
		*s = hideDir(*s, filepath.Dir(opts.Filename))
		*s = localPort.ReplaceAllString(traceNoise.ReplaceAllString(*s, ""), "HOST")
		*s = httpTimedOut.ReplaceAllString(*s, "${1}TIMEOUT")
	}
	// Only an error message may say where the VM stopped, not output or trace.
	r.errOut = vmErrorPlace.ReplaceAllString(r.errOut, "")
	return r
}

func TestAIAndHTTPBuiltinsMatchOnBothEngines(t *testing.T) {
	noProviderKeys(t)
	finished := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", "today")
		switch r.URL.Path {
		case "/gone":
			w.WriteHeader(http.StatusGone)
		case "/big":
			fmt.Fprint(w, strings.Repeat("x", 2000))
		case "/never":
			select {
			case <-r.Context().Done():
			case <-finished:
			}
		default:
			buf := make([]byte, 100)
			n, _ := r.Body.Read(buf)
			fmt.Fprintf(w, "%s %s %v %s", r.Method, r.URL.Path, r.Header["X-One"], buf[:n])
		}
	}))
	defer srv.Close()
	defer close(finished)

	for _, p := range hostPrograms {
		t.Run(p.name, func(t *testing.T) {
			source := p.source(srv.URL)
			same := func(what string, set func(*Options)) hostRun {
				t.Helper()
				vm, ev := Options{BytecodeMode: true, StrictBytecode: true}, Options{Evaluator: true}
				set(&vm)
				set(&ev)
				got, want := runHost(t, source, vm), runHost(t, source, ev)
				if got != want {
					t.Errorf("%s differs\nVM:        %+v\nevaluator: %+v", what, got, want)
				}
				return got
			}
			r := same("the run", func(o *Options) { o.Entry, o.Caps = "main", "IO,"+p.effects })
			if r.code != p.code || !strings.Contains(r.out+r.errOut, p.want) {
				t.Errorf("exit %d, want %d and %q in:\n%s%s", r.code, p.code, p.want, r.out, r.errOut)
			}
			if p.effects == "AI" && r.requests == "" {
				t.Error("the provider received nothing")
			}
			r = same("the trace or budget report", func(o *Options) {
				o.Entry, o.Caps, o.EmitTrace, o.TraceTier, o.BudgetReport = "main", "IO,"+p.effects, "jsonl", "deep", "json"
			})
			if !strings.Contains(r.out, "module_end") || p.effects == "AI" && p.code == 0 && !strings.Contains(r.out, `"cost_usd":"0.0123"`) {
				t.Errorf("no complete trace: %+v", r)
			}
			r = same("the budget", func(o *Options) { o.Entry, o.Caps = "limited", "IO,"+p.effects })
			if !strings.Contains(r.errOut, "'"+p.effects+"' budget exhausted") || r.requests != "" {
				t.Errorf("@limit=0 did not stop the program: %+v", r)
			}
			r = same("the refusal", func(o *Options) { o.Entry, o.Caps = "main", "IO" })
			if r.code != 1 || !strings.Contains(r.errOut, "'"+p.effects+"' requires capability") || r.requests != "" {
				t.Errorf("without %s: %+v", p.effects, r)
			}
		})
	}
}

func TestAIAndHTTPProgramsCoverTheirBuiltins(t *testing.T) {
	covered := map[string]bool{
		"ai_stream_call": true, // cmd/ailang registers it: TestAIStreamCallMatchesOnBothEngines
		"secret_read":    true, // TestSecretsMatchOnBothEngines
		"web_fetch":      true, // internal/effects: TestWebMatchesOnBothEngines
		"web_search":     true,
	}
	for _, p := range hostPrograms {
		for _, name := range p.uses {
			covered[name] = true
		}
	}
	first := slices.Index(bytecode.EffectBuiltinNames, "__ai_step")
	last := slices.Index(bytecode.EffectBuiltinNames, "__web_search")
	if first < 0 || last-first != 14 {
		t.Fatalf("the block changed: %d..%d", first, last)
	}
	for _, ir := range bytecode.EffectBuiltinNames[first : last+1] {
		if name := strings.TrimPrefix(ir, "__"); !covered[name] {
			t.Errorf("no program for %s", name)
		}
	}
}
