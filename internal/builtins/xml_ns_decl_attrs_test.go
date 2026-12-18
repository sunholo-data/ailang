package builtins

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

// #2715: namespace declarations are surfaced as attributes named "xmlns" and
// "xmlns:<prefix>", so a declaration cannot be confused with an ordinary
// unprefixed attribute and serialize(parse(x)) keeps the declarations its
// prefixes need.
func TestXmlParse_NamespaceDeclarationsAreAttributes(t *testing.T) {
	root := parseTestXml(t, `<r xmlns="urn:d" xmlns:a="urn:a" a:x="1" xml:lang="en" b="2"/>`)
	el := root.(*eval.TaggedValue)
	got := []string{}
	for _, v := range el.Fields[1].(*eval.ListValue).Elements {
		rec := v.(*eval.RecordValue)
		got = append(got, rec.Fields["name"].(*eval.StringValue).Value+"="+rec.Fields["value"].(*eval.StringValue).Value)
	}
	want := []string{"xmlns=urn:d", "xmlns:a=urn:a", "a:x=1", "xml:lang=en", "b=2"}
	if len(got) != len(want) {
		t.Fatalf("attrs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("attrs = %v, want %v", got, want)
		}
	}
}

func TestXmlSerialize_RoundTripKeepsNamespaceDeclarations(t *testing.T) {
	src := `<w:p xmlns:w="urn:w"><w:t w:val="1">x</w:t></w:p>`
	root := parseTestXml(t, src)
	out, err := xmlSerializeImpl(xmlTestCtx(t), []eval.Value{root})
	if err != nil {
		t.Fatal(err)
	}
	s := out.(*eval.StringValue).Value
	if s != src {
		t.Fatalf("serialize(parse(x)) = %q, want %q", s, src)
	}
}
