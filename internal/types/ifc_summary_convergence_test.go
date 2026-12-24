package types

import (
	"strings"
	"testing"
)

// M-IFC-SUMMARY-CONVERGENCE: summariseModule must converge with finite
// summaries on ordinary recursive code — mutual recursion + HOF combinators,
// self-recursive record rebuilds with ++, function-typed fields in recursive
// state records, and cross-lambda mutual cycles — while preserving every
// information-flow demand (soundness).

// Shape 1: Mutual recursion + HOF combinator chain + list-literal recursion
// (reduced from ple-harness bench/ailang_gaps/ifc_summary_size.ail).
const convergenceMutualHOFSrc = `module test/conv_hof
import std/list (map, filter, flatMap, foldl, reverse, find, any, length as listLength, range, zip as zipList)
import std/map (Map, lookup)
import std/option (Option, Some, None, getOrElse)
import std/string (toLower, startsWith, substring, length as strLength, stringToFloat, split, join)

type Val = N(float) | S(string) | B(bool) | Blank | Fault(string)
type Expr = Lit(Val) | Ref(string, int, int) | Area(string, int, int, int, int)
  | Bin(string, Expr, Expr) | Neg(Expr) | Call(string, [Expr])

func sink(s: string{not secret}) -> () = ()

pure func key(sheet: string, row: int, col: int) -> string = "${toLower(sheet)}!${show(row)}:${show(col)}"

pure func readCell(k: string, known: Map[string, Val], pending: Map[string, bool]) -> Option[Val] =
  if getOrElse(lookup(pending, k), false) then None else Some(getOrElse(lookup(known, k), Blank))

pure func eval(e: Expr, m: Map[string, Val], q: Map[string, bool]) -> Option[Val] = match e {
  Lit(v) => Some(v),
  Ref(s, r, c) => readCell(key(s, r, c), m, q),
  Area(_, _, _, _, _) => None,
  Neg(x) => match eval(x, m, q) { Some(v) => Some(v), None => None },
  Bin(_, a, b) => match (eval(a, m, q), eval(b, m, q)) { (Some(x), Some(_)) => Some(x), _ => None },
  Call(f, xs) => callFn(f, xs, m, q)
}

pure func spread(e: Expr, m: Map[string, Val], q: Map[string, bool]) -> Option[[Val]] = match e {
  Area(s, r1, c1, r2, c2) => allKnown(flatMap(\r. map(\c. readCell(key(s, r, c), m, q), range(c1, c2 + 1)), range(r1, r2 + 1)), []),
  _ => match eval(e, m, q) { Some(v) => Some([v]), None => None }
}

pure func allKnown(xs: [Option[Val]], acc: [Val]) -> Option[[Val]] = match xs {
  [] => Some(reverse(acc)),
  Some(v) :: rest => allKnown(rest, v :: acc),
  None :: _ => None
}

pure func spreadAll(xs: [Expr], m: Map[string, Val], q: Map[string, bool]) -> Option[[Val]] =
  foldl(\acc x. match (acc, spread(x, m, q)) { (Some(a), Some(b)) => Some(a ++ b), _ => None }, Some([]), xs)

pure func numbers(vs: [Val]) -> [float] = flatMap(\v. match v { N(x) => [x], _ => [] }, vs)
pure func sum(xs: [float]) -> float = foldl(\a x. a + x, 0.0, xs)
pure func firstFault(vs: [Val]) -> Option[Val] = find(\v. match v { Fault(_) => true, _ => false }, vs)

pure func over(xs: [Expr], m: Map[string, Val], q: Map[string, bool], f: [float] -> Val) -> Option[Val] = match spreadAll(xs, m, q) {
  None => None,
  Some(vs) => match firstFault(vs) { Some(x) => Some(x), None => Some(f(numbers(vs))) }
}

pure func callFn(f: string, xs: [Expr], m: Map[string, Val], q: Map[string, bool]) -> Option[Val] =
  if f == "SUM" then over(xs, m, q, \ns. N(sum(ns)))
  else if f == "MAX" then over(xs, m, q, \ns. match ns { [] => N(0.0), n :: rest => N(foldl(\a x. if x > a then x else a, n, rest)) })
  else if f == "MIN" then over(xs, m, q, \ns. match ns { [] => N(0.0), n :: rest => N(foldl(\a x. if x < a then x else a, n, rest)) })
  else if f == "COUNT" then over(xs, m, q, \ns. N(0.0))
  else match (f, xs) {
    ("IF", c :: a :: rest) => match eval(c, m, q) {
      None => None,
      Some(v) => match rest { [b] => eval(b, m, q), _ => eval(a, m, q) }
    },
    ("SUMIFS", target :: conds) => match spread(target, m, q) {
      None => None,
      Some(ts) => match masks(conds, m, q, map(\_. true, ts)) { None => None, Some(_) => Some(N(0.0)) }
    },
    ("SUMIF", [area, cond, target]) => callFn("SUMIFS", [target, area, cond], m, q),
    ("COUNTIF", [area, cond]) => match (spread(area, m, q), masks([area, cond], m, q, [])) {
      (Some(_), _) => eval(cond, m, q),
      _ => None
    },
    _ => None
  }

pure func masks(conds: [Expr], m: Map[string, Val], q: Map[string, bool], ok: [bool]) -> Option[[bool]] = match conds {
  [] => Some(ok),
  area :: cond :: rest => match (spread(area, m, q), eval(cond, m, q)) {
    (Some(vs), Some(_)) => masks(rest, m, q, map(\t. match t { (o, _) => o }, zipList(ok, vs))),
    _ => None
  },
  _ => None
}

pure func binary(ops: [string], sub: ([string], string) -> Option[(Expr, [string])], ts: [string], s: string) -> Option[(Expr, [string])] = match sub(ts, s) {
  Some((a, rest)) => binaryRest(ops, sub, a, rest, s),
  None => None
}

pure func binaryRest(ops: [string], sub: ([string], string) -> Option[(Expr, [string])], a: Expr, ts: [string], s: string) -> Option[(Expr, [string])] = match ts {
  op :: rest => if any(\o. o == op, ops) then match sub(rest, s) {
    Some((b, more)) => binaryRest(ops, sub, Bin(op, a, b), more, s),
    None => None
  } else Some((a, ts)),
  [] => Some((a, []))
}

pure func comparison(ts: [string], s: string) -> Option[(Expr, [string])] = binary(["=", "<"], joined, ts, s)
pure func joined(ts: [string], s: string) -> Option[(Expr, [string])] = binary(["&"], additive, ts, s)
pure func additive(ts: [string], s: string) -> Option[(Expr, [string])] = binary(["+", "-"], unary, ts, s)
pure func unary(ts: [string], s: string) -> Option[(Expr, [string])] = match ts {
  "-" :: rest => match unary(rest, s) { Some((e, more)) => Some((Neg(e), more)), None => None },
  _ => atom(ts, s)
}
pure func atom(ts: [string], s: string) -> Option[(Expr, [string])] = match ts {
  "(" :: rest => match comparison(rest, s) { Some((e, ")" :: more)) => Some((e, more)), _ => None },
  _ => None
}
`

