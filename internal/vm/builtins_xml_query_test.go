package vm

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// assertXmlBuiltinParity compares a native VM XML builtin against the
// corresponding evaluator-side builtin Impl on the exact same XML tree.
func assertXmlBuiltinParity(t *testing.T, evalName string, vmFn BuiltinFunc, args []bytecode.Value) bytecode.Value {
	t.Helper()
	got, err := vmFn(args)
	if err != nil {
		t.Fatalf("VM %s failed: %v", evalName, err)
	}
	spec, ok := builtins.GetSpec(evalName)
	if !ok {
		t.Fatalf("missing eval builtin spec %q", evalName)
	}
	evArgs := make([]eval.Value, len(args))
	for i, a := range args {
		switch a.Tag {
		case bytecode.TagString:
			evArgs[i] = &eval.StringValue{Value: a.AsString()}
		case bytecode.TagADT:
			ev, err := bytecodeToXmlNode(a)
			if err != nil {
				t.Fatalf("bytecodeToXmlNode: %v", err)
			}
			evArgs[i] = ev
		default:
			t.Fatalf("unsupported arg tag %s", a.Tag)
		}
	}
	want, err := spec.Impl(nil, evArgs)
	if err != nil {
		t.Fatalf("eval %s failed: %v", evalName, err)
	}
	assertVMMatchesEvalValue(t, evalName, got, want)
	return got
}

func assertVMMatchesEvalValue(t *testing.T, label string, got bytecode.Value, want eval.Value) {
	t.Helper()
	switch w := want.(type) {
	case *eval.StringValue:
		if got.Tag != bytecode.TagString || got.AsString() != w.Value {
			t.Fatalf("%s: got %v, want string %q", label, got, w.Value)
		}
	case *eval.ListValue:
		if got.Tag != bytecode.TagList {
			t.Fatalf("%s: got tag %s, want List", label, got.Tag)
		}
		elems := got.AsList()
		if len(elems) != len(w.Elements) {
			t.Fatalf("%s: got len %d, want %d", label, len(elems), len(w.Elements))
		}
		for i := range elems {
			assertVMMatchesEvalValue(t, fmt.Sprintf("%s[%d]", label, i), elems[i], w.Elements[i])
		}
	case *eval.TaggedValue:
		if got.Tag != bytecode.TagADT {
			t.Fatalf("%s: got tag %s, want ADT %s", label, got.Tag, w.CtorName)
		}
		adt := got.AsADT()
		if adt.Ctor() != w.CtorName {
			t.Fatalf("%s: got ctor %q, want %q", label, adt.Ctor(), w.CtorName)
		}
		if len(adt.Fields) != len(w.Fields) {
			t.Fatalf("%s: got %d fields, want %d", label, len(adt.Fields), len(w.Fields))
		}
		for i := range adt.Fields {
			assertVMMatchesEvalValue(t, fmt.Sprintf("%s.%s[%d]", label, w.CtorName, i), adt.Fields[i], w.Fields[i])
		}
	case *eval.RecordValue:
		if got.Tag != bytecode.TagRecord {
			t.Fatalf("%s: got tag %s, want Record", label, got.Tag)
		}
		fields := got.AsRecord()
		if len(fields) != len(w.Fields) {
			t.Fatalf("%s: got %d record fields, want %d", label, len(fields), len(w.Fields))
		}
		for _, f := range fields {
			wv, ok := w.Fields[f.Name]
			if !ok {
				t.Fatalf("%s: unexpected record field %q", label, f.Name)
			}
			assertVMMatchesEvalValue(t, fmt.Sprintf("%s.%s", label, f.Name), f.Value, wv)
		}
	default:
		t.Fatalf("%s: unexpected eval type %T", label, want)
	}
}

func parseVMXml(t *testing.T, raw string) bytecode.Value {
	t.Helper()
	res, err := builtinXmlParse([]bytecode.Value{bytecode.NewString(raw)})
	if err != nil {
		t.Fatalf("builtinXmlParse: %v", err)
	}
	adt := res.AsADT()
	if adt.Tag != resultTagOk {
		t.Fatalf("builtinXmlParse(%q) returned Err: %v", raw, adt.Fields[0])
	}
	return adt.Fields[0]
}

