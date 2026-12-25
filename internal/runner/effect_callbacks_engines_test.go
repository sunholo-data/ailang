package runner

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
)

// M-VM-FULL-COVERAGE, package F: the DOM built-ins, the two subscribe
// functions, _sharedmem_cas and the ZIP scan folds. effectPrograms runs one
// program for each through every check of TestEffectBuiltinsMatchOnBothEngines.
// The tests below are about the functions these built-ins call.

// clickingDOM reports a click on every node that a patch adds to region "r".
type clickingDOM struct{ *effects.StubDOMHandler }

func (h clickingDOM) ApplyPatch(region effects.RegionID, patch effects.DOMPatch) (*effects.PatchResult, error) {
	res, err := h.StubDOMHandler.ApplyPatch(region, patch)
	if err == nil && region == "r" {
		h.FireEvent(region, effects.EventClick{Node: res.NodeID})
		h.FireEvent(region, effects.EventInput{Node: res.NodeID, Value: fmt.Sprintf("%#v", patch)})
	}
	return res, err
}

func withDOM(ctx *effects.EffContext) {
	ctx.DOM = effects.NewDOMContext(clickingDOM{effects.NewStubDOMHandler()})
}

const (
	domImports = "import std/dom (DOMPatch, AddPanel, UpdateNode, RemoveNode, AddTimeline, applyPatch, applyBatch, applyPatchResult, applyBatchResult, subscribe)\n"
	zipImports = "import std/zip (createArchive, scanFold, scanFoldStep)\nimport std/xml (getText)\nimport std/iter (Continue, Stop)\n"
	// zipDoc writes a.zip: three rows, malformed XML in and outside a row, and
	// XML that ends early.
	zipDoc = `createArchive("a.zip", [{name: "d", content: "<s><r>1</r><g><r>2</r></g><r k=\"v\">3</r></s>"}, {name: "in", content: "<s><r>1</r><r><b></r></s>"}, {name: "out", content: "<s><r>1</r></g><r>2</r></s>"}, {name: "cut", content: "<s><r>1</r><r>2"}])`
)