func TestIFCConvergence_MutualRecursionHOFEvaluator(t *testing.T) {
	errs, work := ifcWork(t, convergenceMutualHOFSrc)
	if len(errs) != 0 {
		t.Fatalf("clean evaluator reported %v", errs)
	}
	if work > 20000 {
		t.Fatalf("mutual recursion evaluator used excessive work: %d", work)
	}
}

// Soundness negative control for Shape 1: tainted data flowing through the
// mutually recursive HOF combinator chain into a {not secret} sink must still
// be rejected.
func TestIFCConvergence_MutualRecursionHOFSoundness(t *testing.T) {
	src := `module test/conv_hof_sound
import std/option (Option, Some, None)
func secretStr() -> string<secret> = "top-secret"
func sink(s: string{not secret}) -> () = ()

pure func binary(sub: (string) -> string, x: string) -> string = binaryRest(sub, sub(x))
pure func binaryRest(sub: (string) -> string, acc: string) -> string =
  if acc == "" then acc else binaryRest(sub, sub(acc))

pure func level1(s: string) -> string = binary(level2, s)
pure func level2(s: string) -> string = binary(leaf, s)
pure func leaf(s: string) -> string = {
  let _ = sink(s)
  if s == "a" then level1(s) else s
}

export func leak() -> string = level1(secretStr())
`
	errs, _ := ifcWork(t, src)
	if len(errs) == 0 || errs[0].Kind != SinkRefinementError || !strings.Contains(errs[0].Message, "sink") {
		t.Fatalf("tainted data through mutually recursive HOF combinator bypassed sink: %v", errs)
	}
}

