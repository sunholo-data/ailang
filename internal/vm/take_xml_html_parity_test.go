package vm_test

import (
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runner"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/vm"
)

// takeMap, takeFlatMap, the std/xml child walkers and folds, getAttrMap,
// std/html and the header look-ups run natively on the VM (M-VM-FULL-COVERAGE
// C). Each test here runs one AILANG function on both engines with the same
// arguments and compares the result, or the error text.

const parityModule = `module parity_c

import std/array (fromList, get)
import std/list (length, map, range, takeMap, takeFlatMap)
import std/option (Option, Some, None)
import std/iter (FoldStep, Continue, Stop)
import std/map (Map)
import std/xml (XmlNode, Text, Comment, Element, parse, getTag, getText, getAttrMap, foldChildren, foldChildrenStep, flatMapChildren, mapChildren, parseFold, parseFoldStep)
import std/html as Html

type Shape = Dot(int) | Pair(Shape, Shape)

export func takeADTs(n: int, xs: [int]) -> string =
  show(takeMap(n, \x. Pair(Dot(x), Dot(x * 2)), xs))

export func takeOptions(n: int, xs: [int]) -> string =
  show(takeFlatMap(n, \x. [Some(x), None], xs))

export func takeClosures(n: int, xs: [int]) -> string =
  show(map(\f. f(1), takeMap(n, \x. \y. x * 10 + y, xs)))

export func takeRanges(n: int, m: int, xs: [int]) -> string =
  show(takeFlatMap(n, \x. range(x, x + m), xs))

export func takeOfTail(n: int, m: int) -> string =
  match range(0, m) {
    _ :: rest => show(takeMap(n, \x. x, rest)),
    [] => "empty"
  }

export func takeMapFails(n: int, bad: int, xs: [int]) -> string =
  show(takeMap(n, \x. 100 / (x - bad), xs))

export func takeFlatMapFails(n: int, bad: int, xs: [int]) -> string =
  show(takeFlatMap(n, \x. [100 / (x - bad), x], xs))

func deep(n: int) -> int = 1 + deep(n + 1)

export func takeTooDeep(n: int, xs: [int]) -> string =
  show(takeMap(n, deep, xs))

func root(xml: string) -> XmlNode =
  match parse(xml) {
    Ok(node) => node,
    Err(message) => Text(message)
  }

export func walk(xml: string) -> string {
  let node = root(xml);
  let kids = mapChildren(node, \c. (getTag(c), Some(c)));
  let grandkids = flatMapChildren(node, \c. mapChildren(c, getTag));
  let texts = foldChildren(node, "", \acc c. "${acc}|${getText(c)}");
  show((kids, grandkids, texts, mapChildren(node, getAttrMap), getAttrMap(node)))
}

-- A parser refuses a repeated attribute, so this element is built by hand.
export func repeatedAttr(a: string, b: string) -> string =
  show(getAttrMap(Element("e", [{name: "k", value: a}, {name: "j", value: "0"}, {name: "k", value: b}], [])))

export func walkUntil(xml: string, tag: string) -> string =
  show(foldChildrenStep(root(xml), [], \acc c.
    if getTag(c) == tag then Stop(getTag(c) :: acc) else Continue(getTag(c) :: acc)))

export func childClosures(xml: string) -> string =
  show(map(\f. f("!"), mapChildren(root(xml), \c. \s. "${getTag(c)}${s}")))

export func mapFails(xml: string, bad: int) -> string =
  show(mapChildren(root(xml), \c. 100 / (_str_len(getText(c)) - bad)))

export func flatMapFails(xml: string, bad: int) -> string =
  show(flatMapChildren(root(xml), \c. [100 / (_str_len(getText(c)) - bad)]))

export func foldFails(xml: string, bad: int) -> string =
  show(foldChildren(root(xml), 0, \acc c. acc + 100 / (_str_len(getText(c)) - bad)))

export func foldStepFails(xml: string, bad: int) -> string =
  show(foldChildrenStep(root(xml), 0, \acc c. Continue(acc + 100 / (_str_len(getText(c)) - bad))))

export func scan(xml: string, tag: string) -> string =
  show(parseFold(xml, tag, [], \acc n. n :: acc))

export func scanUntil(xml: string, tag: string, k: int) -> string =
  show(parseFoldStep(xml, tag, 0, \acc n. if acc + 1 >= k then Stop(acc + 1) else Continue(acc + 1)))

export func scanFails(xml: string, tag: string, k: int) -> string =
  show(parseFold(xml, tag, k, \acc n. 100 / acc - 100 / acc + acc - 1))

export func scanStepFails(xml: string, tag: string, k: int) -> string =
  show(parseFoldStep(xml, tag, k, \acc n. Continue(100 / acc - 100 / acc + acc - 1)))

export func scanTooDeep(xml: string, tag: string) -> string =
  show((parseFold(xml, tag, 0, \acc n. deep(acc)), parseFoldStep(xml, tag, 0, \acc n. Continue(deep(acc)))))

func faulty(kind: int, n: int) -> int =
  if kind == 0 then _list_head([])
  else if kind == 1 then length(map(\x. faulty(0, x), [n]))
  else if kind == 2 then get(fromList([1]), 9)
  else if kind == 3 then unreachable("never")
  else length(takeFlatMap(1, \x. [faulty(1, x)], [n]))

export func scanFaults(xml: string, kind: int) -> string =
  show((parseFold(xml, "a", 0, \acc n. faulty(kind, acc)), parseFoldStep(xml, "a", 0, \acc n. Stop(faulty(kind, acc)))))

export func html(text: string) -> string =
  show((Html.parse(text), Html.parseFragment(text)))

export func htmlWalk(text: string) -> string =
  match Html.parse(text) {
    Ok(node) => show(flatMapChildren(node, \c. mapChildren(c, \g. (getTag(g), getAttrMap(g))))),
    Err(message) => message
  }

export func headers(name: string) -> string {
  let h = {accept: "text/plain", host: 3, etag: ""};
  show((_get_header(h, name), _has_header(h, name)))
}

export func headersOfList(name: string) -> string = show(_has_header([name], name))

export func headerOfList(name: string) -> string = show(_get_header([name], name))
`