var callbackPrograms = []effectProgram{
	{name: "domPatches", uses: []string{"dom_apply_patch", "dom_apply_batch"}, effects: "DOM", setup: withDOM,
		imports: domImports,
		body:    `(applyPatch("a", AddPanel("t", "c")), applyPatch("b", UpdateNode("n", "c")), applyBatch("a", [RemoveNode("n"), AddTimeline("t")]), applyBatch("a", []))`},
	{name: "domPatchNoHost", uses: []string{"dom_apply_patch"}, effects: "DOM", fails: true,
		imports: domImports, body: `applyPatch("a", AddPanel("t", "c"))`},
	{name: "domBatchNoHost", uses: []string{"dom_apply_batch"}, effects: "DOM", fails: true,
		imports: domImports, body: `applyBatch("a", [AddTimeline("t")])`},
	{name: "domResults", uses: []string{"dom_apply_patch_result", "dom_apply_batch_result"}, effects: "DOM", setup: withDOM,
		imports: domImports, body: `(applyPatchResult("a", RemoveNode("n")), applyBatchResult("a", [AddPanel("t", "c"), AddTimeline("t")]))`},
	{name: "domResultsNoHost", uses: []string{"dom_apply_patch_result", "dom_apply_batch_result"}, effects: "DOM",
		imports: domImports, body: `(applyPatchResult("a", RemoveNode("n")), applyBatchResult("a", []))`},
	{name: "domSubscribe", uses: []string{"dom_subscribe"}, effects: "DOM, Cog", setup: withDOM,
		imports: domImports + "import std/cognition (drain)",
		body:    `{ subscribe("r", ["click"], \ev. { let r = applyPatch("log", AddTimeline(show(ev))); () }); let a = applyPatch("r", AddPanel("t", "c")); let n = drain(0); (a, n, drain(0), applyPatch("log", RemoveNode("x"))) }`},
	{name: "domSubscribeNoHost", uses: []string{"dom_subscribe"}, effects: "DOM, Cog", fails: true,
		imports: domImports, body: `subscribe("r", [], \ev. ())`},
	{name: "msgSubscribe", uses: []string{"msg_subscribe"}, effects: "Msg, Cog",
		imports: "import std/cognition (sendMsg, recvMsgResult, subscribeMsg, drain)",
		body:    `{ subscribeMsg("m", \msg. { let r = sendMsg("log", "${msg.from} said ${msg.payload} at ${show(msg.clock)}"); () }); let a = sendMsg("m", "one"); let b = sendMsg("m", "two"); let n = drain(0); (n, drain(0), recvMsgResult("log"), recvMsgResult("log"), recvMsgResult("log")) }`},
	{name: "sharedMemCas", uses: []string{"sharedmem_cas"}, effects: "SharedMem",
		imports: "import std/sharedmem (get, cas, put_if_absent)\nimport std/bytes (fromString)",
		body:    `{ let b = fromString; let r = [cas("k", None, b("1")), cas("k", None, b("2")), cas("k", Some(b("1")), b("3")), cas("k", Some(b("1")), b("4")), put_if_absent("k", b("5"))]; (r, get("k")) }`},
	{name: "zipFolds", uses: []string{"zip_xml_scanFold", "zip_xml_scanFoldStep"}, effects: "FS", imports: zipImports,
		body: `{ let z = ` + zipDoc + `;
      let all = \file. \entry. [scanFold(file, entry, "r", [], \acc n. acc ++ [getText(n)]), scanFoldStep(file, entry, "r", [], \acc n. if getText(n) == "2" then Stop(acc ++ ["stop"]) else Continue(acc ++ [getText(n)]))];
      [all("a.zip", "d"), all("a.zip", "in"), all("a.zip", "out"), all("a.zip", "cut"), all("a.zip", "none"), all("a.zip", "../d"), all("none.zip", "d")] }`},
}

func init() { effectPrograms = append(effectPrograms, callbackPrograms...) }

func TestCallbackProgramsCoverTheList(t *testing.T) {
	first := slices.Index(bytecode.EffectBuiltinNames, "__dom_apply_patch")
	last := slices.Index(bytecode.EffectBuiltinNames, "__zip_xml_scanFoldStep")
	if first < 0 || last-first != 8 {
		t.Fatalf("the block is gone: %d..%d", first, last)
	}
	for _, ir := range bytecode.EffectBuiltinNames[first : last+1] {
		if !slices.ContainsFunc(callbackPrograms, func(p effectProgram) bool { return slices.Contains(p.uses, strings.TrimPrefix(ir, "__")) }) {
			t.Errorf("no program for %s", ir)
		}
	}
}

