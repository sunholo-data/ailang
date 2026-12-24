package runner

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/platform/streamws"
)

// M-VM-FULL-COVERAGE, package D: std/stream and std/stream/bridge. Every entry
// of streamProgram runs on the VM (--strict-bytecode, so nothing crosses) and on
// the evaluator, against servers of this process. What the server sends next
// depends only on what it received, so no result depends on time. The two
// timeouts fire on a stream that is known to stay silent.

const streamProgram = `module streams
import std/io (println, exit)
import std/fs (appendFile, readFile, removeFile)
import std/bytes (fromString)
import std/list (length)
import std/result (Result, Ok, Err)
import std/option (Option, Some, None)
import std/stream (connect, transmit, transmitBinary, onEvent, runEventLoop, disconnect, status, sourceOfConn, asyncReadStdinLines, selectEvents, selectEventsWith, sseConnect, ssePost, ndjsonPost, httpStreamPost, sseResponse, withSSE, withStream)
import std/stream (StreamConn, StreamSource, StreamConfig, StreamEvent, Message, Binary, Opened, Closed, StreamError, SSEData, SourceText, StreamErrorKind, SelectStopReason, IdleTimedOut, HandlerStopped)
import std/stream/bridge (bridge, BridgeFrame, ClientText, ClientBin, UpText, UpBin, Verdict, Forward, Drop, ReplaceText, ReplaceBin, CloseBridge)

pure func plain() -> StreamConfig = { headers: [{ name: "X-Test", value: "yes" }] }
func open(r: Result[StreamConn, StreamErrorKind]) -> StreamConn ! {IO} =
  match r { Ok(c) => c, Err(e) => { println("failed: ${show(e)}"); exit(9); StreamConn(0) } }
func sse(h: string, path: string) -> StreamConn ! {IO, Stream} = open(sseConnect("http://${h}/${path}", plain()))
func ws(h: string, path: string) -> StreamConn ! {IO, Stream} = open(connect("ws://${h}/${path}", plain()))
func say(e: StreamEvent) -> bool ! {IO} {
  println(show(e));
  match e { Closed(_, _) => false, StreamError(_) => false, _ => true }
}
pure func isData(e: StreamEvent) -> bool = match e { SSEData(_, _) => true, _ => false }
-- Reads until the first data, however long that takes.
func skipToData(c: StreamConn) -> () ! {Stream} {
  let why = selectEventsWith([sourceOfConn(c, "skip", 0)], { idleTimeoutMs: 60000, maxDurationMs: 0 }, \e. not isData(e));
  ()
}

export func events(h: string) -> () ! {IO, Stream} {
  let c = sse(h, "sse");
  println(show(sseResponse(c)));
  println(show(status(c)));
  onEvent(c, say);
  runEventLoop(c);
  disconnect(c);
  println(show(status(c)));
  println(show(sseResponse(c)));
  disconnect(c)
}
export func posts(h: string) -> () ! {IO, Stream} {
  let a = open(ssePost("http://${h}/echo-sse", "one\ntwo", plain()));
  onEvent(a, say); runEventLoop(a); disconnect(a);
  let b = open(ndjsonPost("http://${h}/echo-lines", "{\"a\":1}\n\n{\"b\":2}", plain()));
  onEvent(b, say); runEventLoop(b); disconnect(b);
  let c = open(httpStreamPost("http://${h}/echo-500", "x\ny", plain()));
  println(show(sseResponse(c)));
  onEvent(c, say); runEventLoop(c); disconnect(c)
}
export func refused(h: string) -> () ! {IO, Stream} {
  println(show(sseConnect("http://${h}/echo-500", plain())));
  println(show(ndjsonPost("http://${h}/echo-500", "", plain())));
  println(show(connect("ws://${h}/sse", plain())));
  println(show(sseConnect("ftp://${h}/", plain())))
}
export func sockets(h: string) -> () ! {IO, Stream} {
  let c = ws(h, "ws-echo");
  println(show(status(c)));
  println(show(transmit(c, "héllo")));
  println(show(transmitBinary(c, fromString("raw"))));
  println(show(sseResponse(c)));
  onEvent(c, \e. {
    println(show(e));
    match e {
      Message("héllo") => true,
      Binary(_) => { println(show(transmit(c, "bye"))); true },
      Message(_) => false,
      Closed(_, _) => false,
      StreamError(_) => false,
      _ => true
    }
  });
  runEventLoop(c);
  disconnect(c);
  println(show(transmit(c, "late")));
  println(show(status(c)))
}
export func readOnly(h: string) -> () ! {IO, Stream} {
  let c = sse(h, "sse"); println(show(transmit(c, "no"))); disconnect(c)
}
export func peerCloses(h: string) -> () ! {IO, Stream} { let c = ws(h, "ws-close"); onEvent(c, say); runEventLoop(c); disconnect(c) }
export func peerDrops(h: string) -> () ! {IO, Stream} { let c = sse(h, "drop"); onEvent(c, say); runEventLoop(c); disconnect(c) }
export func withs(h: string) -> () ! {IO, Stream} {
  println(show(withSSE("http://${h}/sse", say)));
  println(show(withStream("ws://${h}/ws-close", say)))
}
export func stdin(h: string) -> () ! {IO, Stream} {
  let s = asyncReadStdinLines("in", 5);
  println(show(selectEventsWith([s], { idleTimeoutMs: 0, maxDurationMs: 0 }, \e. { println(show(e)); match e { SourceText(_, "stop") => false, _ => true } })));
  println(show(selectEventsWith([s], { idleTimeoutMs: 0, maxDurationMs: 0 }, \e. { println(show(e)); true })));
  selectEvents([s], \e. { println(show(e)); true })
}
-- Each event asks for the next one, so the order is fixed.
export func sources(h: string) -> () ! {IO, Stream} {
  let c = ws(h, "ws-echo");
  let w = sourceOfConn(c, "socket", 1);
  let opened = selectEventsWith([w], { idleTimeoutMs: 0, maxDurationMs: 0 }, \_e. false);
  let keys = asyncReadStdinLines("in", 5);
  println(show(selectEventsWith([w, keys], { idleTimeoutMs: 0, maxDurationMs: 0 }, \e. {
    println(show(e));
    match e { SourceText(_, line) => { println(show(transmit(c, line))); true }, Message(m) => m != "hello", _ => true }
  })));
  disconnect(c)
}

-- The shape of ohmyailang's screen: the state is a record with data types in it,
-- a round reads what arrived, and the handler leaves it in a file.
type Run = Idle | Running(StreamSource, int)
type Ui = { run: Run, heard: [string], held: Option[string], rounds: int }
type Step = Again(Ui) | Leave(Ui)
func keep(inbox: string, e: StreamEvent) -> bool ! {FS} = match e {
  SSEData(k, d) => { appendFile(inbox, "${k}:${d};"); false },
  Closed(_, why) => { appendFile(inbox, "closed:${why};"); false },
  _ => true
}
func listen(u: Ui, inbox: string) -> Step ! {FS, Stream} = match u.run {
  Idle => Leave(u),
  Running(src, n) => {
    let why = selectEventsWith([src], { idleTimeoutMs: 0, maxDurationMs: 0 }, \e. keep(inbox, e));
    let text = readFile(inbox);
    removeFile(inbox);
    let u2 = { u | heard: text :: u.heard, held: Some(show(why)), rounds: u.rounds + 1 };
    if text == "closed:SSE stream ended;" then Again({ u2 | run: Idle }) else Again({ u2 | run: Running(src, n + 1) })
  }
}
func screen(u: Ui, inbox: string) -> Ui ! {FS, Stream} = match listen(u, inbox) { Leave(v) => v, Again(v) => screen(v, inbox) }
export func loop(h: string) -> () ! {IO, FS, Stream} {
  let c = sse(h, "many?n=40");
  let u = screen({ run: Running(sourceOfConn(c, "model", 1), 0), heard: [], held: None, rounds: 0 }, "inbox.txt");
  disconnect(c);
  println("${show(u.rounds)} ${show(length(u.heard))} ${show(u.held)} ${show(u.run)} ${show(u.heard)}")
}

-- Late callbacks: the function that registered the handler has returned, and
-- its registers have been used again, when the loop calls the handler.
type Mark = Mark(int, { tag: string, more: [Mark] })
func register(c: StreamConn, n: int) -> () ! {IO, Stream} {
  let m = Mark(n, { tag: "t${show(n)}", more: [Mark(n + 1, { tag: "in", more: [] })] });
  let add = \x. x + n;
  onEvent(c, \e. { println("${show(m)} ${show(add(1))} ${show(e)}"); match e { Closed(_, _) => false, _ => true } })
}
pure func noise(n: int) -> int = if n == 0 then 0 else 1 + noise(n - 1)
export func late(h: string) -> () ! {IO, Stream} {
  let a = sse(h, "sse"); let b = sse(h, "sse");
  register(a, 10); register(b, 20); register(b, 30);
  println(show(noise(300)));
  runEventLoop(b); runEventLoop(a);
  disconnect(a); disconnect(b)
}
export func noHandler(h: string) -> () ! {IO, Stream} { let c = sse(h, "sse"); println("before"); runEventLoop(c); println("after") }
export func gone(h: string) -> () ! {IO, Stream} { let c = sse(h, "sse"); disconnect(c); println("before"); onEvent(c, say); println("after") }

func on(h: string, f: StreamEvent -> bool ! {IO, Stream, FS}) -> SelectStopReason ! {IO, Stream, FS} {
  let c = sse(h, "sse");
  let why = selectEventsWith([sourceOfConn(c, "s", 0)], { idleTimeoutMs: 0, maxDurationMs: 0 }, f);
  disconnect(c);
  why
}
pure func boom(n: int) -> int = 7 / n
type Two = A | B
pure func partial(t: Two) -> int = match t { A => 1, B => unreachable("no B") }
pure func down(n: int) -> int = if n == 0 then 0 else 1 + down(n - 1)
export func failures(h: string) -> () ! {IO, Stream, FS} {
  println(show(on(h, \e. { println(show(e)); boom(0) == 1 })));
  println(show(on(h, \e. { println(show(e)); partial(B) == 1 })));
  println(show(on(h, \e. { println(show(e)); readFile("missing.txt") == "" })));
  println(show(on(h, \e. { println(show(e)); down(5000) == 1 })));
  println("go on");
  println(show(noise(10)))
}
export func loopFailure(h: string) -> () ! {IO, Stream} {
  let c = sse(h, "sse");
  onEvent(c, \e. { println(show(e)); boom(0) == 1 });
  runEventLoop(c); disconnect(c); println("after")
}
func nested(h: string, n: int) -> bool ! {IO, Stream, FS} =
  if n == 0 then true else { let r = on(h, \e. nested(h, n - 1) && down(900) < 0); println("${show(n)} ${show(r)}"); true }
export func depth(h: string) -> () ! {IO, Stream, FS} { let r = nested(h, 3); println(show(r)) }
func deepOn(h: string, n: int, m: int) -> SelectStopReason ! {IO, Stream, FS} =
  if n == 0 then on(h, \e. down(m) < 0) else { let r = deepOn(h, n - 1, m); println("back"); r }
export func fits(h: string) -> () ! {IO, Stream, FS} { println(show(deepOn(h, 3, @FITS@))) }
export func tooDeep(h: string) -> () ! {IO, Stream, FS} { println(show(deepOn(h, 3, @FITS@ + 1))) }

export func exits(h: string) -> () ! {IO, Stream} {
  let c = sse(h, "sse"); onEvent(c, \e. { println(show(e)); exit(7); true }); runEventLoop(c); println("after")
}
export func exitsSelect(h: string) -> () ! {IO, Stream, FS} { println(show(on(h, \e. { println(show(e)); if isData(e) then { exit(0); true } else true }))) }
export func closesItself(h: string) -> () ! {IO, Stream} {
  let c = sse(h, "hang");
  onEvent(c, \e. { println(show(e)); if isData(e) then { disconnect(c); println(show(status(c))); false } else true });
  runEventLoop(c); println("after")
}
export func opensAnother(h: string) -> () ! {IO, Stream} {
  let c = sse(h, "sse");
  onEvent(c, \e. {
    println("outer ${show(e)}");
    if isData(e) then { let d = sse(h, "sse"); onEvent(d, \f. { println("  inner ${show(f)}"); say(f) }); runEventLoop(d); disconnect(d) } else ();
    match e { Closed(_, _) => false, _ => true }
  });
  runEventLoop(c); disconnect(c)
}
export func tooMany(h: string) -> () ! {IO, Stream} {
  let a = sse(h, "hang"); let b = sse(h, "hang"); let c = sse(h, "hang"); let d = sse(h, "hang");
  println(show(sseConnect("http://${h}/hang", plain())));
  disconnect(a); disconnect(b); disconnect(c); disconnect(d)
}

func two(h: string, c: StreamConn) -> () ! {IO @limit=2, Stream} {
  let r = selectEventsWith([sourceOfConn(c, "s", 0)], { idleTimeoutMs: 0, maxDurationMs: 0 }, \e. { println(show(e)); true });
  println("not reached ${show(r)}")
}
export func handlerLimit(h: string) -> () ! {IO, Stream} { let c = sse(h, "sse"); two(h, c); println("after") }
func three(h: string, c: StreamConn) -> SelectStopReason ! {IO @limit=3, Stream} =
  selectEventsWith([sourceOfConn(c, "s", 0)], { idleTimeoutMs: 0, maxDurationMs: 0 }, \e. { println(show(e)); true })
export func handlerOver(h: string) -> () ! {IO, Stream} { let c = sse(h, "sse"); println(show(three(h, c))); disconnect(c) }
func registerLimited(c: StreamConn) -> () ! {IO @limit=1, Stream} = onEvent(c, say)
func runLimited(c: StreamConn) -> () ! {Stream @limit=1, IO} = runEventLoop(c)
export func limitOfTheLoop(h: string) -> () ! {IO, Stream} { let c = sse(h, "sse"); registerLimited(c); runLimited(c); disconnect(c) }
func sends(c: StreamConn) -> () ! {Stream @limit=2, IO} {
  println(show(transmit(c, "1"))); println(show(transmit(c, "2"))); println(show(transmit(c, "3")))
}
export func sendLimit(h: string) -> () ! {IO, Stream} { let c = ws(h, "ws-echo"); sends(c); println("after") }

export func idle(h: string) -> () ! {IO, Stream} {
  let c = sse(h, "hang"); skipToData(c);
  println(show(selectEventsWith([sourceOfConn(c, "s", 0)], { idleTimeoutMs: 20, maxDurationMs: 0 }, say)));
  onEvent(c, say); runEventLoop(c);
  selectEvents([sourceOfConn(c, "s", 0)], say);
  println(show(status(c)));
  disconnect(c)
}
export func ceiling(h: string) -> () ! {IO, Stream} {
  let c = sse(h, "hang"); skipToData(c);
  println(show(selectEventsWith([sourceOfConn(c, "s", 0)], { idleTimeoutMs: 0, maxDurationMs: 20 }, say)));
  disconnect(c)
}
export func badOptions(h: string) -> () ! {IO, Stream} {
  let c = sse(h, "sse"); println("before");
  println(show(selectEventsWith([sourceOfConn(c, "s", 0)], { idleTimeoutMs: 0 - 1, maxDurationMs: 0 }, say)))
}
export func noSources(h: string) -> () ! {IO, Stream} { println("before"); selectEvents([], say) }
export func badHandles(h: string) -> () ! {IO, Stream} { println(show(status(StreamConn(77)))); disconnect(StreamConn(77)); println(show(transmit(StreamConn(77), "x"))); runEventLoop(StreamConn(77)) }

-- Go stops the run from outside while the loop waits.
export func cancelled(h: string) -> () ! {IO, Stream} {
  let c = sse(h, "hang"); let w = ws(h, "ws-cancel");
  onEvent(c, \e. { println(show(e)); if isData(e) then { println(show(transmit(w, "cancel"))); true } else match e { StreamError(_) => false, _ => true } });
  runEventLoop(c); println("after"); disconnect(c); disconnect(w)
}
-- The server sends more events than the buffer holds.
export func stopsEarly(h: string) -> () ! {IO, Stream} {
  let c = sse(h, "many?n=3000"); skipToData(c); disconnect(c); println("done")
}

type Gate = Shut | OpenFor(int)
type Policy = { gate: Gate, seen: [string] }
func step(s: Policy, f: BridgeFrame) -> (Policy, Verdict) ! {IO} {
  println("${show(s.gate)} ${show(f)}");
  let t = { s | seen: show(f) :: s.seen };
  match f {
    ClientText("drop") => (t, Drop),
    ClientText("stop") => (t, CloseBridge(4001, "enough")),
    ClientText(_) => ({ t | gate: OpenFor(length(t.seen)) }, Forward),
    ClientBin(_) => (t, ReplaceBin(fromString("BIN"))),
    UpText(x) => (t, ReplaceText("<${x}>")),
    UpBin(_) => ({ t | gate: Shut }, Forward)
  }
}
export func relay(h: string) -> () ! {IO, Stream} {
  let r = bridge(ws(h, "ws-script"), ws(h, "ws-echo"), { gate: Shut, seen: [] }, step);
  println(show(r))
}
export func relayFails(h: string) -> () ! {IO, Stream} {
  println(show(bridge(ws(h, "ws-script"), ws(h, "ws-echo"), 5, \n f. (boom(0), Forward))))
}
export func relayExits(h: string) -> () ! {IO, Stream} {
  println(show(bridge(ws(h, "ws-script"), ws(h, "ws-echo"), 5, \n f. { exit(6); (n, Forward) })))
}
func small(a: StreamConn, b: StreamConn) -> string ! {IO, Stream @limit=5} = show(bridge(a, b, 0, \n f. (n + 1, Forward)))
export func relayLimit(h: string) -> () ! {IO, Stream} { let a = ws(h, "ws-script"); let b = ws(h, "ws-echo"); println(small(a, b)) }
`