type engines struct {
	img    *bytecode.BytecodeImage
	rt     *runtime.ModuleRuntime
	inst   *runtime.ModuleInstance
	module string
}

func loadParityModule(t *testing.T) engines { return loadEngines(t, "parity_c", parityModule) }

// loadEngines loads the module called name on both engines.
func loadEngines(t *testing.T, name, source string) engines {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	file := filepath.Join(t.TempDir(), name+".ail")
	if err := os.WriteFile(file, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, TransientRoot: true}, pipeline.Source{Filename: file, Code: source})
	if err != nil || len(res.Errors) > 0 {
		t.Fatalf("check: %v %v", err, res.Errors)
	}
	e := engines{module: runner.EntryModuleID(res), rt: runtime.NewModuleRuntime(root)}
	if e.img, err = runner.CompileBytecodeFromResult(res, name); err != nil {
		t.Fatal(err)
	}
	if res.DictReg != nil {
		e.rt.GetEvaluator().SetDictionaryRegistry(res.DictReg)
	}
	for id, mod := range res.Modules {
		e.rt.PreloadModule(id, mod)
	}
	if e.inst, err = e.rt.LoadAndEvaluate(e.module); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e engines) proto(t *testing.T, fn string) *bytecode.FuncPrototype {
	t.Helper()
	p := runner.FindEntryProto(e.img, e.module, fn)
	if p == nil {
		t.Fatalf("no function %s", fn)
	}
	if p.EvalOnly {
		t.Fatalf("%s does not run on the VM: %s", fn, p.EvalReason)
	}
	return p
}