// handlerProgram has one entry per way a handler can end. A run may put the
// functions marked here() or there() on the evaluator: the handlers, or the
// functions that hand them to a built-in.
const handlerProgram = `module handlers
import std/io (println)
import std/cognition (sendMsg, recvMsgResult, subscribeMsg, drain)
import std/iter (FoldStep, Continue, Stop)
import std/list (map, length, foldl)
import std/map (Map, insert, empty, size, toList)
import std/result (Result, Ok, Err)
import std/xml (XmlNode, getText, getAttr)
import std/zip (createArchive, scanFold, scanFoldStep)

type Shape = Circle(int) | Box({w: int, f: (int) -> int})
type Msg = { msg_id: string, from: string, to: string, payload: string, clock: int }

func post(to: string, s: string) -> () ! {Msg} { let r = sendMsg(to, s); () }
func got(box: string) -> string ! {Msg} = match recvMsgResult(box) { Ok(m) => m.payload, Err(e) => e.code }
func deep(n: int) -> int = if n == 0 then 0 else 1 + deep(n - 1)

func failing(m: Msg) -> () ! {Msg, Cog} { here(); post("log", "in ${m.payload}"); if m.payload == "bad" then { let x = 1 / length([1]) - 1; post("log", show(1 / x)) } else post("log", "out") }
func deepMsg(m: Msg) -> () ! {Msg, Cog} { here(); post("log", show(deep(2000))) }
func limited(m: Msg) -> () ! {Msg @limit=1, Cog} { here(); post("log", "first"); post("log", "second") }
func atLeast(m: Msg) -> () ! {Msg @min=2, Cog} { here(); post("log", "only") }
func again(m: Msg) -> () ! {Msg, Cog} { here(); if m.clock < 6 then { post("m", "again"); let n = drain(0); post("log", "inner ${show(n)}") } else () }
func late(m: Msg) -> () ! {Msg, Cog} { here(); subscribeMsg("late", failing); post("late", "late ${m.payload}") }

func feed(f: (Msg) -> () ! {Msg, Cog}) -> (int, string, string, string, string) ! {Msg, Cog} {
  there();
  subscribeMsg("m", f);
  post("m", "good"); post("m", "bad"); post("m", "good");
  let n = drain(0);
  (n, got("log"), got("log"), got("log"), got("log"))
}
func budget(f: (Msg) -> () ! {Msg, Cog}) -> int ! {Msg @limit=4, Cog} { subscribeMsg("m", f); post("m", "a"); post("m", "b"); drain(0) }

export func fails() -> () ! {IO, Msg, Cog} { println(show(feed(failing))) }
export func tooDeep() -> () ! {IO, Msg, Cog} { println(show(feed(deepMsg))) }
export func overLimit() -> () ! {IO, Msg, Cog} { println(show(feed(limited))) }
export func underMin() -> () ! {IO, Msg, Cog} { println(show(feed(atLeast))) }
export func nested() -> () ! {IO, Msg, Cog} { println(show(feed(again))) }
export func subscribes() -> () ! {IO, Msg, Cog} { println(show(feed(late))); println(show(drain(0))); println(got("log")) }
export func outerLimit() -> () ! {IO, Msg, Cog} { println(show(budget(failing))); println("after") }
export func waits() -> () ! {IO, Msg, Cog} { println(show((drain(1), drain(0)))); post("m", "nobody"); println(show(drain(1))) }
export func closure() -> () ! {IO, Msg, Cog} { let who = "outer"; subscribeMsg("m", \m. { here(); post("log", "${who} ${m.payload}") }); post("m", "x"); println(show((drain(0), got("log")))) }

func doc(n: int) -> Result[(), string] ! {FS} = createArchive("h.zip", [{name: "d", content: "<s><r>1</r><r>0</r><r>2</r></s>"}])
func num(n: XmlNode) -> int { here(); match getText(n) { "0" => 0, "1" => 1, _ => 2 } }
func shapes(acc: (Shape, Map[string, int], [Shape]), n: XmlNode) -> (Shape, Map[string, int], [Shape]) {
  let (s, m, all) = acc;
  let next = match s { Circle(r) => Box({w: r + num(n), f: \x. x + r}), Box(b) => Circle(b.f(num(n))) };
  (next, insert(m, getText(n), length(all)), s :: all)
}
func fold(f: (int, XmlNode) -> int) -> () ! {IO, FS} { there(); let z = doc(0); println(show(scanFold("h.zip", "d", "r", 10, f))); println("after") }
func step(f: (int, XmlNode) -> FoldStep[int]) -> () ! {IO, FS} { there(); let z = doc(0); println(show(scanFoldStep("h.zip", "d", "r", 10, f))); println("after") }

export func divides() -> () ! {IO, FS} { fold(\acc n. acc / num(n)) }
export func headFails() -> () ! {IO, FS} { fold(\acc n. foldl(\a. \b. a + b, acc, map(\x. _list_head(if num(n) == 0 then [] else [x]), [1]))) }
export func foldDeep() -> () ! {IO, FS} { fold(\acc n. acc + deep(num(n) * 1000)) }
export func stepFails() -> () ! {IO, FS} { step(\acc n. Continue(acc / num(n))) }
export func stops() -> () ! {IO, FS} { step(\acc n. if num(n) == 0 then Stop(acc * 10) else Continue(acc + 1)) }
export func passes() -> () ! {IO, FS} { step(\acc n. Continue(acc + num(n))) }
export func state() -> () ! {IO, FS} {
  let z = doc(0);
  match scanFold("h.zip", "d", "r", (Circle(5), empty(), []), shapes) {
    Ok(r) => { let (s, m, all) = r; println(show(toList(m))); println(show(map(\x. match x { Circle(r) => r, Box(b) => b.f(b.w) }, s :: all))) },
    Err(e) => println(e)
  }
  match scanFoldStep("h.zip", "d", "r", (Circle(5), empty(), []), \acc n. if num(n) == 0 then Stop(shapes(acc, n)) else Continue(shapes(acc, n))) {
    Ok(r) => { let (s, m, all) = r; println(show((size(m), length(all), match s { Circle(r) => r, Box(b) => b.w }))) },
    Err(e) => println(e)
  }
}
`