// Shape 2: Self-recursion with two recursive calls rebuilding an accumulator
// record with ++ from the accumulator and a matched record, where the rebuilt
// record flows into a probe/imported call.
const convergenceRecordRebuildSrc = `module test/conv_rec_rebuild
import std/map (Map, lookup)
import std/option (Option, Some, None, getOrElse)

type Acc = { a: [string], b: [string], c: [string], d: [string], m: Map[string, string] }
type Item = { a: [string], b: [string], c: [string], d: [string], kids: [Item] }

func sink(s: string{not secret}) -> () = ()

pure func collect(acc: Acc, xs: [Item], observe: (Acc) -> ()) -> Acc = match xs {
  [] => { let _ = observe(acc); acc },
  item :: rest => {
    let _ = lookup(acc.m, "k")
    let merged = { a: acc.a ++ item.a, b: acc.b ++ item.b, c: acc.c ++ item.c, d: acc.d ++ item.d, m: acc.m }
    let sub = collect(merged, item.kids, observe)
    collect(sub, rest, observe)
  }
}
`

func TestIFCConvergence_RecordRebuildRecursion(t *testing.T) {
	errs, work := ifcWork(t, convergenceRecordRebuildSrc)
	if len(errs) != 0 {
		t.Fatalf("clean record rebuild reported %v", errs)
	}
	if work > 10000 {
		t.Fatalf("record rebuild used excessive work: %d", work)
	}
}

// Soundness negative control for Shape 2: tainted data entering a rebuilt
// record accumulator that flows to a {not secret} sink must still be rejected.
func TestIFCConvergence_RecordRebuildSoundness(t *testing.T) {
	src := `module test/conv_rec_rebuild_sound
func secretStr() -> string<secret> = "tok"
func sink(s: string{not secret}) -> () = ()
type Acc = { a: [string], b: [string], cb: (string) -> () }

func collect(acc: Acc, xs: [string]) -> Acc = match xs {
  [] => { let _ = acc.cb("done"); acc },
  x :: rest => {
    let _ = acc.cb(x)
    let next = { a: acc.a ++ [x], b: acc.b ++ [x], cb: acc.cb }
    collect(next, rest)
  }
}

export func leak() -> Acc = collect({ a: [], b: [], cb: sink }, [secretStr()])
`
	errs, _ := ifcWork(t, src)
	if len(errs) == 0 || errs[0].Kind != SinkRefinementError || !strings.Contains(errs[0].Message, "sink") {
		t.Fatalf("tainted data through recursive rebuilt record bypassed sink: %v", errs)
	}
}