func vmArgs(args []any) []bytecode.Value {
	out := make([]bytecode.Value, len(args))
	for i, a := range args {
		switch a := a.(type) {
		case int:
			out[i] = bytecode.NewInt(int64(a))
		case string:
			out[i] = bytecode.NewString(a)
		case []int:
			elems := make([]bytecode.Value, len(a))
			for j, x := range a {
				elems[j] = bytecode.NewInt(int64(x))
			}
			out[i] = bytecode.NewList(elems)
		}
	}
	return out
}

func evalArgs(args []any) []eval.Value {
	out := make([]eval.Value, len(args))
	for i, a := range args {
		switch a := a.(type) {
		case int:
			out[i] = &eval.IntValue{Value: a}
		case string:
			out[i] = &eval.StringValue{Value: a}
		case []int:
			elems := make([]eval.Value, len(a))
			for j, x := range a {
				elems[j] = &eval.IntValue{Value: x}
			}
			out[i] = &eval.ListValue{Elements: elems}
		}
	}
	return out
}

// same runs fn on both engines, fails t if they differ, and returns the result
// or "error: " and the error text. The VM has no bridge to the evaluator here,
// so a function that left the VM would fail.
func (e engines) same(t *testing.T, fn string, args ...any) string {
	t.Helper()
	text := func(s string, err error) string {
		if err != nil {
			// The VM adds " (in f at file:line)" to an error with no position.
			msg, _, _ := strings.Cut(err.Error(), " (in ")
			return "error: " + msg
		}
		return s
	}
	got, err := vm.NewVM(e.img).Run(e.proto(t, fn), vmArgs(args))
	onVM := ""
	if err == nil {
		onVM = got.AsString()
	}
	onVM = text(onVM, err)
	want, err := runtime.CallEntrypoint(e.rt, e.inst, fn, evalArgs(args))
	onEval := ""
	if err == nil {
		onEval = want.(*eval.StringValue).Value
	}
	onEval = text(onEval, err)
	if onVM != onEval {
		t.Errorf("%s%v:\n  vm        %.600s\n  evaluator %.600s", fn, args, onVM, onEval)
	}
	return onVM
}

const smallXML = `<r id="1" k="a" id2="&lt;"><a x="1" y="2">one</a><!--note-->tail<b><a/>deep<c z="é">x</c></b></r>`

