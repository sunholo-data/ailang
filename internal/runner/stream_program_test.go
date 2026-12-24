package runner

// streamProgram is the program of stream_engines_test.go. Its entry functions
// take the address of a streamServer.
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