func TestBuiltinXmlNodeKind_AllVariants(t *testing.T) {
	elem := parseVMXml(t, `<root/>`)
	txt := bytecode.UntypedADT(xmlNodeTagText, "Text", []bytecode.Value{bytecode.NewString("hi")})
	cmt := bytecode.UntypedADT(xmlNodeTagComment, "Comment", []bytecode.Value{bytecode.NewString("c")})

	for _, tc := range []struct {
		name     string
		node     bytecode.Value
		wantTag  int
		wantCtor string
	}{
		{"Element", elem, nodeKindTagElement, "KindElement"},
		{"Text", txt, nodeKindTagText, "KindText"},
		{"Comment", cmt, nodeKindTagComment, "KindComment"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := assertXmlBuiltinParity(t, "_xml_nodeKind", builtinXmlNodeKind, []bytecode.Value{tc.node})
			adt := got.AsADT()
			if adt.Tag != tc.wantTag || adt.Ctor() != tc.wantCtor {
				t.Fatalf("got tag=%d ctor=%q, want tag=%d ctor=%q", adt.Tag, adt.Ctor(), tc.wantTag, tc.wantCtor)
			}
		})
	}

	// Defensive non-ADT fallback matches xmlNodeKindImpl (KindComment).
	got, err := builtinXmlNodeKind([]bytecode.Value{bytecode.NewInt(42)})
	if err != nil {
		t.Fatalf("non-ADT nodeKind err: %v", err)
	}
	if adt := got.AsADT(); adt.Tag != nodeKindTagComment || adt.Ctor() != "KindComment" {
		t.Fatalf("non-ADT fallback got %d/%q, want KindComment", adt.Tag, adt.Ctor())
	}

	// Verify __xml_nodeKind is registered in the VM BuiltinTable at the exact index.
	idx := -1
	for i, n := range bytecode.BuiltinNames {
		if n == "__xml_nodeKind" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("__xml_nodeKind missing from bytecode.BuiltinNames")
	}
	tableGot, err := BuiltinTable[idx]([]bytecode.Value{elem})
	if err != nil {
		t.Fatalf("BuiltinTable[__xml_nodeKind]: %v", err)
	}
	if tableGot.AsADT().Tag != nodeKindTagElement {
		t.Fatalf("BuiltinTable[__xml_nodeKind](Element) tag=%d, want %d", tableGot.AsADT().Tag, nodeKindTagElement)
	}
}

func TestBuiltinXmlQuery_AccessorsAndSerializeParity(t *testing.T) {
	doc := parseVMXml(t, `<w:document xmlns:w="urn:w"><w:p id="1" class="a&amp;b"><w:t>hello </w:t><w:t>world</w:t></w:p><w:p id="2"><w:t>single</w:t></w:p><w:empty/><!-- note --></w:document>`)
	txt := bytecode.UntypedADT(xmlNodeTagText, "Text", []bytecode.Value{bytecode.NewString("raw & <text>")})
	cmt := bytecode.UntypedADT(xmlNodeTagComment, "Comment", []bytecode.Value{bytecode.NewString(" c ")})

	children := assertXmlBuiltinParity(t, "_xml_getChildren", builtinXmlGetChildren, []bytecode.Value{doc}).AsList()
	if len(children) != 4 {
		t.Fatalf("expected 4 children, got %d", len(children))
	}

	for _, n := range append(children, doc, txt, cmt) {
		assertXmlBuiltinParity(t, "_xml_getTag", builtinXmlGetTag, []bytecode.Value{n})
		assertXmlBuiltinParity(t, "_xml_getText", builtinXmlGetText, []bytecode.Value{n})
		assertXmlBuiltinParity(t, "_xml_getChildren", builtinXmlGetChildren, []bytecode.Value{n})
		assertXmlBuiltinParity(t, "_xml_getAttr", builtinXmlGetAttr, []bytecode.Value{n, bytecode.NewString("id")})
		assertXmlBuiltinParity(t, "_xml_getAttr", builtinXmlGetAttr, []bytecode.Value{n, bytecode.NewString("class")})
		assertXmlBuiltinParity(t, "_xml_getAttr", builtinXmlGetAttr, []bytecode.Value{n, bytecode.NewString("missing")})
		assertXmlBuiltinParity(t, "_xml_serialize", builtinXmlSerialize, []bytecode.Value{n})
		assertXmlBuiltinParity(t, "_xml_serializeWithDecl", builtinXmlSerializeWithDecl, []bytecode.Value{n})
	}

	// Non-standard record attribute (duplicate attr names: getAttr returns first, findAllAttrs returns all).
	dupNode := bytecode.UntypedADT(xmlNodeTagElement, "Element", []bytecode.Value{
		bytecode.NewString("item"),
		bytecode.NewList([]bytecode.Value{
			bytecode.NewRecord([]bytecode.RecordField{
				{Name: "name", Value: bytecode.NewString("k")},
				{Name: "value", Value: bytecode.NewString("first")},
			}),
			bytecode.NewRecord([]bytecode.RecordField{
				{Name: "name", Value: bytecode.NewString("k")},
				{Name: "value", Value: bytecode.NewString("second")},
			}),
		}),
		bytecode.NewList(nil),
	})
	assertXmlBuiltinParity(t, "_xml_getAttr", builtinXmlGetAttr, []bytecode.Value{dupNode, bytecode.NewString("k")})
	assertXmlBuiltinParity(t, "_xml_findAllAttrs", builtinXmlFindAllAttrs, []bytecode.Value{dupNode, bytecode.NewString("item"), bytecode.NewString("k")})

	// Nested matching elements preserve DFS pre-order.
	nested := parseVMXml(t, `<item id="1"><item id="2"><item id="3">leaf</item></item></item>`)
	assertXmlBuiltinParity(t, "_xml_findAll", builtinXmlFindAll, []bytecode.Value{nested, bytecode.NewString("item")})
	assertXmlBuiltinParity(t, "_xml_findFirst", builtinXmlFindFirst, []bytecode.Value{nested, bytecode.NewString("item")})
	assertXmlBuiltinParity(t, "_xml_findAllTexts", builtinXmlFindAllTexts, []bytecode.Value{nested, bytecode.NewString("item")})
	assertXmlBuiltinParity(t, "_xml_findAllAttrs", builtinXmlFindAllAttrs, []bytecode.Value{nested, bytecode.NewString("item"), bytecode.NewString("id")})
}

