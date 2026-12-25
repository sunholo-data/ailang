package runner

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/ai"
)

// M-VM-FULL-COVERAGE, package A. Each program uses one group of effect
// builtins and runs on the VM (--strict-bytecode, so nothing crosses) and on
// the evaluator. Output, errors, exit code, trace and budget use must match.
// AI, Ollama and messages are local stubs: no key, no network.

type effectProgram struct {
	name     string
	uses     []string // builtins this program calls, without the leading "_"
	imports  string
	body     string // an expression of any type that show accepts
	effects  string // the row without IO; "" when IO is the only effect
	fails    bool   // the run is meant to end with an error
	brokenAI bool   // every AI call fails with RateLimit
	setup    func(*effects.EffContext)
}

const refs = `[{source: "iVBORw0KGgo=", mime: "image/png"}]`

var effectPrograms = []effectProgram{
	{name: "randSeq", uses: []string{"rand_seed", "rand_int", "rand_float", "rand_bool"}, effects: "Rand",
		imports: "import std/rand (randSeed, randInt, randFloat, randBool)",
		body:    `{ randSeed(7); [show(randInt(0, 1000000)), show(randInt(9, -9)), show(randFloat(0.0, 1.0)), show(randBool()), show(randInt(0, 1000000)), show(randFloat(-5.0, 5.0)), show(randBool())] }`},
	{name: "uuid", uses: []string{"uuid4"}, effects: "Rand",
		imports: "import std/rand (uuid4)", body: `uuid4()`},
	{name: "pid", uses: []string{"env_getPid"}, effects: "Env",
		imports: "import std/env (getPid)", body: `getPid()`},
	{name: "asset", uses: []string{"pkg_asset_path"}, effects: "FS",
		imports: "import std/package (assetPath)",
		body:    `[assetPath("acme/tool", "a.txt"), assetPath("acme/tool", "none.txt"), assetPath("acme/tool", "../x"), assetPath("bad", "a.txt")]`},
	{name: "tarRead", uses: []string{"tar_readEntry", "tar_readEntryBytes", "tar_readFromGzip", "tar_readFromGzipBytes", "gzip_decompressFile"}, effects: "FS",
		imports: "import std/tar (readEntry, readEntryBytes, readFromGzip, readFromGzipBytes)\nimport std/gzip (decompressFile)",
		body:    `[readEntry("a.tar", "d/h.txt"), readEntry("a.tar", "none"), readEntryBytes("a.tar", "d/h.txt"), readFromGzip("a.tar.gz", "d/h.txt"), readFromGzipBytes("a.tar.gz", "d/h.txt"), readFromGzip("a.tar", "d/h.txt"), decompressFile("h.gz"), decompressFile("none.gz")]`},
	{name: "tarList", uses: []string{"tar_listEntries"}, effects: "FS",
		imports: "import std/tar (listEntries)", body: `[listEntries("a.tar"), listEntries("none.tar")]`},
	{name: "tarExtract", uses: []string{"tar_extractAll"}, effects: "FS",
		imports: "import std/tar (extractAll)\nimport std/fs (readFile)",
		body:    `{ let r = extractAll("a.tar", "out"); (r, readFile("out/d/h.txt"), extractAll("none.tar", "out")) }`},
	{name: "traceEvents", uses: []string{"trace_span_start", "trace_span_end", "trace_event", "trace_emit"}, effects: "Trace",
		imports: "import std/trace (spanStart, spanEnd, event)",
		body:    `{ spanStart("outer"); event("a", "1"); spanStart("inner"); println("in"); event("b", "2"); _trace_emit("inner", 5); spanEnd("inner"); event("c", "3"); spanEnd("outer"); event("d", "4") }`},
	{name: "game", uses: []string{"game_delta_time", "game_total_time", "game_frame_count"}, effects: "Clock",
		imports: "import std/game (delta_time, total_time, frame_count)",
		body:    `(delta_time(), total_time(), frame_count())`},
	{name: "sharedMem", uses: []string{"sharedmem_get", "sharedmem_put", "sharedmem_delete", "sharedmem_keys"}, effects: "SharedMem",
		imports: "import std/sharedmem (get, put, delete, keys)\nimport std/bytes (fromString)",
		body:    `{ put("k", fromString("v1")); put("j", fromString("")); let a = get("k"); let ks = keys(()); delete("k"); (a, ks, get("k"), get("j"), keys(())) }`},
	{name: "sharedIndex", uses: []string{"sharedindex_upsert", "sharedindex_upsert_emb", "sharedindex_delete", "sharedindex_find_simhash", "sharedindex_find_by_embedding", "sharedindex_entry_count", "sharedindex_namespaces"}, effects: "SharedIndex",
		imports: "import std/sharedindex (upsert, upsertWithEmbedding, delete, findSimhash, findByEmbedding, entryCount, namespaces)",
		body:    `{ upsert("n", "a", 7, 1, 10); upsert("n", "b", -8, 2, 20); upsertWithEmbedding("e", "c", 3, [1.0, 0.0], 1, 30); upsertWithEmbedding("e", "d", 4, [0.6, 0.8], 1, 40); let hits = findSimhash("n", 7, 5, 0, true); delete("n", "a"); (hits, findByEmbedding("e", [1.0, 0.0], 5, 0, true), entryCount("n"), entryCount("none"), namespaces(())) }`},
	{name: "messages", uses: []string{"msg_send", "msg_send_result", "msg_recv", "msg_recv_result", "cog_drain"}, effects: "Msg, Cog",
		imports: "import std/cognition (sendMsg, sendMsgResult, recvMsg, recvMsgResult, drain)",
		body:    `{ let a = sendMsg("m", "one"); let b = sendMsgResult("m", "two"); let c = recvMsg("m"); let d = recvMsgResult("m"); let e = recvMsgResult("m"); (a, b, c, d, e, drain(0)) }`},
	{name: "recvEmpty", uses: []string{"msg_recv"}, effects: "Msg", fails: true,
		imports: "import std/cognition (recvMsg)", body: `recvMsg("empty")`},

	{name: "aiText", uses: []string{"ai_call", "ai_call_json", "ai_call_json_simple"}, effects: "AI",
		imports: "import std/ai (call, callJson, callJsonSimple)",
		body:    `[call("hi"), callJson("hi", "{}"), callJsonSimple("other")]`},
	{name: "aiTextFails", uses: []string{"ai_call"}, effects: "AI", brokenAI: true, fails: true,
		imports: "import std/ai (call)", body: `call("hi")`},
	{name: "aiJsonFails", uses: []string{"ai_call_json"}, effects: "AI", brokenAI: true, fails: true,
		imports: "import std/ai (callJson)", body: `callJson("hi", "{}")`},
	{name: "aiJsonSimpleFails", uses: []string{"ai_call_json_simple"}, effects: "AI", brokenAI: true, fails: true,
		imports: "import std/ai (callJsonSimple)", body: `callJsonSimple("hi")`},
	{name: "aiImage", uses: []string{"ai_call_image", "ai_call_image_base64", "ai_call_image_with_refs", "ai_call_image_base64_with_refs"}, effects: "AI, FS",
		imports: "import std/ai (callImage, callImageBase64, callImageWithRefs, callImageBase64WithRefs)\nimport std/fs (fileExists)",
		body:    `[callImage("p", "i.png", ""), callImageBase64("p", ""), callImageWithRefs("p", ` + refs + `, "j.png", ""), callImageBase64WithRefs("p", ` + refs + `, ""), show(fileExists("i.png")), show(fileExists("j.png"))]`},
	{name: "aiImageFails", uses: []string{"ai_call_image_with_refs"}, effects: "AI, FS", brokenAI: true, fails: true,
		imports: "import std/ai (callImageWithRefs)", body: `callImageWithRefs("p", ` + refs + `, "j.png", "")`},
	{name: "ollama", uses: []string{"ollama_embed", "ollama_embed_media"},
		imports: "import std/bytes (fromString)",
		body:    `(_ollama_embed("m", "t"), _ollama_embed_media("m", "t", fromString("img"), fromString("")))`},
	{name: "ollamaFails", uses: []string{"ollama_embed"}, fails: true, body: `_ollama_embed("missing", "t")`},
	{name: "ollamaResult", uses: []string{"ollama_embed_result", "ollama_embed_media_result"},
		imports: "import std/embedding (ollamaEmbedResult, ollamaEmbedMediaResult)\nimport std/bytes (fromString)",
		body:    `[ollamaEmbedResult("m", "t"), ollamaEmbedResult("missing", "t"), ollamaEmbedMediaResult("m", "t", fromString("img"), fromString(""))]`},
}