// streamServer answers for one run. transcript is what its scripted WebSocket
// client was sent.
type streamServer struct {
	*httptest.Server
	cancel     func()
	open       sync.WaitGroup // requests that have not ended
	mu         sync.Mutex
	transcript []string
	sockets    []*websocket.Conn
	ending     bool
}

// shutDown ends every request of a run and waits for it.
func (s *streamServer) shutDown() {
	s.CloseClientConnections()
	s.mu.Lock()
	s.ending = true
	for _, c := range s.sockets {
		c.Close()
	}
	s.mu.Unlock()
	s.open.Wait()
	s.Close()
}

func (s *streamServer) note(format string, args ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.transcript = append(s.transcript, fmt.Sprintf(format, args...))
}

func newStreamServer(t *testing.T) *streamServer {
	t.Helper()
	s := &streamServer{cancel: func() {}}
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mux := http.NewServeMux()
	handle := func(path string, f http.HandlerFunc) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			s.open.Add(1)
			defer s.open.Done()
			w.Header()["Date"] = nil // the program sees the headers
			f(w, r)
		})
	}
	sse := func(path string, f http.HandlerFunc) {
		handle(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			f(w, r)
		})
	}
	socket := func(path string, f func(*websocket.Conn)) {
		handle(path, func(w http.ResponseWriter, r *http.Request) {
			c, err := up.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer c.Close()
			s.mu.Lock()
			s.sockets = append(s.sockets, c)
			ending := s.ending // the client may have come and gone already
			s.mu.Unlock()
			if !ending {
				f(c)
			}
		})
	}
	sse("/sse", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "data: hi %s\n\nevent: delta\ndata: a\ndata: é\n\n: comment\n\ndata: last\n\n", r.Header.Get("X-Test"))
	})
	sse("/many", func(w http.ResponseWriter, r *http.Request) {
		n := 0
		_, _ = fmt.Sscan(r.URL.Query().Get("n"), &n)
		for i := range n {
			if _, err := fmt.Fprintf(w, "data: %d\n\n", i); err != nil {
				return
			}
		}
	})
	sse("/hang", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: only\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	sse("/drop", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "data: cut\n\n")
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	})
	sse("/echo-sse", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "data: %q\n\n", body)
	})
	handle("/echo-lines", func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(w, r.Body) })
	handle("/echo-500", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.Copy(w, r.Body)
	})
	socket("/ws-echo", func(c *websocket.Conn) {
		for {
			kind, data, err := c.ReadMessage()
			if err != nil || c.WriteMessage(kind, data) != nil {
				return
			}
		}
	})
	socket("/ws-close", func(c *websocket.Conn) {
		_ = c.WriteMessage(websocket.TextMessage, []byte("first"))
		_ = c.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, "moving"))
		_, _, _ = c.ReadMessage()
	})
	socket("/ws-cancel", func(c *websocket.Conn) {
		if _, _, err := c.ReadMessage(); err == nil {
			s.cancel()
		}
		_, _, _ = c.ReadMessage()
	})
	socket("/ws-dropping", func(c *websocket.Conn) {
		_ = c.WriteMessage(websocket.TextMessage, []byte("one"))
		_ = c.WriteMessage(websocket.TextMessage, []byte("drop"))
		_, _, err := c.ReadMessage()
		s.note("%v", err)
	})
	socket("/ws-script", func(c *websocket.Conn) {
		for _, m := range []struct {
			kind    int
			text    string
			answers bool
		}{
			{websocket.TextMessage, "one", true}, {websocket.TextMessage, "drop", false},
			{websocket.BinaryMessage, "raw", true}, {websocket.TextMessage, "two", true},
			{websocket.TextMessage, "stop", false},
		} {
			if c.WriteMessage(m.kind, []byte(m.text)) != nil {
				return
			}
			if m.answers {
				kind, data, err := c.ReadMessage()
				if err != nil {
					s.note("%v", err)
					return
				}
				s.note("%d %s", kind, data)
			}
		}
		_, _, err := c.ReadMessage()
		s.note("%v", err)
	})
	s.Server = httptest.NewServer(mux)
	return s
}

