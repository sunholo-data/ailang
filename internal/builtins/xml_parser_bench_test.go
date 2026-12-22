package builtins

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

func generateDocxLikeXML(paragraphs int) string {
	var sb strings.Builder
	sb.Grow(paragraphs * 700)
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sb.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">`)
	sb.WriteString(`<w:body>`)
	for i := 0; i < paragraphs; i++ {
		fmt.Fprintf(&sb,
			`<w:p w:rsidR="00%06X" w:rsidRDefault="00%06X" w:rsidP="00%06X">`+
				`<w:pPr><w:pStyle w:val="Normal"/><w:spacing w:before="0" w:after="160" w:line="259" w:lineRule="auto"/></w:pPr>`+
				`<w:r w:rsidRPr="00%06X"><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/><w:sz w:val="22"/><w:b/></w:rPr><w:t xml:space="preserve">Paragraph %d: </w:t></w:r>`+
				`<w:r><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/><w:sz w:val="22"/></w:rPr><w:t>Realistic DOCX body text with repeated WordprocessingML attributes and nested formatting runs.</w:t></w:r>`+
				`<w:r><w:t xml:space="preserve"> </w:t></w:r>`+
				`<w:r><w:rPr><w:i/><w:color w:val="2F5496"/></w:rPr><w:t>Trailing run %d.</w:t></w:r>`+
				`</w:p>`,
			i&0xFFFFFF, (i+1)&0xFFFFFF, (i+2)&0xFFFFFF, (i+3)&0xFFFFFF, i, i,
		)
	}
	sb.WriteString(`<w:sectPr w:rsidR="00ABCDEF"><w:pgSz w:w="12240" w:h="15840"/></w:sectPr>`)
	sb.WriteString(`</w:body></w:document>`)
	return sb.String()
}

func BenchmarkXmlParseDocxLike(b *testing.B) {
	doc := generateDocxLikeXML(300)
	ctx := effects.NewEffContext(nil)
	arg := &eval.StringValue{Value: doc}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := xmlParseImpl(ctx, []eval.Value{arg})
		if err != nil {
			b.Fatal(err)
		}
		tv, ok := res.(*eval.TaggedValue)
		if !ok || tv.CtorName != "Ok" {
			b.Fatalf("expected Ok, got %v", res)
		}
	}
}