// Each Result variant runs against a working and a failing handler.
func init() {
	for _, broken := range []bool{false, true} {
		suffix := map[bool]string{false: "", true: "Fails"}[broken]
		for _, p := range []effectProgram{
			{name: "aiResults", uses: []string{"ai_call_result", "ai_call_json_result", "ai_call_json_simple_result"}, effects: "AI",
				imports: "import std/ai (callResult, callJsonResult, callJsonSimpleResult)",
				body:    `[callResult("hi"), callJsonResult("hi", "{}"), callJsonSimpleResult("other")]`},
			{name: "aiImageResults", uses: []string{"ai_call_image_base64_result", "ai_call_image_base64_with_refs_result"}, effects: "AI",
				imports: "import std/ai (callImageBase64Result, callImageBase64WithRefsResult)",
				body:    `[callImageBase64Result("p", ""), callImageBase64WithRefsResult("p", ` + refs + `, "")]`},
			{name: "aiSpeech", uses: []string{"ai_call_speech", "ai_call_speech_with_usage"}, effects: "AI",
				imports: "import std/ai (callSpeech, callSpeechWithUsage)",
				body:    `(callSpeech("t", "Kore", "", ""), callSpeechWithUsage("t", "Kore", "", ""), callSpeech("t", "", "", "{\"bad\": 1}"))`},
		} {
			p.name, p.brokenAI = p.name+suffix, broken
			effectPrograms = append(effectPrograms, p)
		}
	}
}