var (
	streamPort   = regexp.MustCompile(`127\.0\.0\.1:\d+(->127\.0\.0\.1:\d+)?`)
	recursionTip = regexp.MustCompile(`(exceeded)\. First check .*?--max-recursion-depth`)
	streamSource = regexp.MustCompile(`StreamSource\(\d+\)`) // the numbers go on from run to run
)

// streamFits is how deep a handler may recurse below the entry function and the
// four calls of deepOn, with a limit of 1000.
const streamFits = 994

const (
	sseEvents = "Opened(\"SSE\")\nSSEData(\"message\", \"hi yes\")\nSSEData(\"delta\", \"a\\né\")\nSSEData(\"message\", \"last\")\nClosed(0, \"SSE stream ended\")\n"
	allCaps   = "IO,FS,Stream"
)

type streamCase struct {
	entry      string
	stdin      string
	code       int
	out        string // the whole output
	errOut     string // part of stderr
	transcript string // what the scripted WebSocket client was sent
	leavesOpen bool   // the program ends without closing its connections
}

var streamCases = []streamCase{
	{entry: "events", out: `Ok({headers: [{name: "Content-Length", value: "68"}, {name: "Content-Type", value: "text/event-stream"}], status: 200})
Open
` + sseEvents + `StreamClosed
Err(ProtocolError("stream connection 1 not found or already closed"))
`},
	{entry: "posts", out: `Opened("SSE-POST")
SSEData("message", "\"one\\ntwo\"")
Closed(0, "SSE stream ended")
Opened("NDJSON-POST")
SSEData("message", "{\"a\":1}")
SSEData("message", "{\"b\":2}")
Closed(0, "NDJSON stream ended")
Ok({headers: [{name: "Content-Length", value: "3"}, {name: "Content-Type", value: "text/plain; charset=utf-8"}], status: 500})
Opened("HTTP-POST")
SSEData("message", "x")
SSEData("message", "y")
Closed(0, "NDJSON stream ended")
`},
	{entry: "refused", out: `Err(ConnectionFailed("SSE expected Content-Type text/event-stream, got \"\" (HTTP 500)"))
Err(ConnectionFailed("NDJSON POST HTTP error: 500 500 Internal Server Error"))
Err(ConnectionFailed("WebSocket dial failed: HTTP 200: websocket: bad handshake"))
Err(ConnectionFailed("E_STREAM_PROTOCOL_ERROR: unsupported protocol \"ftp\" (expected wss:// or ws://)"))
`},
	{entry: "sockets", out: `Open
Ok(())
Ok(())
Err(ProtocolError("sseResponse is only available for HTTP-backed stream connections"))
Opened("")
Message("héllo")
Binary("raw")
Ok(())
Message("bye")
Err(ConnectionFailed("connection not found"))
StreamClosed
`},
	{entry: "readOnly", out: "Err(ProtocolError(\"SSE connections are read-only; use WebSocket for bidirectional messaging\"))\n"},
	{entry: "peerCloses", out: "Opened(\"\")\nMessage(\"first\")\nClosed(1001, \"moving\")\n"},
	{entry: "peerDrops", out: `Opened("SSE")
SSEData("message", "cut")
StreamError(ProtocolError("SSE read error: unexpected EOF"))
`},
	{entry: "withs", out: strings.Replace(sseEvents, "hi yes", "hi ", 1) + `Ok(StreamConn(1))
Opened("")
Message("first")
Closed(1001, "moving")
Ok(StreamConn(2))
`},
	{entry: "stdin", stdin: "hello\nstop\nmore\nlast", out: `SourceText("in", "hello")
SourceText("in", "stop")
HandlerStopped
SourceText("in", "more")
SourceText("in", "last")
AllSourcesClosed
`},
	{entry: "sources", stdin: "hello\n", out: "SourceText(\"in\", \"hello\")\nOk(())\nMessage(\"hello\")\nHandlerStopped\n"},
	{entry: "loop", out: loopOutput()},
	{entry: "late", out: "300\n" + marked(30) + marked(10)},
	{entry: "noHandler", leavesOpen: true, code: 1, out: "before\n", errOut: "_stream_runEventLoop: no handler registered (call onEvent first)"},
	{entry: "gone", code: 1, out: "before\n", errOut: "_stream_onEvent: connection 1 not found"},
	{entry: "failures", out: failed("RT001: integer division by zero at streams.ail:157:35") + failed("RT010: unreachable code reached: no B") +
		failed("readFile: open missing.txt: no such file or directory") + failed("RT_REC_003: max recursion depth 1000 exceeded") + "go on\n10\n"},
	{entry: "loopFailure", out: `Opened("SSE")
StreamError(Timeout("handler error: RT001: integer division by zero at streams.ail:157:35"))
after
`},
	{entry: "depth", out: "1 HandlerStopped\n2 HandlerStopped\n3 HandlerStopped\ntrue\n"},
	{entry: "fits", out: "back\nback\nback\nHandlerStopped\n"},
	{entry: "tooDeep", out: "back\nback\nback\nHandlerError(\"RT_REC_003: max recursion depth 1000 exceeded\")\n"},
	{entry: "exits", leavesOpen: true, code: 7, out: "Opened(\"SSE\")\n"},
	{entry: "exitsSelect", leavesOpen: true, out: "Opened(\"SSE\")\nSSEData(\"message\", \"hi yes\")\n"},
	{entry: "closesItself", out: "Opened(\"SSE\")\nSSEData(\"message\", \"only\")\nStreamClosed\nafter\n"},
	{entry: "opensAnother", out: nestedOutput()},
	{entry: "tooMany", out: "Err(ConnectionFailed(\"E_STREAM_CONNECTION_LIMIT: maximum 4 concurrent connections reached\"))\n"},
	{entry: "handlerLimit", leavesOpen: true, code: 1, out: "Opened(\"SSE\")\nSSEData(\"message\", \"hi yes\")\n", errOut: "effect 'IO' budget exhausted: semantic limit=2, used=2"},
	{entry: "handlerOver", out: `Opened("SSE")
SSEData("message", "hi yes")
SSEData("delta", "a\né")
HandlerError("effect 'IO' budget exhausted: semantic limit=3, used=3 (physical: 3)\nHint: Increase the budget with @limit=N or refactor to use fewer IO operations")
`},
	{entry: "limitOfTheLoop", out: sseEvents},
	{entry: "sendLimit", leavesOpen: true, code: 1, out: "Ok(())\nOk(())\n", errOut: "effect 'Stream' budget exhausted: semantic limit=2, used=2"},
	{entry: "idle", out: `StreamError(Timeout("idle timeout after 20ms"))
IdleTimedOut
StreamError(Timeout("idle timeout after 50ms"))
StreamError(Timeout("idle timeout after 50ms"))
Open
`},
	{entry: "ceiling", out: "StreamError(Timeout(\"max duration 20ms exceeded\"))\nMaxDurationReached\n"},
	{entry: "badOptions", leavesOpen: true, code: 1, out: "before\n", errOut: "opts.idleTimeoutMs must be >= 0, got -1"},
	{entry: "noSources", code: 1, out: "before\n", errOut: "_stream_select_events: selectEvents: no sources provided"},
	{entry: "badHandles", code: 1, out: "StreamClosed\nErr(ConnectionFailed(\"connection not found\"))\n", errOut: "_stream_runEventLoop: connection 77 not found"},
	{entry: "cancelled", out: `Opened("SSE")
SSEData("message", "only")
Ok(())
StreamError(ProtocolError("SSE read error: context canceled"))
after
`},
	{entry: "stopsEarly", out: "done\n"},
	{entry: "relay", transcript: "1 <one>\n2 BIN\n1 <two>\nwebsocket: close 4001: enough", out: `Shut ClientText("one")
OpenFor(1) UpText("one")
OpenFor(1) ClientText("drop")
OpenFor(1) ClientBin(<bytes:726177>)
OpenFor(1) UpBin(<bytes:42494e>)
Shut ClientText("two")
OpenFor(6) UpText("two")
OpenFor(6) ClientText("stop")
({gate: OpenFor(6), seen: ["ClientText(\"stop\")", "UpText(\"two\")", "ClientText(\"two\")", "UpBin(<bytes:42494e>)", "ClientBin(<bytes:726177>)", "ClientText(\"drop\")", "UpText(\"one\")", "ClientText(\"one\")"]}, ClosedByVerdict(4001, "enough"))
`},
	{entry: "relayFails", transcript: bridgeFailed, out: "(5, StepFailed(\"step failed: RT001: integer division by zero at streams.ail:157:35\"))\n"},
	{entry: "relayExits", leavesOpen: true, code: 6},
	{entry: "relayLimit", transcript: "1 one\n" + bridgeFailed, out: `(2, StepFailed("BudgetExhausted: effect 'Stream' budget exhausted: semantic limit=5, used=5 (physical: 5) at stream.recv\nHint: Increase the budget with @limit=N or refactor to use fewer Stream operations"))
`},
}