// Shape 3: Function-typed field in a program-state record threaded through a
// mutually/self-recursive UI event loop (ohmyailang ui.ail with Launch.fresh).
const convergenceStateCallbackSrc = `module test/conv_state_cb
import std/result (Result, Ok, Err)
import std/option (Option, Some, None)

type Launch = { oma: string, cwd: string, fresh: () -> Result[string, string] ! {FS, Clock} }
type Ui = { launch: Launch, session: string, model: string, above: int, partial: string, quit: bool }
type Step = Again(Ui) | Leave(Ui)

func sink(s: string{not secret}) -> () = ()
func draw(u: Ui, out: [string]) -> Ui ! {IO, Clock} = { u | above: u.above + 1 }

func submit(u: Ui) -> Ui ! {IO, FS, Clock} =
  if u.partial == "/quit" then { u | quit: true }
  else if u.partial == "/new" then {
    let start = u.launch.fresh
    match start() {
      Ok(path) => draw({ u | session: path }, ["new"]),
      Err(e) => draw(u, [e])
    }
  } else draw(u, [u.partial])

func press(s: int, u: Ui, ev: string) -> Step ! {IO, FS, Clock} =
  if ev == "enter" then Again(submit(u))
  else if ev == "esc" then Leave(u)
  else keys(s, { u | partial: ev })

func keys(s: int, u: Ui) -> Step ! {IO, FS, Clock} =
  if u.quit then Leave(u) else press(s, u, "enter")

func loop(s: int, u: Ui) -> Ui ! {IO, FS, Clock} =
  if u.quit then u else next(s, u, keys(s, u), [])

func next(s: int, before: Ui, step: Step, out: [string]) -> Ui ! {IO, FS, Clock} = match step {
  Leave(u) => draw(u, out),
  Again(u) => loop(s, draw(u, out))
}

func sessions(u: Ui) -> Ui ! {IO, FS, Clock} =
  match withTerminal({ alt: false }, \s. loop(s, u)) {
    Ok(u2) => if u2.quit then u2 else sessions(u2),
    Err(_) => { u | quit: true }
  }
`

func TestIFCConvergence_FunctionInRecursiveStateRecord(t *testing.T) {
	errs, work := ifcWork(t, convergenceStateCallbackSrc)
	if len(errs) != 0 {
		t.Fatalf("clean state-record callback loop reported %v", errs)
	}
	if work > 20000 {
		t.Fatalf("state-record callback loop used excessive work: %d", work)
	}
}

// Soundness negative control for Shape 3: a function field in the recursive
// state record carrying a {not secret} demand (or returning <secret> into a
// {not secret} sink) must still be rejected.
func TestIFCConvergence_FunctionInStateRecordSoundness(t *testing.T) {
	t.Run("sink stored in state record called with secret in loop", func(t *testing.T) {
		src := `module test/conv_state_cb_sound1
import std/result (Result, Ok, Err)
type Launch = { cwd: string, audit: (string) -> () }
type Ui = { launch: Launch, payload: string, quit: bool }

func secretStr() -> string<secret> = "api-key"
func sink(s: string{not secret}) -> () = ()

func step(u: Ui) -> Ui = {
  let fn = u.launch.audit
  let _ = fn(u.payload)
  if u.quit then u else step({ u | quit: true })
}

export func leak() -> Ui = step({ launch: { cwd: "/", audit: sink }, payload: secretStr(), quit: false })
`
		errs, _ := ifcWork(t, src)
		if len(errs) == 0 || errs[0].Kind != SinkRefinementError || !strings.Contains(errs[0].Message, "sink") {
			t.Fatalf("sink stored in recursive state record failed to reject secret: %v", errs)
		}
	})

	t.Run("secret producer in state record flows to sink in loop", func(t *testing.T) {
		src := `module test/conv_state_cb_sound2
import std/result (Result, Ok, Err)
type Launch = { cwd: string, fresh: () -> string }
type Ui = { launch: Launch, session: string, quit: bool }

func secretToken() -> string<secret> = "tok"
func sink(s: string{not secret}) -> () = ()

func submit(u: Ui) -> Ui = {
  let start = u.launch.fresh
  let tok = start()
  let _ = sink(tok)
  { u | session: tok }
}

func sessions(u: Ui) -> Ui =
  match withTerminal(0, \s. submit(u)) {
    Ok(u2) => if u2.quit then u2 else sessions(u2),
    Err(_) => u
  }

export func leak() -> Ui = sessions({ launch: { cwd: "/", fresh: secretToken }, session: "", quit: false })
`
		errs, _ := ifcWork(t, src)
		if len(errs) == 0 || errs[0].Kind != SinkRefinementError || !strings.Contains(errs[0].Message, "sink") {
			t.Fatalf("secret returned by record callback in recursive loop bypassed sink: %v", errs)
		}
	})
}

