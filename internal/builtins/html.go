package builtins

import (
	"fmt"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// HTML5 parsing builtins for AILANG.
// Wraps golang.org/x/net/html (WHATWG HTML5 spec-compliant parser) and emits
// the same XmlNode ADT that std/xml uses, so all tree-walking helpers
// (findAll, findFirst, getText, getAttr, …) work identically on HTML trees.
//
// Part of M-STDLIB-HTML (v0.19.1). See design_docs/implemented/v0_19_1/m-stdlib-html.md.

const (
	// Reuse the same caps as std/xml; html.go and xml.go are peer parsers and
	// callers should not have to think about which has a different budget.
	htmlMaxDepth     = xmlMaxDepth
	htmlMaxInputSize = xmlMaxInputSize

	htmlParseErrFmt = "HTML parse error: %v"
)

func init() {
	registerHtmlParse()
	registerHtmlParseFragment()
}

// ============================================================================
// _html_parse: string -> Result[XmlNode, string]
// ============================================================================

func registerHtmlParse() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/html",
		Name:    "_html_parse",
		NumArgs: 1,
		IsPure:  true,
		Type:    makeHtmlParseType,
		Impl:    htmlParseImpl,
		Metadata: &BuiltinMetadata{
			Description: "Parse an HTML5 document into an XmlNode tree",
			LongDesc:    "Lenient WHATWG HTML5 parse via golang.org/x/net/html. Handles unclosed tags, boolean attributes, overlapping nesting, mixed-case tags, and other real-world HTML5 deviations. Returns the <html> element at the top level (DOCTYPE and the synthetic document root are stripped). Rejects input >50MB and tree depth >256.",
			Params: []ParamDoc{
				{Name: "html", Description: "HTML string to parse"},
			},
			Returns: "Result[XmlNode, string] - Ok(XmlNode tree rooted at <html>) or Err(error message)",
			Examples: []Example{
				{Code: `_html_parse("<p>hello<p>world")`, Description: `Returns Ok with two sibling <p> elements (lenient auto-close)`},
				{Code: `_html_parse("<input disabled>")`, Description: `Boolean attribute "disabled" becomes {name: "disabled", value: ""}`},
			},
			SeeAlso:   []string{"_html_parseFragment", "_xml_parse", "_xml_findAll", "_xml_getText"},
			Since:     "v0.19.1",
			Stability: StabilityStable,
			Tags:      []string{"html", "parsing", "tree", "adt"},
			Category:  "html",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _html_parse: %v", err))
	}
}

func makeHtmlParseType() types.Type {
	T := types.NewBuilder()
	xmlNodeType := T.Con("XmlNode")
	return T.Func(T.String()).Returns(
		T.App("Result", xmlNodeType, T.String()),
	).Build()
}

func htmlParseImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	strVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_html_parse: expected String, got %T", args[0])
	}

	node, errMsg := ParseHTML(strVal.Value, evalXMLBuilder)
	if errMsg != "" {
		return xmlMakeErr(errMsg), nil
	}
	return xmlMakeOk(node), nil
}

// ============================================================================
// _html_parseFragment: string -> Result[List[XmlNode], string]
// ============================================================================

func registerHtmlParseFragment() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/html",
		Name:    "_html_parseFragment",
		NumArgs: 1,
		IsPure:  true,
		Type:    makeHtmlParseFragmentType,
		Impl:    htmlParseFragmentImpl,
		Metadata: &BuiltinMetadata{
			Description: "Parse an HTML5 fragment into a list of XmlNode roots",
			LongDesc:    "Lenient HTML5 fragment parse — no <html>/<head>/<body> wrapper is synthesized. Useful for parsing snippets like email bodies or CMS-authored content. Returns a list of top-level nodes (Elements, Text, Comments) in document order.",
			Params: []ParamDoc{
				{Name: "html", Description: "HTML fragment string to parse"},
			},
			Returns: "Result[List[XmlNode], string] - Ok(list of fragment roots) or Err(message)",
			Examples: []Example{
				{Code: `_html_parseFragment("<p>a</p><p>b</p>")`, Description: `Returns Ok with two top-level <p> elements`},
			},
			SeeAlso:   []string{"_html_parse"},
			Since:     "v0.19.1",
			Stability: StabilityStable,
			Tags:      []string{"html", "parsing", "fragment"},
			Category:  "html",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _html_parseFragment: %v", err))
	}
}