func (p effectProgram) row(more ...string) string {
	return strings.Join(append(more, strings.FieldsFunc(p.effects, func(r rune) bool { return r == ',' || r == ' ' })...), ", ")
}

// source gives the program two entries: main shows the value, and limited runs
// the same expression under a budget of one call per effect.
func (p effectProgram) source() string {
	var limits []string
	for _, eff := range strings.Split(p.row(), ", ") {
		if eff != "" {
			limits = append(limits, eff+" @limit=1")
		}
	}
	limited := "IO @limit=1"
	if len(limits) > 0 {
		limited = "IO, " + strings.Join(limits, ", ")
	}
	return fmt.Sprintf(`module effectprogram
import std/io (println)
%s

export func main() -> () ! {%s} { let r = %s; println(show(r)) }
func budget() -> () ! {%s} { let a = %s; let b = %s; () }
export func limited() -> () ! {%s} { println("before"); budget(); println("after") }
`, p.imports, p.row("IO"), p.body, limited, p.body, p.body, p.row("IO"))
}

type brokenAI struct{ *effects.StubAIHandler }

var errRateLimit = ai.NewAIError(ai.CodeRateLimit, "slow down", true)

func (brokenAI) Call(string) (string, error)                      { return "", errRateLimit }
func (brokenAI) CallJson(string, string) (string, error)          { return "", errRateLimit }
func (brokenAI) CallImage(string, string, string) (string, error) { return "", errRateLimit }
func (brokenAI) CallImageBase64(string, string) (string, error)   { return "", errRateLimit }
func (brokenAI) CallSpeech(_, _, _, _ string) ([]byte, error)     { return nil, errRateLimit }
func (brokenAI) CallSpeechWithUsage(_, _, _, _ string) (*ai.SpeechResult, error) {
	return nil, errRateLimit
}
func (brokenAI) CallImageWithRefs(string, []ai.ImagePart, string, string) (string, error) {
	return "", errRateLimit
}
func (brokenAI) CallImageBase64WithRefs(string, []ai.ImagePart, string) (string, error) {
	return "", errRateLimit
}