const bridgeFailed = "websocket: close 1011 (internal server error): bridge step failed"

// loopOutput is what the entry function loop prints: 40 events and the end, one
// per round, the last one first.
func loopOutput() string {
	heard := []string{`"closed:SSE stream ended;"`}
	for i := 39; i >= 0; i-- {
		heard = append(heard, fmt.Sprintf(`"message:%d;"`, i))
	}
	return `41 41 Some("HandlerStopped") Idle [` + strings.Join(heard, ", ") + "]\n"
}

// eachEvent is sseEvents with every line rewritten.
func eachEvent(f func(line string) string) string {
	var b strings.Builder
	for line := range strings.Lines(sseEvents) {
		b.WriteString(f(line))
	}
	return b.String()
}

func marked(n int) string {
	return eachEvent(func(line string) string {
		return fmt.Sprintf(`Mark(%d, {more: [Mark(%d, {more: [], tag: "in"})], tag: "t%d"}) %d %s`, n, n+1, n, n+1, line)
	})
}

func nestedOutput() string {
	inner := eachEvent(func(line string) string { return "  inner " + line + line })
	return eachEvent(func(line string) string {
		if strings.HasPrefix(line, "SSEData") {
			return "outer " + line + inner
		}
		return "outer " + line
	})
}

func failed(why string) string {
	return fmt.Sprintf("Opened(\"SSE\")\nStreamError(Timeout(\"handler error: %s\"))\nHandlerError(\"%s\")\n", why, why)
}