func TestBuiltinXmlQuery_NamespaceMatchingParity2608(t *testing.T) {
	docs := []struct {
		name    string
		xml     string
		queries []string
		attr    string
	}{
		{
			name:    "declared_prefix_p",
			xml:     `<root xmlns:p="urn:pml"><p:sldId id="1">one</p:sldId></root>`,
			queries: []string{"sldId", "p:sldId", "pml:sldId", "{urn:pml}sldId", "{urn:other}sldId"},
			attr:    "id",
		},
		{
			name:    "declared_prefix_pml",
			xml:     `<root xmlns:pml="urn:pml"><pml:sldId id="2">two</pml:sldId></root>`,
			queries: []string{"sldId", "pml:sldId", "p:sldId", "{urn:pml}sldId"},
			attr:    "id",
		},
		{
			name:    "undeclared_prefix_q",
			xml:     `<root><q:sldId id="3">three</q:sldId></root>`,
			queries: []string{"sldId", "q:sldId", "p:sldId", "{urn:pml}sldId"},
			attr:    "id",
		},
		{
			name:    "default_and_undeclare",
			xml:     `<root xmlns="urn:pml"><sldId id="1">a</sldId><sub xmlns=""><sldId id="2">b</sldId></sub></root>`,
			queries: []string{"sldId", "{urn:pml}sldId", "{}sldId", "{urn:other}sldId"},
			attr:    "id",
		},
		{
			name:    "prefix_shadowing",
			xml:     `<root xmlns:p="urn:one"><p:item id="1">a</p:item><sub xmlns:p="urn:two"><p:item id="2">b</p:item></sub><p:item id="3">c</p:item></root>`,
			queries: []string{"item", "p:item", "{urn:one}item", "{urn:two}item"},
			attr:    "id",
		},
		{
			name:    "implicit_xml_prefix",
			xml:     `<root><xml:lang id="1">en</xml:lang></root>`,
			queries: []string{"lang", "xml:lang", "{" + vmXmlNamespaceURI + "}lang", "{urn:other}lang"},
			attr:    "id",
		},
	}

	for _, tc := range docs {
		t.Run(tc.name, func(t *testing.T) {
			root := parseVMXml(t, tc.xml)
			for _, q := range tc.queries {
				qVal := bytecode.NewString(q)
				assertXmlBuiltinParity(t, "_xml_findAll", builtinXmlFindAll, []bytecode.Value{root, qVal})
				assertXmlBuiltinParity(t, "_xml_findFirst", builtinXmlFindFirst, []bytecode.Value{root, qVal})
				assertXmlBuiltinParity(t, "_xml_findAllTexts", builtinXmlFindAllTexts, []bytecode.Value{root, qVal})
				assertXmlBuiltinParity(t, "_xml_findAllAttrs", builtinXmlFindAllAttrs, []bytecode.Value{root, qVal, bytecode.NewString(tc.attr)})
			}
			// Round-trip serialization parity (including #2715 xmlns decls and undeclared prefixes).
			assertXmlBuiltinParity(t, "_xml_serialize", builtinXmlSerialize, []bytecode.Value{root})
		})
	}
}

func TestBuiltinXmlSerialize_DepthLimitAndCData(t *testing.T) {
	// CData defensive parity.
	cdata := bytecode.UntypedADT(xmlNodeTagElement, "CData", []bytecode.Value{bytecode.NewString("a < b")})
	got, err := builtinXmlSerialize([]bytecode.Value{cdata})
	if err != nil {
		t.Fatalf("serialize CData: %v", err)
	}
	if got.AsString() != "<![CDATA[a < b]]>" {
		t.Fatalf("got %q, want <![CDATA[a < b]]>", got.AsString())
	}

	// Nesting depth > vmXmlMaxDepth must error (matching internal/builtins/xml_serialize.go).
	node := bytecode.UntypedADT(xmlNodeTagElement, "Element", []bytecode.Value{
		bytecode.NewString("x"), vmXmlEmptyList, vmXmlEmptyList,
	})
	for i := 0; i <= vmXmlMaxDepth; i++ {
		node = bytecode.UntypedADT(xmlNodeTagElement, "Element", []bytecode.Value{
			bytecode.NewString("x"), vmXmlEmptyList, bytecode.NewList([]bytecode.Value{node}),
		})
	}
	_, err = builtinXmlSerialize([]bytecode.Value{node})
	if err == nil || !strings.Contains(err.Error(), "maximum nesting depth exceeded") {
		t.Fatalf("expected max nesting depth error, got %v", err)
	}
}