var uuidPattern = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}`)

// vmErrorPlace is the place that only the VM adds to an error.
var vmErrorPlace = regexp.MustCompile(` \(in [^()]* at [^()]*\)`)

var spanID = regexp.MustCompile(`"((?:parent_)?span_id)":"([^"]+)"`)

// effectWorld is what one run starts from: a new folder with the same archives,
// the same random seed and new handlers.
func effectWorld(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	for _, h := range []tar.Header{{Name: "d/", Typeflag: tar.TypeDir, Mode: 0o755}, {Name: "d/h.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 5}} {
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := tw.Write([]byte("hello")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	zipped := func(data []byte) []byte {
		var b bytes.Buffer
		zw := gzip.NewWriter(&b)
		_, _ = zw.Write(data)
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	for name, data := range map[string][]byte{
		"a.tar": tarBuf.Bytes(), "a.tar.gz": zipped(tarBuf.Bytes()), "h.gz": zipped([]byte("hello")),
		"pkgs/acme/tool/1.2.0/assets/a.txt": []byte("asset"),
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// noProviderKeys makes sure that a mistake here cannot reach a real provider.
func noProviderKeys(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasSuffix(name, "_API_KEY") || strings.HasSuffix(name, "_TOKEN") {
			t.Setenv(name, "")
		}
	}
}

func fakeOllama(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		if req.Model == "missing" {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":"model 'missing' not found, try pulling it first"}`)
			return
		}
		fmt.Fprintf(w, `{"model":%q,"embeddings":[[0.5,-0.25,1]]}`, req.Model)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("OLLAMA_HOST", srv.URL)
}

func (p effectProgram) run(t *testing.T, opts Options) engineRun {
	t.Helper()
	return p.runSource(t, opts, p.source())
}

func (p effectProgram) runSource(t *testing.T, opts Options, source string) engineRun {
	t.Helper()
	dir := effectWorld(t)
	t.Chdir(dir)
	t.Setenv("AILANG_PACKAGE_ROOT", filepath.Join(dir, "pkgs"))
	builtins.SetRandSeed(11)
	builtins.SetGameClock(0.016, 12.5, 42)
	defer builtins.SetGameClock(0, 0, 0)
	module, _, _ := strings.Cut(strings.TrimPrefix(source, "module "), "\n")
	opts.Filename = filepath.Join(dir, module+".ail")
	if err := os.WriteFile(opts.Filename, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	opts.ArgsJSON, opts.Quiet = "null", true
	opts.AIHandler = func(ctx *effects.EffContext, _ *ai.AIRoutingPolicy, _ *ai.Attribution) error {
		stub := effects.NewStubAIHandler()
		stub.SetResponse("hi", "hello")
		ctx.AI = effects.NewAIContext(stub)
		if p.brokenAI {
			ctx.AI = effects.NewAIContext(brokenAI{stub})
		}
		ctx.Msg = effects.NewMsgContext(effects.NewStubMsgHandler("self"), "self")
		ctx.Cog = effects.NewCogContext()
		if p.setup != nil {
			p.setup(ctx)
		}
		return nil
	}
	r := runWithDefault(t, true, opts)
	ids := map[string]string{}
	scrub := func(s string) string {
		// Span ids are random: number them, so that the nesting still shows.
		s = spanID.ReplaceAllStringFunc(s, func(m string) string {
			part := spanID.FindStringSubmatch(m)
			if ids[part[2]] == "" {
				ids[part[2]] = fmt.Sprint(len(ids))
			}
			return `"` + part[1] + `#":` + ids[part[2]]
		})
		s = hideDir(s, dir)
		return uuidPattern.ReplaceAllString(traceNoise.ReplaceAllString(s, ""), "UUID")
	}
	r.out, r.errOut = scrub(r.out), vmErrorPlace.ReplaceAllString(scrub(r.errOut), "")
	return r
}

func TestEffectBuiltinsMatchOnBothEngines(t *testing.T) {
	noProviderKeys(t)
	fakeOllama(t)
	vm, ev := Options{BytecodeMode: true, StrictBytecode: true}, Options{Evaluator: true}
	for _, p := range effectPrograms {
		t.Run(p.name, func(t *testing.T) {
			same := func(what string, set func(*Options)) engineRun {
				t.Helper()
				a, b := vm, ev
				set(&a)
				set(&b)
				got, want := p.run(t, a), p.run(t, b)
				if got != want {
					t.Errorf("%s differs\nVM:        %+v\nevaluator: %+v", what, got, want)
				}
				return got
			}
			caps := strings.ReplaceAll(p.row("IO"), " ", "")
			r := same("the run", func(o *Options) { o.Entry, o.Caps = "main", caps })
			if (r.code > 0) != p.fails || !p.fails && r.out == "" {
				t.Errorf("fails=%v, but got %+v", p.fails, r)
			}
			r = same("the trace", func(o *Options) { o.Entry, o.Caps, o.EmitTrace, o.TraceTier = "main", caps, "jsonl", "deep" })
			if !strings.Contains(r.out, "module_end") {
				t.Errorf("no trace: %+v", r)
			}
			same("the budget report", func(o *Options) { o.Entry, o.Caps, o.BudgetReport = "main", caps, "json" })
			r = same("the budget", func(o *Options) { o.Entry, o.Caps = "limited", caps })
			if !p.fails && (r.code != 1 || !strings.Contains(r.errOut, "budget exhausted") || strings.Contains(r.out, "after")) {
				t.Errorf("@limit=1 did not stop the program: %+v", r)
			}
			granted := strings.Split(caps, ",")
			for _, missing := range granted[1:] {
				rest := slices.DeleteFunc(slices.Clone(granted), func(c string) bool { return c == missing })
				r = same("the refusal", func(o *Options) { o.Entry, o.Caps = "main", strings.Join(rest, ",") })
				if r.code != 1 || !p.fails && !strings.Contains(r.errOut, "'"+missing+"' requires capability") {
					t.Errorf("without %s: %+v", missing, r)
				}
			}
		})
	}
}

// Every builtin of the package has a program above.
func TestEffectBuiltinProgramsCoverTheList(t *testing.T) {
	covered := map[string]bool{
		"ai_call_stream": true, // cmd/ailang registers it: TestAICallStreamMatchesOnBothEngines
	}
	for _, p := range effectPrograms {
		for _, name := range p.uses {
			covered[name] = true
			if !strings.Contains(p.source(), "_"+name+"(") && p.imports == "" {
				t.Errorf("%s does not call %s", p.name, name)
			}
		}
	}
	first := slices.Index(bytecode.EffectBuiltinNames, "__rand_int")
	last := slices.Index(bytecode.EffectBuiltinNames, "__ollama_embed_media_result")
	if first < 0 || last < first {
		t.Fatalf("the block is gone: %d..%d", first, last)
	}
	for _, ir := range bytecode.EffectBuiltinNames[first : last+1] {
		if name := strings.TrimPrefix(ir, "__"); !covered[name] {
			t.Errorf("no program for %s", name)
		}
	}
}

// hideDir writes DIR for a test's temporary directory in every spelling: a path,
// a module name (no leading slash), and on Windows also escaped, with "__" in
// cache names, and with the short or the long user name.
func hideDir(s, dir string) string {
	parent, base := filepath.Base(filepath.Dir(dir)), filepath.Base(dir)
	return regexp.MustCompile(`[^\s"=()]*`+regexp.QuoteMeta(parent)+`[\\/_]+`+base).ReplaceAllString(s, "DIR")
}
