package runner

import (
	"strings"
	"testing"
)

// XmlNode values are built by Go code on both engines, not by a compiled
// constructor, so each builder has to give the value the type it crosses with.
// Functions named eval* run on the evaluator, the others on the VM.
const crossXML = `module crossxml
import std/io (println)
import std/iter (FoldStep, Continue, Stop)
import std/list (length)
import std/map (toList)
import std/option (Option, Some, None)
import std/result (Result, Ok, Err)
import std/xml (XmlNode, Element, Text, Comment, parse, parseFold, parseFoldStep, mapChildren, flatMapChildren, foldChildren, foldChildrenStep, getAttrMap, findFirst, serialize, xmlElement, xmlText, xmlComment)
import std/html as html

pure func evalShape(n: XmlNode) -> string {
  let _ = @EVALUATOR_ONLY@;
  match n {
    Element(tag, attrs, kids) => "${tag}/${show(length(attrs))}/${foldChildren(n, "", \acc. \k. "${acc}${evalShape(k)};")}",
    Text(s) => "text ${s}",
    Comment(s) => "comment ${s}"
  }
}
pure func vmShape(n: XmlNode) -> string =
  match n {
    Element(tag, attrs, kids) => "${tag}/${show(length(attrs))}/${foldChildren(n, "", \acc. \k. "${acc}${vmShape(k)};")}",
    Text(s) => "text ${s}",
    Comment(s) => "comment ${s}"
  }
pure func evalParse(s: string) -> Result[XmlNode, string] { let _ = @EVALUATOR_ONLY@; parse(s) }
pure func evalHtml(s: string) -> Result[XmlNode, string] { let _ = @EVALUATOR_ONLY@; html.parse(s) }
pure func evalFragment(s: string) -> Result[[XmlNode], string] { let _ = @EVALUATOR_ONLY@; html.parseFragment(s) }
pure func evalBuild(s: string) -> XmlNode { let _ = @EVALUATOR_ONLY@; xmlElement("b", [{ name: "k", value: s }], [xmlText(s), xmlComment(s)]) }
pure func evalLiteral(s: string) -> XmlNode { let _ = @EVALUATOR_ONLY@; Element("b", [{ name: "k", value: s }], [Text(s), Comment(s)]) }
pure func evalFirst(n: XmlNode) -> Option[XmlNode] { let _ = @EVALUATOR_ONLY@; findFirst(n, "b") }
pure func evalSame(n: XmlNode) -> XmlNode { let _ = @EVALUATOR_ONLY@; n }
pure func evalStep(acc: int, n: XmlNode) -> FoldStep[int] { let _ = @EVALUATOR_ONLY@; match n { Comment(_) => Stop(acc * 10), _ => Continue(acc + 1) } }
pure func evalFail(acc: int, n: XmlNode) -> int { let _ = @EVALUATOR_ONLY@; acc / 0 }
pure func vmStep(acc: int, n: XmlNode) -> FoldStep[int] = match n { Comment(_) => Stop(acc * 10), _ => Continue(acc + 1) }
pure func vmFail(acc: int, n: XmlNode) -> int = acc / 0
pure func evalFoldStep(n: XmlNode, f: (int, XmlNode) -> FoldStep[int]) -> int { let _ = @EVALUATOR_ONLY@; foldChildrenStep(n, 0, f) }
pure func evalParseFold(s: string, f: (int, XmlNode) -> int) -> Result[int, string] { let _ = @EVALUATOR_ONLY@; parseFold(s, "b", 1, f) }

export func main() -> () ! {IO} {
  let src = "<a x=\"1\" y=\"2\"><b k=\"v\">t</b><!--c--><b/></a>";
  match (parse(src), evalParse(src)) {
    (Ok(onVM), Ok(onEval)) => {
      println(evalShape(onVM));
      println(vmShape(onEval));
      println(show(onVM == onEval));
      println(show(evalSame(onVM) == onVM));
      println(show(onEval));
      println(serialize(onEval));
      println(show(toList(getAttrMap(onEval))));
      println(show(mapChildren(onEval, evalShape)));
      println(show(flatMapChildren(onEval, \n. [evalSame(n), Text("z")])));
      println(show(foldChildrenStep(onVM, 0, evalStep)));
      println(show(evalFoldStep(onVM, vmStep)));
      println(show(evalFirst(onVM)))
    },
    _ => println("not parsed")
  };
  println(show(evalBuild("q") == xmlElement("b", [{ name: "k", value: "q" }], [xmlText("q"), xmlComment("q")])));
  println(show(evalLiteral("q") == evalBuild("q")));
  println(vmShape(evalLiteral("q")));
  println(show(evalParse("<a><b></a>") == parse("<a><b></a>")));
  println(show(evalHtml("<p>hi<br>") == html.parse("<p>hi<br>")));
  println(show(evalFragment("<p>hi</p>!") == html.parseFragment("<p>hi</p>!")));
  println(match html.parse("<p>hi") { Ok(n) => evalShape(n), Err(e) => e });
  println(match evalHtml("<p>hi") { Ok(n) => vmShape(n), Err(e) => e });
  println(show(parseFoldStep(src, "b", 0, evalStep)));
  println(show(parseFold(src, "b", 1, evalFail)));
  println(show(evalParseFold(src, vmFail)));
  println(show(parseFold(src, "b", 1, vmFail)));
  println(show(evalParseFold(src, \acc n. _list_head(if acc == 1 then [] else [acc]))))
}
`

func TestXMLNodesCrossEngines(t *testing.T) {
	run, _ := runOnBoth(t, writeModules(t, crossXML), "main", "IO")
	const want = `a/2/b/1/text t;;comment c;b/0/;
a/2/b/1/text t;;comment c;b/0/;
true
true
Element("a", [{name: "x", value: "1"}, {name: "y", value: "2"}], [Element("b", [{name: "k", value: "v"}], [Text("t")]), Comment("c"), Element("b", [], [])])
<a x="1" y="2"><b k="v">t</b><!--c--><b/></a>
[("x", "1"), ("y", "2")]
["b/1/text t;", "comment c", "b/0/"]
[Element("b", [{name: "k", value: "v"}], [Text("t")]), Text("z"), Comment("c"), Text("z"), Element("b", [], []), Text("z")]
10
10
Some(Element("b", [{name: "k", value: "v"}], [Text("t")]))
true
true
b/1/text q;comment q;
true
true
true
html/0/head/0/;body/0/p/0/text hi;;;
html/0/head/0/;body/0/p/0/text hi;;;
Ok(2)
`
	const wantErr = `Err("fold handler error: RT001: integer division by zero at crossxml.ail:`
	// The place of a fault on the VM, "(in f at file:line)", is not program data.
	const wantLast = `Err("fold handler error: _list_head: empty list")` + "\n"
	if run.code != 0 || !strings.HasPrefix(run.out, want+wantErr) || !strings.HasSuffix(run.out, wantLast) || strings.Count(run.out, wantErr) != 3 {
		t.Errorf("exit %d, output\n%s%s", run.code, run.out, run.errOut)
	}
}