type streamRun struct {
	engineRun
	transcript string
}

// writeStreamProgram changes to a new directory with the program in it.
func writeStreamProgram(t *testing.T) string {
	t.Helper()
	streamws.Register()
	t.Cleanup(func() { effects.RegisterStreamTransport("ws", nil) })
	for _, proxy := range []string{"HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(proxy, "")
	}
	return writeModules(t, strings.ReplaceAll(streamProgram, "@FITS@", fmt.Sprint(streamFits)))
}

func (c streamCase) run(t *testing.T, file string, opts Options) streamRun {
	t.Helper()
	server := newStreamServer(t)
	defer server.shutDown()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server.cancel = cancel

	in, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	_, _ = w.WriteString(c.stdin)
	w.Close()
	defer func(old *os.File) { os.Stdin = old }(os.Stdin)
	os.Stdin = in

	host := strings.TrimPrefix(server.URL, "http://")
	opts.Filename, opts.Entry, opts.ArgsJSON = file, c.entry, fmt.Sprintf("%q", host)
	opts.Quiet, opts.RelaxModules, opts.Print, opts.MaxRecursionDepth = true, true, true, 1000
	opts.Stream.AllowHTTP, opts.Stream.AllowLocalhost = true, true
	if c.entry == "idle" {
		opts.Stream.IdleTimeout = "50ms" // for the loops without options of their own
	}
	if opts.Caps == "" {
		opts.Caps = allCaps
	}
	var r streamRun
	r.code, r.out, r.errOut = captureRunStreams(t, func() int { return Run(ctx, opts) })
	scrub := func(s string) string {
		s = streamPort.ReplaceAllString(s, "HOST")
		s = recursionTip.ReplaceAllString(s, "$1")
		return streamSource.ReplaceAllString(traceNoise.ReplaceAllString(s, ""), "StreamSource(N)")
	}
	// The VM adds a place to an error on stderr, never to one the program reads.
	r.out, r.errOut = scrub(r.out), vmErrorPlace.ReplaceAllString(scrub(r.errOut), "")
	if !c.leavesOpen { // the transcript is complete when the requests have ended
		closed := make(chan struct{})
		go func() { server.open.Wait(); close(closed) }()
		select {
		case <-closed:
		case <-time.After(30 * time.Second):
			t.Error("the program ended, but a connection it closed is still open")
		}
		server.mu.Lock()
		defer server.mu.Unlock()
		r.transcript = strings.Join(server.transcript, "\n")
	}
	return r
}