func TestTakeXMLHTMLParity(t *testing.T) {
	e := loadParityModule(t)
	xs := []int{5, 3, 8}
	for _, c := range []struct {
		want string // "" when only agreement matters
		fn   string
		args []any
	}{
		{"[Pair(Dot(5), Dot(10)), Pair(Dot(3), Dot(6))]", "takeADTs", []any{2, xs}},
		{"[]", "takeADTs", []any{0, xs}},
		{"[]", "takeADTs", []any{-4, xs}},
		{"[]", "takeADTs", []any{3, []int{}}},
		{"", "takeADTs", []any{99, xs}},
		{"[Some(5), None, Some(3)]", "takeOptions", []any{3, xs}},
		{"[Some(5), None]", "takeOptions", []any{math.MaxInt, []int{5}}},
		{"[51, 31]", "takeClosures", []any{2, xs}},
		{"[5, 6, 7, 3]", "takeRanges", []any{4, 3, xs}},
		{"[]", "takeRanges", []any{4, 0, xs}},
		{"[1, 2]", "takeOfTail", []any{2, 6}},
		{"[]", "takeOfTail", []any{2, 1}},
		// f is not called for the element that would fail once n results exist.
		{"[33, 100]", "takeMapFails", []any{2, 2, []int{5, 3, 2}}},
		{"[33, 5]", "takeFlatMapFails", []any{2, 2, []int{5, 2}}},
		{"error: _list_takeMap: callback error at index 1: ", "takeMapFails", []any{2, 3, xs}},
		{"error: _list_takeFlatMap: callback error: ", "takeFlatMapFails", []any{3, 3, xs}},
		{"error: RT_REC_003", "takeTooDeep", []any{1, xs}},

		{"", "walk", []any{smallXML}},
		{"", "walk", []any{"<r/>"}},
		{`([], [], "", [], Map{})`, "walk", []any{"not xml"}}, // a Text node
		{"", "walk", []any{`<r><a k="1" K="2"/></r>`}},
		{`Map{"j": "0", "k": "last"}`, "repeatedAttr", []any{"first", "last"}},
		{`["b", "", "", "a"]`, "walkUntil", []any{smallXML, "zzz"}},
		{`["a"]`, "walkUntil", []any{smallXML, "a"}},
		{`["a!", "!", "!", "b!"]`, "childClosures", []any{smallXML}},
		{"error: ", "mapFails", []any{smallXML, 4}},
		{"", "mapFails", []any{smallXML, 77}},
		{"error: ", "flatMapFails", []any{smallXML, 0}},
		{"error: ", "foldFails", []any{smallXML, 4}},
		{"error: ", "foldStepFails", []any{smallXML, 4}},

		{"", "scan", []any{smallXML, "a"}},
		{"Ok([])", "scan", []any{"", "a"}},
		{"Ok([])", "scan", []any{"no markup", "a"}},
		{`Err("fold handler error: XML syntax error`, "scan", []any{"<r><a>1</a><a>2</r>", "a"}},
		{`Err("fold handler error: XML syntax error`, "scanUntil", []any{"<r><a>1</a><a>2", "a", 9}},
		{"Ok(1)", "scanUntil", []any{"<r><a>1</a><a>2", "a", 1}}, // stops before the damage
		{"Ok(2)", "scanUntil", []any{"<r><q><a/><a/></q><a/></r>", "a", 2}},
		{`Err("fold handler error: RT001: integer division by zero`, "scanFails", []any{"<r><a/><a/><a/></r>", "a", 2}},
		{`Err("fold handler error: RT001: integer division by zero`, "scanStepFails", []any{"<r><a/><a/><a/></r>", "a", 2}},
		{`(Err("fold handler error: RT_REC_003`, "scanTooDeep", []any{"<a/>", "a"}},

		// The text inside Err is program data: no function name or line in it.
		{`(Err("fold handler error: _list_head: empty list"), Err("fold handler error: _list_head: empty list"))`, "scanFaults", []any{"<a/>", 0}},
		{`(Err("fold handler error: _list_map: callback error at index 0: _list_head: empty list")`, "scanFaults", []any{"<a/>", 1}},
		{`(Err("fold handler error: `, "scanFaults", []any{"<a/>", 2}},
		{`(Err("fold handler error: `, "scanFaults", []any{"<a/>", 3}},
		{`(Err("fold handler error: _list_takeFlatMap: callback error: _list_map: callback error at index 0: _list_head: empty list")`, "scanFaults", []any{"<a/>", 4}},

		{"", "html", []any{""}},
		{"", "html", []any{"<!DOCTYPE html><!--top--><p class=x>a<p>b<input disabled><b><i>c</b></i>"}},
		{`(Err("HTML parse error: maximum depth exceeded (256)"), Err("HTML parse error: maximum depth exceeded (256)"))`, "html", []any{strings.Repeat("<div>", 300)}},
		{"", "htmlWalk", []any{"<title>t</title><p class=x id=y>a<p>b"}},

		{`(Some("text/plain"), true)`, "headers", []any{"Accept"}},
		{`(None, true)`, "headers", []any{"HOST"}}, // present, but not a string
		{`(Some(""), true)`, "headers", []any{"etag"}},
		{`(None, false)`, "headers", []any{""}},
		{"error: _has_header: the first argument must be a record of headers", "headersOfList", []any{"x"}},
		{"error: _get_header: the first argument must be a record of headers", "headerOfList", []any{"x"}},
	} {
		if got := e.same(t, c.fn, c.args...); !strings.HasPrefix(got, c.want) {
			t.Errorf("%s%v = %.300s, want %s", c.fn, c.args, got, c.want)
		}
	}
}