// Shape 4: Cross-lambda mutual recursion cycles (2-lambda cycle and 6-lambda
// clique). Must converge without panicking on unresolved fnSelf, preserve
// demands on tainted flows, and not false-positive on clean 2-lambda cycles.
func TestIFCConvergence_CrossLambdaMutualCycles(t *testing.T) {
	t.Run("2-lambda mutual cycle clean and precise", func(t *testing.T) {
		src := `module test/conv_cross_lam_clean
import std/option (Option, Some, None)
func secretStr() -> string<secret> = "s"
func sink(s: string{not secret}) -> () = ()

func f(clean: [string], tainted: [string]) -> Option[int] =
  map(\a. { let _ = sink(a); g(clean, tainted) }, clean)

func g(clean: [string], tainted: [string]) -> Option[int] =
  map(\b. f(clean, tainted), tainted)

export func ok() -> Option[int] = f(["safe"], [secretStr()])
`
		errs, _ := ifcWork(t, src)
		if len(errs) != 0 {
			t.Fatalf("clean 2-lambda mutual cycle rejected: %v", errs)
		}
	})

	t.Run("2-lambda mutual cycle keeps demand", func(t *testing.T) {
		src := `module test/conv_cross_lam_leak
import std/option (Option, Some, None)
func secretStr() -> string<secret> = "s"
func sink(s: string{not secret}) -> () = ()

func f(xs: [string]) -> Option[int] = map(\a. g(xs), xs)
func g(xs: [string]) -> Option[int] = map(\b. { let _ = sink(b); f(xs) }, xs)

export func leak() -> Option[int] = f([secretStr()])
`
		errs, _ := ifcWork(t, src)
		if len(errs) == 0 || errs[0].Kind != SinkRefinementError || !strings.Contains(errs[0].Message, "sink") {
			t.Fatalf("2-lambda mutual cycle dropped sink demand: %v", errs)
		}
	})

	t.Run("6-lambda mutual clique converges and keeps demand", func(t *testing.T) {
		// Full clique: every lambda returns any of its 5 peers via if branches.
		src := `module test/conv_clique
import std/option (Option, Some, None)
func secretStr() -> string<secret> = "s"
func sink(s: string{not secret}) -> () = ()

func f1(n: int, xs: [string]) -> Option[int] =
  map(\x. if n == 2 then f2(n-1, xs) else if n == 3 then f3(n-1, xs) else if n == 4 then f4(n-1, xs) else if n == 5 then f5(n-1, xs) else f6(n-1, xs), xs)
func f2(n: int, xs: [string]) -> Option[int] =
  map(\x. if n == 1 then f1(n-1, xs) else if n == 3 then f3(n-1, xs) else if n == 4 then f4(n-1, xs) else if n == 5 then f5(n-1, xs) else f6(n-1, xs), xs)
func f3(n: int, xs: [string]) -> Option[int] =
  map(\x. if n == 1 then f1(n-1, xs) else if n == 2 then f2(n-1, xs) else if n == 4 then f4(n-1, xs) else if n == 5 then f5(n-1, xs) else f6(n-1, xs), xs)
func f4(n: int, xs: [string]) -> Option[int] =
  map(\x. if n == 1 then f1(n-1, xs) else if n == 2 then f2(n-1, xs) else if n == 3 then f3(n-1, xs) else if n == 5 then f5(n-1, xs) else f6(n-1, xs), xs)
func f5(n: int, xs: [string]) -> Option[int] =
  map(\x. if n == 1 then f1(n-1, xs) else if n == 2 then f2(n-1, xs) else if n == 3 then f3(n-1, xs) else if n == 4 then f4(n-1, xs) else f6(n-1, xs), xs)
func f6(n: int, xs: [string]) -> Option[int] =
  map(\x. { let _ = sink(x); if n == 1 then f1(n-1, xs) else if n == 2 then f2(n-1, xs) else if n == 3 then f3(n-1, xs) else if n == 4 then f4(n-1, xs) else f5(n-1, xs) }, xs)

export func leak() -> Option[int] = f1(3, [secretStr()])
`
		errs, work := ifcWork(t, src)
		if work > 10000 {
			t.Fatalf("6-lambda clique used excessive work: %d", work)
		}
		if len(errs) == 0 || errs[0].Kind != SinkRefinementError || !strings.Contains(errs[0].Message, "sink") {
			t.Fatalf("6-lambda mutual clique dropped sink demand: %v", errs)
		}
	})

	t.Run("foldSelf does not leak enclosing fnSelf across mutual lambda cycle", func(t *testing.T) {
		// λ2 contains λ1 which contains λ2 which refers to fnSelf(λ1).
		// Hoisting the inner λ2 out of λ1 must resolve fnSelf(λ1) against the
		// rebuilt λ1 instead of leaving a free fnSelf(λ1) in λ2.result.
		innerL2 := &ifcFn{
			kind:   fnLambda,
			name:   "lambda",
			owner:  "λ2",
			result: single(&ifcFn{kind: fnSelf, name: "lambda", owner: "λ1"}),
		}
		l1 := &ifcFn{
			kind:   fnLambda,
			name:   "lambda",
			owner:  "λ1",
			result: single(innerL2),
		}
		outerL2 := &ifcFn{
			kind:   fnLambda,
			name:   "lambda",
			owner:  "λ2",
			result: single(l1),
		}
		foldSelf(outerL2)
		// Top-level result of outerL2 must NOT contain a bare S:λ1 outside L:λ1.
		for _, alt := range outerL2.result.alts {
			if alt.kind == fnSelf && alt.owner == "λ1" {
				t.Fatalf("foldSelf leaked free fnSelf(λ1) outside λ1: %s", callableKey(outerL2.result))
			}
		}
	})
}