var strictVM, onEvaluator = Options{BytecodeMode: true, StrictBytecode: true}, Options{Evaluator: true}

func TestStreamsMatchOnBothEngines(t *testing.T) {
	file := writeStreamProgram(t)
	for _, c := range streamCases {
		t.Run(c.entry, func(t *testing.T) {
			same := func(what string, set func(*Options)) streamRun {
				t.Helper()
				a, b := strictVM, onEvaluator
				set(&a)
				set(&b)
				got, want := c.run(t, file, a), c.run(t, file, b)
				if got != want {
					t.Errorf("%s differs\nVM:        %+v\nevaluator: %+v", what, got, want)
				}
				return got
			}
			r := same("the run", func(*Options) {})
			if r.code != c.code || r.out != c.out || !strings.Contains(r.errOut, c.errOut) || c.errOut == "" && r.errOut != "" || r.transcript != c.transcript {
				t.Errorf("exit %d, stderr %q, transcript %q, output\n%s\nwant exit %d, stderr with %q, transcript %q, output\n%s",
					r.code, r.errOut, r.transcript, r.out, c.code, c.errOut, c.transcript, c.out)
			}
			r = same("the trace", func(o *Options) { o.EmitTrace = "jsonl" })
			if !strings.Contains(r.out, "module_end") || !strings.Contains(r.out, `"effect_name":"Stream"`) && c.entry != "noSources" {
				t.Errorf("no Stream call in the trace: %+v", r)
			}
			same("the budget report", func(o *Options) { o.BudgetReport = "json" })
		})
	}
}

