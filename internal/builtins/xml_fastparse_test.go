package builtins

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

func parseViaDecoderForTest(t *testing.T, input string) eval.Value {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(input))
	arena := newXmlParseArena()
	defer arena.release()
	children, err := parseXmlChildrenArena(decoder, 0, nil, false, arena)
	if err != nil {
		return xmlMakeErr("XML parse error: " + err.Error())
	}
	if len(children) == 0 {
		return xmlMakeErr("XML parse error: empty document")
	}
	if len(children) == 1 {
		return xmlMakeOk(children[0])
	}
	return xmlMakeOk(arena.makeElement("", nil, children))
}

func TestXmlFastParse_MatchesDecoder(t *testing.T) {
	cases := []struct {
		name string
		xml  string
	}{
		{"simple", `<root><a k="v">hello</a><b/></root>`},
		{"entities_text", `<root>&lt;&gt;&amp;&quot;&apos;&#65;&#x42;&#x1F600;</root>`},
		{"entities_attr", `<root a="x&amp;y&lt;z&quot;w&apos;&#49;&#x32;"/>`},
		{"attr_ws_norm", "<root a=\"one\ttwo\nthree\rfour\r\nfive\"/>"},
		{"crlf_text", "<root>line1\r\nline2\rline3</root>"},
		{"single_quotes", `<root a='single' b = "double" c=''></root>`},
		{"comment_and_cdata", "<?xml version=\"1.0\"?><root><!-- a\r\ncomment --><![CDATA[<raw>&text\r\n]]></root>"},
		{"cdata_whitespace_default", `<root><![CDATA[   ]]></root>`},
		{"cdata_whitespace_preserve", `<root xml:space="preserve"><![CDATA[   ]]></root>`},
		{"xml_space_entity", `<root><t xml:space="&#112;reserve"> </t></root>`},
		{"xml_space_self_closing", `<root><t xml:space="preserve"/><u xml:space="preserve"> </u></root>`},
		{"namespaces_and_implicit", `<w:p xmlns:w="urn:w" xmlns="urn:d"><w:t xml:space="preserve" xml:lang="en" w:val="1"> </w:t></w:p>`},
		{"undeclared_prefix", `<root><q:item q:id="1">x</q:item></root>`},
		{"duplicate_named_prefix_fallback", `<root xmlns:b="urn:x" xmlns:a="urn:x"><b:item/></root>`},
		{"prefix_rebind_fallback", `<root xmlns:p="urn:one"><p:a/><sub xmlns:p="urn:two"><p:b/></sub></root>`},
		{"unicode_tag_fallback", `<root><café>ok</café></root>`},
		{"repeated_leaves_hashcons", `<w:body><w:p><w:rPr><w:b/><w:sz w:val="22"/></w:rPr><w:t xml:space="preserve"> </w:t></w:p><w:p><w:rPr><w:b/><w:sz w:val="22"/></w:rPr><w:t xml:space="preserve"> </w:t></w:p></w:body>`},
		{"multi_root", `<a>1</a><b>2</b>`},
		{"bare_text", `just text`},
		{"empty_doc", ``},
		{"comment_with_double_dash_err", `<root><!-- bad -- comment --></root>`},
		{"mismatched_tag_err", `<root><a></b></root>`},
		{"unclosed_tag_err", `<root><a></root>`},
		{"unclosed_quote_err", `<root a="unclosed></root>`},
		{"unclosed_comment_err", `<root><!-- unclosed`},
		{"unclosed_cdata_err", `<root><![CDATA[unclosed`},
		{"doctype_fallback", `<!DOCTYPE root [<!ENTITY hi "hello">]><root>&hi;</root>`},
		{"unknown_entity_fallback", `<root>&unknown;</root>`},
		{"long_text_over_cache_limit", `<root>` + strings.Repeat("abcdefghij", 20) + `</root>`},
		{"long_attr_over_cache_limit", `<root a="` + strings.Repeat("0123456789", 20) + `"/>`},
		{"many_attrs", `<root a1="1" a2="2" a3="3" a4="4" a5="5" a6="6" a7="7" a8="8" a9="9"/>`},
		{"docx_like", generateDocxLikeXML(5)},
	}

	ctx := xmlTestCtx(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := xmlParseImpl(ctx, []eval.Value{&eval.StringValue{Value: tc.xml}})
			if err != nil {
				t.Fatalf("xmlParseImpl error: %v", err)
			}
			want := parseViaDecoderForTest(t, tc.xml)
			if got.String() != want.String() {
				t.Fatalf("AST mismatch:\n got: %s\nwant: %s", got.String(), want.String())
			}
		})
	}
}

func TestXmlFastParse_WithLimit(t *testing.T) {
	ctx := xmlTestCtx(t)
	doc := `<root xml:space="preserve"><a> </a><!--c--><![CDATA[x]]></root>`
	// Nodes: root, a, " ", comment, "x" = 5
	res, err := xmlParseWithLimitImpl(ctx, []eval.Value{
		&eval.StringValue{Value: doc},
		&eval.IntValue{Value: 4},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	xmlAssertErr(t, res, "node limit exceeded")

	res, err = xmlParseWithLimitImpl(ctx, []eval.Value{
		&eval.StringValue{Value: doc},
		&eval.IntValue{Value: 5},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	xmlAssertOk(t, res)
}

func TestXmlFastParse_DepthBoundary(t *testing.T) {
	ctx := xmlTestCtx(t)
	makeNested := func(depth int) string {
		var sb strings.Builder
		for i := 0; i < depth; i++ {
			sb.WriteString("<a>")
		}
		for i := 0; i < depth; i++ {
			sb.WriteString("</a>")
		}
		return sb.String()
	}

	okRes, err := xmlParseImpl(ctx, []eval.Value{&eval.StringValue{Value: makeNested(xmlMaxDepth)}})
	if err != nil {
		t.Fatal(err)
	}
	xmlAssertOk(t, okRes)

	errRes, err := xmlParseImpl(ctx, []eval.Value{&eval.StringValue{Value: makeNested(xmlMaxDepth + 1)}})
	if err != nil {
		t.Fatal(err)
	}
	xmlAssertErr(t, errRes, "maximum depth exceeded")
}