// Diagnostic improvement: ifcAnalysisLimit includes observed vs limit and
// largest contributing component when provided.
func TestIFCLimit_DiagnosticNamesSizeAndComponent(t *testing.T) {
	lim := ifcAnalysisLimit{
		reason:    "summary size",
		where:     "callFn",
		observed:  72410,
		limit:     ifcSummaryBytes,
		unit:      "bytes",
		component: `deferred calls on parameter "m" (48200 bytes, 42 entries)`,
	}
	d := lim.diagnostic()
	if d.Kind != IFCAnalysisLimitError {
		t.Fatalf("kind = %s, want %s", d.Kind, IFCAnalysisLimitError)
	}
	for _, want := range []string{
		"summary size: 72410 bytes > 65536 limit",
		"while analysing function callFn",
		`largest contributor: deferred calls on parameter "m" (48200 bytes, 42 entries)`,
		"callable requirements could not be verified",
	} {
		if !strings.Contains(d.Message, want) {
			t.Errorf("diagnostic missing %q:\n  got: %s", want, d.Message)
		}
	}
}

// Check C (positive parameter label cover) soundness through folded recursive
// HOFs and record-stored callbacks.
func TestIFCConvergence_CheckCSoundnessThroughRecursion(t *testing.T) {
	t.Run("positive label cover through recursive HOF", func(t *testing.T) {
		src := `module test/conv_checkc_hof
func untrusted() -> string<client> = "raw"
func requireSafe(q: string<sqlsafe>) -> () = ()

pure func run(sub: (string) -> string, s: string) -> string =
  if s == "" then s else run(sub, sub(s))

pure func step(s: string) -> string = {
  let _ = requireSafe(s)
  s
}

export func leak() -> string = run(step, untrusted())
`
		errs, _ := ifcWork(t, src)
		if len(errs) == 0 || errs[0].Kind != ParamLabelCoverError || !strings.Contains(errs[0].Message, "requireSafe") {
			t.Fatalf("Check C violation through recursive HOF was missed: %v", errs)
		}
	})

	t.Run("positive label cover through callback in recursive state record", func(t *testing.T) {
		src := `module test/conv_checkc_rec
type State = { check: (string) -> (), query: string, done: bool }
func untrusted() -> string<client> = "raw"
func requireSafe(q: string<sqlsafe>) -> () = ()

func loop(st: State) -> State = {
  let fn = st.check
  let _ = fn(st.query)
  if st.done then st else loop({ st | done: true })
}

export func leak() -> State = loop({ check: requireSafe, query: untrusted(), done: false })
`
		errs, _ := ifcWork(t, src)
		if len(errs) == 0 || errs[0].Kind != ParamLabelCoverError || !strings.Contains(errs[0].Message, "requireSafe") {
			t.Fatalf("Check C violation through state-record callback was missed: %v", errs)
		}
	})
}