// Without Stream nothing connects. Without IO the first line a handler prints
// fails, and that is the handler's error, not the loop's.
func TestStreamsNeedTheirCapabilities(t *testing.T) {
	file := writeStreamProgram(t)
	for _, c := range streamCases {
		t.Run(c.entry, func(t *testing.T) {
			c.leavesOpen = true
			for _, missing := range []string{"Stream", "IO"} {
				a, b := strictVM, onEvaluator
				a.Caps = strings.ReplaceAll(strings.ReplaceAll(allCaps, missing+",", ""), ","+missing, "")
				b.Caps = a.Caps
				got, want := c.run(t, file, a), c.run(t, file, b)
				if got != want {
					t.Errorf("without %s\nVM:        %+v\nevaluator: %+v", missing, got, want)
				}
				if missing == "Stream" && c.entry != "badHandles" && got.out != "" && c.entry != "noSources" || got.code == 0 && missing == "Stream" {
					t.Errorf("without %s: %+v", missing, got)
				}
			}
		})
	}
}

// The cases above call every built-in of the package on the VM.
func TestStreamCasesCoverTheList(t *testing.T) {
	first := slices.Index(bytecode.EffectBuiltinNames, "__stream_connect")
	last := slices.Index(bytecode.EffectBuiltinNames, "__stream_bridge")
	if first < 0 || last-first != 16 {
		t.Fatalf("the block is gone: %d..%d", first, last)
	}
	calls := map[string]int{}
	for _, ir := range bytecode.EffectBuiltinNames[first : last+1] {
		spec, ok := builtins.GetSpec(ir[1:])
		if !ok {
			t.Fatalf("%s is not registered", ir)
		}
		impl := spec.Impl
		defer func() { spec.Impl = impl }()
		spec.Impl = func(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
			calls[ir]++
			return impl(ctx, args)
		}
	}
	file := writeStreamProgram(t)
	for _, c := range streamCases {
		c.run(t, file, strictVM)
	}
	for _, ir := range bytecode.EffectBuiltinNames[first : last+1] {
		if calls[ir] == 0 {
			t.Errorf("no case calls %s", ir)
		}
	}
}

// A program that disconnects leaves nothing running, whatever ended its loop.
func TestStreamsLeaveNoGoroutines(t *testing.T) {
	file := writeStreamProgram(t)
	for engine, opts := range map[string]Options{"VM": strictVM, "evaluator": onEvaluator} {
		before := runtime.NumGoroutine()
		for _, c := range streamCases {
			if !c.leavesOpen {
				c.run(t, file, opts)
			}
		}
		deadline := time.Now().Add(30 * time.Second)
		for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if n := runtime.NumGoroutine(); n > before {
			stacks := make([]byte, 1<<20)
			t.Errorf("%s: %d goroutines before, %d after\n%s", engine, before, n, stacks[:runtime.Stack(stacks, true)])
		}
	}
}

