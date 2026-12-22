package vm_test

import (
	"fmt"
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

func buildSyntheticDocumentXML(paragraphs int) string {
	var b strings.Builder
	b.Grow(paragraphs * 220)
	b.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for i := 0; i < paragraphs; i++ {
		if i%25 == 0 {
			b.WriteString(`<w:tbl><w:tr><w:tc>`)
			fmt.Fprintf(&b, `<w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Cell %d alpha beta gamma</w:t></w:r></w:p>`, i)
			b.WriteString(`</w:tc><w:tc>`)
			fmt.Fprintf(&b, `<w:p><w:r><w:t>Cell %d second column text</w:t></w:r></w:p>`, i)
			b.WriteString(`</w:tc></w:tr></w:tbl>`)
			continue
		}
		fmt.Fprintf(&b, `<w:p><w:pPr><w:pStyle w:val="Normal"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Paragraph %d </w:t></w:r><w:r><w:t>lorem ipsum dolor sit amet %d</w:t></w:r></w:p>`, i, i)
	}
	b.WriteString(`</w:body></w:document>`)
	return b.String()
}

const xmlTraversalBenchSource = `module bench/xmlwalk

import std/xml (XmlNode, parse, getTag, getChildren, getText, getAttr, findAll, findFirst)
import std/list (foldl, length)

func attrLen(node: XmlNode, name: string) -> int =
  match getAttr(node, name) {
    Some(v) => length(getChildren(node)) + _str_len(v),
    None => 0
  }

func processParagraph(p: XmlNode) -> int {
  let runs = findAll(p, "w:r");
  let styleScore = match findFirst(p, "w:pStyle") {
    Some(st) => attrLen(st, "w:val"),
    None => 0
  };
  let txtScore = foldl(\acc r. acc + _str_len(getText(r)), 0, runs);
  styleScore + txtScore + _str_len(getTag(p))
}

func extractBodyBlocks(node: XmlNode) -> int {
  let tag = getTag(node);
  if tag == "w:p" then processParagraph(node)
  else if tag == "" then _str_len(getText(node))
  else foldl(\acc child. acc + extractBodyBlocks(child), 0, getChildren(node))
}

export func parseDoc(xml: string) -> XmlNode =
  match parse(xml) {
    Ok(doc) => doc,
    Err(e) => _xmlText(e)
  }

export func walkDoc(doc: XmlNode) -> int =
  extractBodyBlocks(doc)

export func parseAndWalk(xml: string) -> int =
  walkDoc(parseDoc(xml))
`

func compileXMLBench(tb testing.TB) (res pipeline.Result, img *bytecode.BytecodeImage, parseProto, walkProto *bytecode.FuncPrototype, rt *runtime.ModuleRuntime, modPath string) {
	tb.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Chdir(root)

	dir := tb.TempDir()
	modDir := filepath.Join(dir, "bench")
	if err := os.MkdirAll(modDir, 0700); err != nil {
		tb.Fatal(err)
	}
	file := filepath.Join(modDir, "xmlwalk.ail")
	if err := os.WriteFile(file, []byte(xmlTraversalBenchSource), 0600); err != nil {
		tb.Fatal(err)
	}

	res, err = pipeline.Run(
		pipeline.Config{Mode: pipeline.ModeCheck, TransientRoot: true},
		pipeline.Source{Filename: file, Code: xmlTraversalBenchSource},
	)
	if err != nil {
		tb.Fatal(err)
	}
	if len(res.Errors) > 0 {
		tb.Fatalf("pipeline errors: %v", res.Errors)
	}

	img, err = runner.CompileBytecodeFromResult(res, "xmlwalk")
	if err != nil {
		tb.Fatal(err)
	}
	entryMod := runner.EntryModuleID(res)
	parseProto = runner.FindEntryProto(img, entryMod, "parseDoc")
	walkProto = runner.FindEntryProto(img, entryMod, "walkDoc")
	if parseProto == nil || walkProto == nil {
		tb.Fatalf("missing entry protos: parse=%v walk=%v", parseProto, walkProto)
	}
	if walkProto.EvalOnly {
		tb.Fatalf("walkDoc is EvalOnly (%s)", walkProto.EvalReason)
	}

	rt = runtime.NewModuleRuntime(root)
	if res.DictReg != nil {
		rt.GetEvaluator().SetDictionaryRegistry(res.DictReg)
	}
	if res.Modules != nil {
		for modID, mod := range res.Modules {
			rt.PreloadModule(modID, mod)
		}
	}
	return res, img, parseProto, walkProto, rt, entryMod
}

func BenchmarkVMVsEval_RecursiveXMLTraversal(b *testing.B) {
	xmlStr := buildSyntheticDocumentXML(250)
	_, img, parseProto, walkProto, rt, modPath := compileXMLBench(b)

	// Parse once on VM.
	vmDoc, err := vm.NewVM(img).Run(parseProto, []bytecode.Value{bytecode.NewString(xmlStr)})
	if err != nil {
		b.Fatalf("VM parseDoc: %v", err)
	}
	// Verify VM walkDoc.
	vmWant, err := vm.NewVM(img).Run(walkProto, []bytecode.Value{vmDoc})
	if err != nil {
		b.Fatalf("VM walkDoc: %v", err)
	}

	// Load and parse once on AST evaluator.
	inst, err := rt.LoadAndEvaluate(modPath)
	if err != nil {
		b.Fatalf("LoadAndEvaluate(%s): %v", modPath, err)
	}
	evalDoc, err := runtime.CallEntrypoint(rt, inst, "parseDoc", []eval.Value{&eval.StringValue{Value: xmlStr}})
	if err != nil {
		b.Fatalf("Eval parseDoc: %v", err)
	}
	evalWant, err := runtime.CallEntrypoint(rt, inst, "walkDoc", []eval.Value{evalDoc})
	if err != nil {
		b.Fatalf("Eval walkDoc: %v", err)
	}
	if evInt, ok := evalWant.(*eval.IntValue); !ok || int64(evInt.Value) != vmWant.Int {
		b.Fatalf("parity mismatch: VM=%v Eval=%v", vmWant, evalWant)
	}

	b.Run("VM", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := vm.NewVM(img).Run(walkProto, []bytecode.Value{vmDoc})
			if err != nil {
				b.Fatal(err)
			}
			if got.Int != vmWant.Int {
				b.Fatalf("got %d want %d", got.Int, vmWant.Int)
			}
		}
	})

	b.Run("Eval", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := runtime.CallEntrypoint(rt, inst, "walkDoc", []eval.Value{evalDoc})
			if err != nil {
				b.Fatal(err)
			}
			if got.(*eval.IntValue).Value != int(vmWant.Int) {
				b.Fatalf("got %v want %d", got, vmWant.Int)
			}
		}
	})
}