func TestTakeXMLHTMLParityRandom(t *testing.T) {
	e := loadParityModule(t)
	rng := rand.New(rand.NewSource(1))
	pieces := []string{
		"<a>", "</a>", "<b x='1' y=\"&amp;\">", "</b>", "<c/>", "<p:a xmlns:p='u'>", "</p:a>", "<a k='1' k='2'>",
		"text", "é", " ", "\n", "<!--c-->", "&lt;", "&nope;", "<", "<![CDATA[<x>]]>", "<br>", "<p>", "<table>", "<INPUT Disabled>",
	}
	tags := []string{"a", "b", "c", "p:a", "{u}a", "zzz", ""}
	markup := func() string {
		var b strings.Builder
		if rng.Intn(2) == 0 { // well formed
			var tree func(depth int)
			tree = func(depth int) {
				tag := string(rune('a' + rng.Intn(3)))
				b.WriteString("<" + tag + " x='" + pieces[8+rng.Intn(3)] + "'>")
				for range rng.Intn(4) {
					if depth < 4 && rng.Intn(3) > 0 {
						tree(depth + 1)
					} else {
						b.WriteString(pieces[8+rng.Intn(6)])
					}
				}
				b.WriteString("</" + tag + ">")
			}
			tree(0)
			return b.String()
		}
		for range rng.Intn(12) {
			b.WriteString(pieces[rng.Intn(len(pieces))])
		}
		return b.String()
	}
	for range 400 {
		xs := make([]int, rng.Intn(7))
		for i := range xs {
			xs[i] = rng.Intn(6)
		}
		n, k := rng.Intn(10)-2, rng.Intn(6)
		e.same(t, "takeADTs", n, xs)
		e.same(t, "takeOptions", n, xs)
		e.same(t, "takeRanges", n, k, xs)
		e.same(t, "takeOfTail", n, k)
		e.same(t, "takeMapFails", n, k, xs)
		e.same(t, "takeFlatMapFails", n, k, xs)

		doc, tag := markup(), tags[rng.Intn(len(tags))]
		e.same(t, "walk", doc)
		e.same(t, "walkUntil", doc, tag)
		e.same(t, "mapFails", doc, k)
		e.same(t, "foldFails", doc, k)
		e.same(t, "scan", doc, tag)
		e.same(t, "scanUntil", doc, tag, k)
		e.same(t, "scanFails", doc, tag, k)
		e.same(t, "scanStepFails", doc, tag, k)
		e.same(t, "html", doc)
		e.same(t, "htmlWalk", doc)
		if t.Failed() {
			return
		}
	}
}

// The VM must not allocate more than the evaluator for the same call.
func TestTakeXMLHTMLAllocateNoMoreThanEvaluator(t *testing.T) {
	e := loadParityModule(t)
	xs := make([]int, 2000)
	for i := range xs {
		xs[i] = i
	}
	xml := "<r>" + strings.Repeat(`<a x="1" y="2">one<b>two</b></a>`, 500) + "</r>"
	for _, c := range []struct {
		fn   string
		args []any
	}{
		{"takeADTs", []any{1000, xs}},
		{"takeOptions", []any{1000, xs}},
		{"walk", []any{xml}},
		{"walkUntil", []any{xml, "zzz"}},
		{"scanUntil", []any{xml, "a", 9999}},
		{"scanFails", []any{xml, "a", -5}},
		{"html", []any{xml}},
	} {
		p, onVM, onEval := e.proto(t, c.fn), vmArgs(c.args), evalArgs(c.args)
		machine := testing.AllocsPerRun(3, func() {
			if _, err := vm.NewVM(e.img).Run(p, onVM); err != nil {
				t.Fatal(err)
			}
		})
		evaluator := testing.AllocsPerRun(3, func() {
			if _, err := runtime.CallEntrypoint(e.rt, e.inst, c.fn, onEval); err != nil {
				t.Fatal(err)
			}
		})
		t.Logf("%-10s vm %.0f, evaluator %.0f", c.fn, machine, evaluator)
		if machine > evaluator {
			t.Errorf("%s: %.0f allocations on the VM, %.0f on the evaluator", c.fn, machine, evaluator)
		}
	}
}