func makeHtmlParseFragmentType() types.Type {
	T := types.NewBuilder()
	xmlNodeType := T.Con("XmlNode")
	return T.Func(T.String()).Returns(
		T.App("Result", T.List(xmlNodeType), T.String()),
	).Build()
}

func htmlParseFragmentImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	strVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_html_parseFragment: expected String, got %T", args[0])
	}

	nodes, errMsg := ParseHTMLFragment(strVal.Value, evalXMLBuilder)
	if errMsg != "" {
		return xmlMakeErr(errMsg), nil
	}
	return xmlMakeOk(&eval.ListValue{Elements: nodes}), nil
}

// ============================================================================
// The parser, shared by both engines
// ============================================================================

// XMLNodeBuilder makes XmlNode values for one engine, so that the VM and the
// evaluator share the parser and neither converts the other's tree.
type XMLNodeBuilder[V any] struct {
	Element func(tag string, attrs, children []V) V
	Text    func(content string) V
	Comment func(content string) V
	Attr    func(name, value string) V
}

var evalXMLBuilder = XMLNodeBuilder[eval.Value]{
	Element: makeXmlElement,
	Text:    makeXmlText,
	Comment: makeXmlComment,
	Attr:    makeXmlAttr,
}

// ParseHTML parses a document and returns its <html> element, or the text for
// Err in errMsg.
func ParseHTML[V any](input string, b XMLNodeBuilder[V]) (node V, errMsg string) {
	var none V
	if len(input) > htmlMaxInputSize {
		return none, htmlTooLarge(input)
	}
	doc, err := html.Parse(strings.NewReader(input))
	if err != nil {
		return none, fmt.Sprintf(htmlParseErrFmt, err)
	}

	// html.Parse always returns a DocumentNode. We want the first ElementNode
	// child (the <html> element). Skip Doctype/Comment siblings at the top
	// level — those are document-level metadata, not part of the content tree.
	for c := doc.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			node, _, err := buildHTMLNode(c, 0, b)
			if err != nil {
				return none, fmt.Sprintf(htmlParseErrFmt, err)
			}
			return node, ""
		}
	}
	return none, "HTML parse error: no root element found"
}

// ParseHTMLFragment parses a fragment and returns its top-level nodes, or the
// text for Err in errMsg.
func ParseHTMLFragment[V any](input string, b XMLNodeBuilder[V]) (nodes []V, errMsg string) {
	if len(input) > htmlMaxInputSize {
		return nil, htmlTooLarge(input)
	}
	bodyCtx := &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"}
	parsed, err := html.ParseFragment(strings.NewReader(input), bodyCtx)
	if err != nil {
		return nil, fmt.Sprintf(htmlParseErrFmt, err)
	}
	nodes = make([]V, 0, len(parsed))
	for _, n := range parsed {
		node, ok, err := buildHTMLNode(n, 0, b)
		if err != nil {
			return nil, fmt.Sprintf(htmlParseErrFmt, err)
		}
		if ok {
			nodes = append(nodes, node)
		}
	}
	return nodes, ""
}

func htmlTooLarge(input string) string {
	return fmt.Sprintf("HTML input too large: %d bytes (max %d)", len(input), htmlMaxInputSize)
}

// buildHTMLNode converts a *html.Node subtree into the same XmlNode shape
// std/xml produces. ok is false for a node with no XmlNode form (a doctype).
func buildHTMLNode[V any](n *html.Node, depth int, b XMLNodeBuilder[V]) (node V, ok bool, err error) {
	if depth > htmlMaxDepth {
		return node, false, fmt.Errorf("maximum depth exceeded (%d)", htmlMaxDepth)
	}

	switch n.Type {
	case html.ElementNode:
		attrs := make([]V, 0, len(n.Attr))
		for _, a := range n.Attr {
			// HTML5 doesn't really namespace; flatten to local name.
			attrs = append(attrs, b.Attr(a.Key, a.Val))
		}

		children := make([]V, 0)
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			child, ok, err := buildHTMLNode(c, depth+1, b)
			if err != nil {
				return node, false, err
			}
			if ok {
				children = append(children, child)
			}
		}
		return b.Element(n.Data, attrs, children), true, nil

	case html.TextNode:
		return b.Text(n.Data), true, nil

	case html.CommentNode:
		return b.Comment(n.Data), true, nil

	default:
		// DoctypeNode, DocumentNode, ErrorNode and any future kind: skipped.
		return node, false, nil
	}
}