func TestXMLNodeKindAndNamespaceStrictParity(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	source := `module xml_nodekind_parity
import std/xml (XmlNode, parse, nodeKind, KindElement, KindText, KindComment, Text, Comment, Element, findAll, findAllTexts, getChildren, serialize)
import std/list (map, length)

func classify(n: XmlNode) -> string =
  match nodeKind(n) {
    KindElement => "E",
    KindText => "T",
    KindComment => "C"
  }

export func main() -> string {
  let doc = match parse("<root xmlns:p=\"urn:pml\"><p:sldId id=\"1\">one</p:sldId><!--hi-->tail</root>") {
    Ok(d) => d,
    Err(e) => Text(e)
  };
  let kinds = map(classify, getChildren(doc));
  let clark = findAllTexts(doc, "{urn:pml}sldId");
  let local = length(findAll(doc, "sldId"));
  let kTxt = classify(Text("x"));
  let kCmt = classify(Comment("y"));
  let kEl = classify(Element("z", [], []));
  show((kinds, clark, local, kTxt, kCmt, kEl, serialize(doc)))
}
`
	filename := filepath.Join(t.TempDir(), "xml_nodekind_parity.ail")
	if err := os.WriteFile(filename, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	interpreted, err := runMapModule(t, filename, source, false)
	if err != nil {
		t.Fatalf("eval failed: %v", err)
	}
	strict, err := runMapModule(t, filename, source, true)
	if err != nil {
		t.Fatalf("strict VM failed: %v", err)
	}
	if strict != interpreted {
		t.Fatalf("strict VM != eval:\n  VM:   %q\n  eval: %q", strict, interpreted)
	}
}
