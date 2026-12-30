package builtins

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

// Regression tests for #2608: std/xml namespace prefix handling and query matching.
func TestXmlNamespace_ReproABC(t *testing.T) {
	ctx := xmlTestCtx(t)
	cases := []struct {
		name      string
		xml       string
		wantTag   string
		wantClark bool // matches {urn:pml}sldId
		exactHit  string
		exactMiss string
	}{
		{
			name:      "declared prefix p",
			xml:       `<root xmlns:p="urn:pml"><p:sldId id="1">one</p:sldId></root>`,
			wantTag:   "p:sldId",
			wantClark: true,
			exactHit:  "p:sldId",
			exactMiss: "pml:sldId",
		},
		{
			name:      "declared prefix pml",
			xml:       `<root xmlns:pml="urn:pml"><pml:sldId id="2">two</pml:sldId></root>`,
			wantTag:   "pml:sldId",
			wantClark: true,
			exactHit:  "pml:sldId",
			exactMiss: "p:sldId",
		},
		{
			name:      "undeclared prefix q",
			xml:       `<root><q:sldId id="3">three</q:sldId></root>`,
			wantTag:   "q:sldId",
			wantClark: false,
			exactHit:  "q:sldId",
			exactMiss: "p:sldId",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := parseTestXml(t, tc.xml)

			// Local-name query matches regardless of declared or undeclared prefix.
			gotLocal, err := xmlFindAllImpl(ctx, []eval.Value{root, &eval.StringValue{Value: "sldId"}})
			if err != nil {
				t.Fatalf("findAll local: %v", err)
			}
			localList := gotLocal.(*eval.ListValue)
			if len(localList.Elements) != 1 {
				t.Fatalf("findAll(\"sldId\") got %d elements, want 1", len(localList.Elements))
			}
			xmlAssertElement(t, localList.Elements[0], tc.wantTag)

			// Exact prefix-qualified query still matches only its exact prefix.
			gotExact, err := xmlFindAllImpl(ctx, []eval.Value{root, &eval.StringValue{Value: tc.exactHit}})
			if err != nil {
				t.Fatalf("findAll exact hit: %v", err)
			}
			if len(gotExact.(*eval.ListValue).Elements) != 1 {
				t.Fatalf("findAll(%q) got %d elements, want 1", tc.exactHit, len(gotExact.(*eval.ListValue).Elements))
			}
			gotMiss, err := xmlFindAllImpl(ctx, []eval.Value{root, &eval.StringValue{Value: tc.exactMiss}})
			if err != nil {
				t.Fatalf("findAll exact miss: %v", err)
			}
			if len(gotMiss.(*eval.ListValue).Elements) != 0 {
				t.Fatalf("findAll(%q) got %d elements, want 0", tc.exactMiss, len(gotMiss.(*eval.ListValue).Elements))
			}

			// Clark notation matches by resolved namespace URI + local name.
			gotClark, err := xmlFindAllImpl(ctx, []eval.Value{root, &eval.StringValue{Value: "{urn:pml}sldId"}})
			if err != nil {
				t.Fatalf("findAll Clark: %v", err)
			}
			wantClarkCount := 0
			if tc.wantClark {
				wantClarkCount = 1
			}
			if len(gotClark.(*eval.ListValue).Elements) != wantClarkCount {
				t.Fatalf("findAll(\"{urn:pml}sldId\") got %d elements, want %d", len(gotClark.(*eval.ListValue).Elements), wantClarkCount)
			}

			// findFirst mirrors findAll.
			first, err := xmlFindFirstImpl(ctx, []eval.Value{root, &eval.StringValue{Value: "sldId"}})
			if err != nil {
				t.Fatalf("findFirst: %v", err)
			}
			xmlAssertElement(t, xmlAssertSome(t, first), tc.wantTag)

			// findAllTexts and findAllAttrs mirror findAll.
			texts, err := xmlFindAllTextsImpl(ctx, []eval.Value{root, &eval.StringValue{Value: "sldId"}})
			if err != nil {
				t.Fatalf("findAllTexts: %v", err)
			}
			if len(texts.(*eval.ListValue).Elements) != 1 {
				t.Fatalf("findAllTexts(\"sldId\") got %d, want 1", len(texts.(*eval.ListValue).Elements))
			}
			attrs, err := xmlFindAllAttrsImpl(ctx, []eval.Value{root, &eval.StringValue{Value: "sldId"}, &eval.StringValue{Value: "id"}})
			if err != nil {
				t.Fatalf("findAllAttrs: %v", err)
			}
			if len(attrs.(*eval.ListValue).Elements) != 1 {
				t.Fatalf("findAllAttrs(\"sldId\", \"id\") got %d, want 1", len(attrs.(*eval.ListValue).Elements))
			}
		})
	}
}