// The handler belongs to one engine and the loop that calls it runs on the
// other. The function that registered it has returned, on either side.
const lateAcrossEngines = `module latecross
import std/io (println, exit)
import std/result (Ok, Err)
import std/stream (connect, sseConnect, onEvent, runEventLoop, disconnect, sourceOfConn, selectEventsWith, StreamConn, StreamEvent, SSEData, Closed, SelectStopReason)
import std/stream/bridge (bridge, BridgeFrame, ClientText, Verdict, Drop, CloseBridge)

type Seen = Seen(int, [StreamEvent]) | Nothing
pure func isLast(e: StreamEvent) -> bool = match e { Closed(_, _) => true, _ => false }
func opened(h: string) -> StreamConn ! {IO, Stream} = match sseConnect("http://${h}/sse", { headers: [] }) { Ok(c) => c, Err(_) => { exit(9); StreamConn(0) } }
func dial(h: string, p: string) -> StreamConn ! {IO, Stream} = match connect("ws://${h}/${p}", { headers: [] }) { Ok(c) => c, Err(_) => { exit(9); StreamConn(0) } }

pure func boomVM(n: int) -> int = 7 / n
pure func boomEval(n: int) -> int { let _ = @EVALUATOR_ONLY@; 7 / n }
func registerVM(c: StreamConn, s: Seen) -> () ! {IO, Stream} = onEvent(c, \e. { println("vm ${show(s)} ${show(e)}"); not isLast(e) })
func registerEval(c: StreamConn, s: Seen) -> () ! {IO, Stream} { let _ = @EVALUATOR_ONLY@; onEvent(c, \e. { println("eval ${show(s)} ${show(e)}"); not isLast(e) }) }
func loopVM(c: StreamConn) -> () ! {IO, Stream} = runEventLoop(c)
func loopEval(c: StreamConn) -> () ! {IO, Stream} { let _ = @EVALUATOR_ONLY@; runEventLoop(c) }
func selectVM(c: StreamConn, f: StreamEvent -> bool ! {IO}) -> SelectStopReason ! {IO, Stream} =
  selectEventsWith([sourceOfConn(c, "s", 0)], { idleTimeoutMs: 0, maxDurationMs: 0 }, f)
func selectEval(c: StreamConn, f: StreamEvent -> bool ! {IO}) -> SelectStopReason ! {IO, Stream} {
  let _ = @EVALUATOR_ONLY@; selectEventsWith([sourceOfConn(c, "s", 0)], { idleTimeoutMs: 0, maxDurationMs: 0 }, f)
}
func stepEval(s: Seen, f: BridgeFrame) -> (Seen, Verdict) ! {IO} {
  let _ = @EVALUATOR_ONLY@; println("${show(s)} ${show(f)}");
  (Seen(1, []), match f { ClientText("drop") => CloseBridge(4001, "enough"), _ => Drop })
}
func relayEval(a: StreamConn, b: StreamConn, step: (Seen, BridgeFrame) -> (Seen, Verdict) ! {IO}) -> string ! {IO, Stream} {
  let _ = @EVALUATOR_ONLY@; show(bridge(a, b, Nothing, step))
}

export func vmThenEval(h: string) -> () ! {IO, Stream} { let c = opened(h); registerVM(c, Seen(1, [SSEData("a", "b")])); loopEval(c); disconnect(c) }
export func evalThenVM(h: string) -> () ! {IO, Stream} { let c = opened(h); registerEval(c, Seen(1, [SSEData("a", "b")])); loopVM(c); disconnect(c) }
export func vmThenEvalThenVM(h: string) -> () ! {IO, Stream} {
  let c = opened(h); registerVM(c, Nothing); let d = opened(h);
  onEvent(d, \e. if isLast(e) then { loopEval(c); false } else true);
  loopVM(d); disconnect(c); disconnect(d)
}
export func selects(h: string) -> () ! {IO, Stream} {
  let c = opened(h); println(show(selectEval(c, \e. { println(show(e)); true && boomVM(0) == 0 }))); disconnect(c);
  let d = opened(h); println(show(selectVM(d, \e. { println(show(e)); boomEval(0) == 0 }))); disconnect(d);
  let f = opened(h); println(show(selectEval(f, \e. not isLast(e)))); disconnect(f)
}
export func exits(h: string) -> () ! {IO, Stream} { let c = opened(h); println(show(selectEval(c, \e. { println(show(e)); exit(5); true }))) }
export func relays(h: string) -> () ! {IO, Stream} {
  let a = dial(h, "ws-dropping"); let b = dial(h, "ws-echo"); println(show(bridge(a, b, Nothing, stepEval)));
  let c = dial(h, "ws-dropping"); let d = dial(h, "ws-echo");
  println(relayEval(c, d, \s f. { println("${show(s)} ${show(f)}"); (Seen(2, []), match f { ClientText("drop") => CloseBridge(4001, "enough"), _ => Drop }) }))
}
`

func TestLateCallbacksCrossEngines(t *testing.T) {
	writeStreamProgram(t)
	file := writeModules(t, lateAcrossEngines)
	mark := func(engine, seen string) string {
		return eachEvent(func(line string) string { return engine + " " + seen + " " + strings.Replace(line, "hi yes", "hi ", 1) })
	}
	why := `HandlerError("RT001: integer division by zero at latecross.ail:`
	for _, c := range []streamCase{
		{entry: "vmThenEval", out: mark("vm", `Seen(1, [SSEData("a", "b")])`)},
		{entry: "evalThenVM", out: mark("eval", `Seen(1, [SSEData("a", "b")])`)},
		{entry: "vmThenEvalThenVM", out: mark("vm", "Nothing")},
		{entry: "selects"},
		{entry: "exits", leavesOpen: true, code: 5, out: "Opened(\"SSE\")\n"},
		{entry: "relays", transcript: bridgeEnough + "\n" + bridgeEnough, out: "Nothing ClientText(\"one\")\nSeen(1, []) ClientText(\"drop\")\n(Seen(1, []), ClosedByVerdict(4001, \"enough\"))\n" +
			"Nothing ClientText(\"one\")\nSeen(2, []) ClientText(\"drop\")\n(Seen(2, []), ClosedByVerdict(4001, \"enough\"))\n"},
	} {
		got, want := c.run(t, file, Options{BytecodeMode: true}), c.run(t, file, onEvaluator)
		if want.errOut != "" {
			t.Errorf("%s: %s", c.entry, want.errOut)
		}
		if !strings.Contains(got.errOut, "run on the evaluator") {
			t.Errorf("%s: nothing crosses: %q", c.entry, got.errOut)
		}
		got.errOut = "" // --bytecode names the functions that cross
		if got != want {
			t.Errorf("%s differs\nVM:        %+v\nevaluator: %+v", c.entry, got, want)
		}
		if got.code != c.code || c.out != "" && got.out != c.out || got.transcript != c.transcript || c.entry == "selects" && strings.Count(got.out, why) != 2 {
			t.Errorf("%s: %+v\nwant %+v", c.entry, got, c)
		}
	}
}

const bridgeEnough = "websocket: close 4001: enough"