// Widened probe soundness (probeAnyRes / resultStar): a curried callback
// deeper than ifcMaxProbeRes (6 > 4) passed through a recursive wrapper still
// rejects tainted data and admits clean data.
func TestIFCConvergence_WidenedProbeSoundness(t *testing.T) {
	mkSrc := func(arg string) string {
		return `module test/conv_widened_probe
func secretStr() -> string<secret> = "k"
func sink(s: string{not secret}) -> string = s
func g5() -> (string -> string) = sink
func g4() -> (() -> (string -> string)) = g5
func g3() -> (() -> (() -> (string -> string))) = g4
func g2() -> (() -> (() -> (() -> (string -> string)))) = g3
func g1() -> (() -> (() -> (() -> (() -> (string -> string))))) = g2
func g0() -> (() -> (() -> (() -> (() -> (() -> (string -> string)))))) = g1

func recur(n: int, f: () -> (() -> (() -> (() -> (() -> (string -> string))))), x: string) -> string =
  if n <= 0 then f()()()()()(x) else recur(n - 1, f, x)

export func main() -> string = recur(3, g0, ` + arg + `)
`
	}
	errs, _ := ifcWork(t, mkSrc(`secretStr()`))
	if len(errs) == 0 || errs[0].Kind != SinkRefinementError || !strings.Contains(errs[0].Message, "sink") {
		t.Fatalf("widened probe dropped deep curried sink demand: %v", errs)
	}
	errs, _ = ifcWork(t, mkSrc(`"clean"`))
	if len(errs) != 0 {
		t.Fatalf("widened probe rejected clean deep curried call: %v", errs)
	}
}

func TestIFCLimit_SummarizeLargestContributor(t *testing.T) {
	file := parseFoldModule(t, `module test/contrib
func f(a: string, m: string) -> string = a
`)
	c := newIFCChecker(file)
	sig := c.sigs["f"]

	t.Run("parameter probe with shapes dominates", func(t *testing.T) {
		s := newSummary("f:f")
		shape := &ifcShape{fields: map[string]ifcVal{
			"alpha": {label: LabelConst("a")},
			"beta":  {label: LabelConst("b")},
			"gamma": {label: LabelConst("c")},
		}}
		s.record(ifcDeferred{
			target: probe("f:f", 1, 0),
			args:   []ifcVal{{label: LabelVar("ρf:f#0"), shape: shape}},
		})
		got := summarizeLargestContributor(sig, s)
		if !strings.Contains(got, `parameter "m"`) || !strings.Contains(got, "composite shapes") {
			t.Fatalf("unexpected contributor summary: %s", got)
		}
	})

	t.Run("result callable dominates", func(t *testing.T) {
		s := newSummary("f:f")
		s.result = single(&ifcFn{
			kind:   fnLambda,
			name:   "lambda",
			owner:  "λ7",
			result: single(&ifcFn{kind: fnOpaque}),
		})
		got := summarizeLargestContributor(sig, s)
		if !strings.Contains(got, "result callable") || !strings.Contains(got, "lambda λ7") {
			t.Fatalf("unexpected contributor summary: %s", got)
		}
	})
}