func TestHandlersEndAlikeOnBothEngines(t *testing.T) {
	for _, tc := range []struct{ entry, out string }{
		{"fails", `(2, "in good", "out", "in bad", "in good")` + "\n"},
		{"tooDeep", `(0, "NO_MESSAGE"`},
		{"overLimit", `(0, "first", "first", "first", "NO_MESSAGE")`},
		{"underMin", `(0, "only", "only", "only", "NO_MESSAGE")`},
		{"nested", `(3, "inner`},
		{"subscribes", "(3, "},
		{"outerLimit", "0\nafter\n"},
		{"waits", "(0, 0)\n0\n"},
		{"closure", `(1, "outer x")` + "\n"},
		{"divides", `Err("fold handler error: RT001: integer division by zero at `},
		{"headFails", `Err("fold handler error: _list_map: callback error at index 0: _list_head: empty list")`},
		{"foldDeep", `Err("fold handler error: RT_REC_003`},
		{"stepFails", `Err("fold handler error: RT001: integer division by zero at `},
		{"stops", "Ok(110)\nafter\n"},
		{"passes", "Ok(13)\nafter\n"},
		{"state", "[(\"0\", 1), (\"1\", 0), (\"2\", 2)]\n[12, 5, 11, 5]\n(2, 2, 5)\n"},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			run := func(engine Options, moved, trace string) engineRun {
				source := handlerProgram
				if moved != "" {
					source = strings.ReplaceAll(source, moved, forceEvaluator("let _ = "+evalOnlyMark+";"))
				}
				source = strings.NewReplacer("there();", "", "here();", "").Replace(source)
				engine.Entry, engine.Caps, engine.EmitTrace, engine.TraceTier, engine.MaxRecursionDepth = tc.entry, "IO,Msg,Cog,FS", trace, "deep", 1000
				return effectProgram{}.runSource(t, engine, source)
			}
			vm, evaluator, both := Options{BytecodeMode: true, StrictBytecode: true}, Options{Evaluator: true}, Options{}
			for _, trace := range []string{"", "jsonl"} {
				want := run(evaluator, "", trace)
				if trace == "" && (want.code != 0 || !strings.HasPrefix(want.out, tc.out)) {
					t.Fatalf("exit %d: %s%s", want.code, want.out, want.errOut)
				}
				if got := run(vm, "", trace); got != want {
					t.Errorf("trace %q differs\nVM:        %+v\nevaluator: %+v", trace, got, want)
				}
			}
			for _, moved := range []string{" here();", "there();"} {
				want := run(evaluator, moved, "")
				if got := run(both, moved, ""); got != want {
					t.Errorf("with %s on the evaluator\nboth:      %+v\nevaluator: %+v", moved, got, want)
				}
			}
		})
	}
}