func TestXmlNamespace_DefaultAndShadowing(t *testing.T) {
	ctx := xmlTestCtx(t)

	// Default xmlns declaration + empty xmlns undeclaration.
	doc := `<root xmlns="urn:pml"><sldId id="1"/><sub xmlns=""><sldId id="2"/></sub></root>`
	root := parseTestXml(t, doc)

	assertCount := func(query string, want int) {
		t.Helper()
		res, err := xmlFindAllImpl(ctx, []eval.Value{root, &eval.StringValue{Value: query}})
		if err != nil {
			t.Fatalf("findAll(%q): %v", query, err)
		}
		if got := len(res.(*eval.ListValue).Elements); got != want {
			t.Fatalf("findAll(%q) = %d, want %d", query, got, want)
		}
	}

	assertCount("sldId", 2)
	assertCount("{urn:pml}sldId", 1)
	assertCount("{}sldId", 1)
	assertCount("{urn:other}sldId", 0)

	// Prefix shadowing across nested scopes.
	shadowDoc := `<root xmlns:p="urn:one"><p:item>a</p:item><sub xmlns:p="urn:two"><p:item>b</p:item></sub><p:item>c</p:item></root>`
	shadowRoot := parseTestXml(t, shadowDoc)

	oneTexts, err := xmlFindAllTextsImpl(ctx, []eval.Value{shadowRoot, &eval.StringValue{Value: "{urn:one}item"}})
	if err != nil {
		t.Fatalf("findAllTexts urn:one: %v", err)
	}
	if elems := oneTexts.(*eval.ListValue).Elements; len(elems) != 2 ||
		elems[0].(*eval.StringValue).Value != "a" ||
		elems[1].(*eval.StringValue).Value != "c" {
		t.Fatalf("urn:one texts = %v, want [a c]", elems)
	}

	twoTexts, err := xmlFindAllTextsImpl(ctx, []eval.Value{shadowRoot, &eval.StringValue{Value: "{urn:two}item"}})
	if err != nil {
		t.Fatalf("findAllTexts urn:two: %v", err)
	}
	if elems := twoTexts.(*eval.ListValue).Elements; len(elems) != 1 ||
		elems[0].(*eval.StringValue).Value != "b" {
		t.Fatalf("urn:two texts = %v, want [b]", elems)
	}

	allItems, err := xmlFindAllImpl(ctx, []eval.Value{shadowRoot, &eval.StringValue{Value: "item"}})
	if err != nil {
		t.Fatalf("findAll item: %v", err)
	}
	if got := len(allItems.(*eval.ListValue).Elements); got != 3 {
		t.Fatalf("findAll(\"item\") = %d, want 3", got)
	}
}

func TestXmlNamespace_ShadowedAlias(t *testing.T) {
	ctx := xmlTestCtx(t)
	// Both aliases name urn:one at the root, but only b still does inside sub.
	const doc = `<root xmlns:a="urn:one" xmlns:b="urn:one"><sub xmlns:a="urn:two"><b:item/></sub></root>`
	root := parseTestXml(t, doc)
	for _, tc := range []struct {
		query string
		want  int
	}{
		{"b:item", 1},
		{"a:item", 0},
		{"{urn:one}item", 1},
		{"{urn:two}item", 0},
	} {
		query := &eval.StringValue{Value: tc.query}
		tree, err := xmlFindAllImpl(ctx, []eval.Value{root, query})
		if err != nil {
			t.Fatal(err)
		}
		if got := len(tree.(*eval.ListValue).Elements); got != tc.want {
			t.Errorf("findAll(%q) = %d, want %d", tc.query, got, tc.want)
		}
		stream, err := xmlParseElementsImpl(ctx, []eval.Value{
			&eval.StringValue{Value: doc}, query, &eval.IntValue{Value: 10},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := len(xmlAssertOk(t, stream).(*eval.ListValue).Elements); got != tc.want {
			t.Errorf("parseElements(%q) = %d, want %d", tc.query, got, tc.want)
		}
	}
}

func TestXmlNamespace_StreamingAndRoundTrip(t *testing.T) {
	ctx := xmlTestCtx(t)
	doc := `<root xmlns:p="urn:pml"><p:sldId id="1"/><p:sldId id="2"/></root>`

	for _, tc := range []struct {
		query string
		want  int
	}{
		{"sldId", 2},
		{"p:sldId", 2},
		{"q:sldId", 0},
		{"{urn:pml}sldId", 2},
		{"{urn:other}sldId", 0},
	} {
		res, err := xmlParseElementsImpl(ctx, []eval.Value{
			&eval.StringValue{Value: doc},
			&eval.StringValue{Value: tc.query},
			&eval.IntValue{Value: 10},
		})
		if err != nil {
			t.Fatalf("parseElements(%q): %v", tc.query, err)
		}
		list := xmlAssertOk(t, res).(*eval.ListValue)
		if len(list.Elements) != tc.want {
			t.Fatalf("parseElements(%q) got %d, want %d", tc.query, len(list.Elements), tc.want)
		}
		for _, el := range list.Elements {
			xmlAssertElement(t, el, "p:sldId")
		}
	}

	// Undeclared prefix round-trips verbatim instead of being stripped.
	const undeclared = `<root><q:sldId/></root>`
	root := parseTestXml(t, undeclared)
	out, err := xmlSerializeImpl(ctx, []eval.Value{root})
	if err != nil {
		t.Fatalf("serialize: %v", err)
	}
	if got := out.(*eval.StringValue).Value; got != undeclared {
		t.Fatalf("serialize(parse(%q)) = %q, want %q", undeclared, got, undeclared)
	}
}