// Without a Cog context, as in every host today, subscribing is refused.
func TestSubscribeWithoutAQueue(t *testing.T) {
	for _, p := range []effectProgram{
		{effects: "Msg, Cog", imports: "import std/cognition (subscribeMsg)", body: `subscribeMsg("m", \m. ())`},
		{effects: "DOM, Cog", imports: "import std/dom (subscribe)", body: `subscribe("r", ["click"], \ev. ())`},
	} {
		p.setup = func(ctx *effects.EffContext) { withDOM(ctx); ctx.Cog = nil }
		opts := Options{Entry: "main", Caps: strings.ReplaceAll(p.row("IO"), " ", "")}
		opts.Evaluator = true
		want := p.run(t, opts)
		opts.Evaluator, opts.BytecodeMode, opts.StrictBytecode = false, true, true
		if got := p.run(t, opts); got != want || got.code != 1 || !strings.Contains(got.errOut, "ctx.Cog not configured") {
			t.Errorf("VM %+v, evaluator %+v", got, want)
		}
	}
}

// busyBus delivers messages from its own goroutine all the time, also after the
// program has ended.
type busyBus struct {
	*effects.StubMsgHandler
	stop, done chan struct{}
	arrived    sync.Once
	first      chan struct{}
}

func (b *busyBus) Subscribe(_ effects.Mailbox, onMsg func(effects.Message)) (func(), error) {
	go func() {
		defer close(b.done)
		for n := 0; ; n++ {
			select {
			case <-b.stop:
				return
			default:
				onMsg(effects.Message{Payload: []byte("x"), Clock: effects.LamportClock(n)})
				b.arrived.Do(func() { close(b.first) })
				time.Sleep(20 * time.Microsecond)
			}
		}
	}()
	<-b.first
	return func() {}, nil
}

const busyProgram = `module busy
import std/io (println)
import std/cognition (sendMsg, subscribeMsg, drain)
import std/list (range, foldl)
func work(n: int) -> int = foldl(\a x. a + x, 0, range(0, n))
func spin(seen: int, left: int) -> int ! {Msg, Cog} = if seen >= 50 then seen else { let w = work(200); spin(seen + drain(100), left - 1) }
export func main() -> () ! {IO, Msg, Cog} {
  subscribeMsg("m", \m. if work(100) == 4950 && m.payload == "x" then { let r = sendMsg("log", show(m.clock)); () } else { let r = sendMsg("wrong", ""); () });
  println(show(spin(0, 0) >= 50))
}
`

// Events that arrive on another goroutine wait for drain: a handler never runs
// beside the program, and not at all once it has ended.
func TestHandlersRunOnlyInDrain(t *testing.T) {
	for _, engine := range []Options{{BytecodeMode: true, StrictBytecode: true}, {Evaluator: true}} {
		bus := &busyBus{StubMsgHandler: effects.NewStubMsgHandler("self"), stop: make(chan struct{}), done: make(chan struct{}), first: make(chan struct{})}
		p := effectProgram{setup: func(ctx *effects.EffContext) { ctx.Msg = effects.NewMsgContext(bus, "self") }}
		engine.Entry, engine.Caps = "main", "IO,Msg,Cog"
		r := p.runSource(t, engine, busyProgram)
		ran := len(bus.Sent)
		time.Sleep(20 * time.Millisecond) // events go on
		close(bus.stop)
		<-bus.done
		if r.code != 0 || r.out != "true\n" || ran < 50 || len(bus.Sent) != ran {
			t.Errorf("%+v, %d handlers ran in the program and %d after it", r, ran, len(bus.Sent)-ran)
		}
		for i, m := range bus.Sent {
			if m.To != "log" || string(m.Payload) != fmt.Sprint(i) {
				t.Fatalf("handler %d sent %q to %s", i, m.Payload, m.To)
			}
		}
	}
}
