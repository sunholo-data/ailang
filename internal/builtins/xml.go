package builtins

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// XML parsing builtins for AILANG
// These provide read-only XML parsing and querying as pure functions
// Part of M-STDLIB-XML (v0.7.3)

const (
	xmlMaxDepth     = 256
	xmlMaxInputSize = 50 * 1024 * 1024 // 50MB

	// xmlNamespaceURI is the namespace the "xml" prefix is bound to by
	// definition (XML Namespaces §3). It is never declared with an xmlns
	// attribute — the spec forbids binding it to any other prefix — so it
	// can never appear in a prefixMap and must be recognised structurally.
	xmlNamespaceURI = "http://www.w3.org/XML/1998/namespace"
)

func init() {
	registerXmlParse()
	registerXmlParseElements()
	// registerXmlParseFold is in xml_fold.go init()
	registerXmlParseWithLimit()
	registerXmlGetText()
	registerXmlGetAttr()
	registerXmlGetChildren()
	registerXmlGetTag()
}

// ============================================================================
// XmlNode ADT constructors
// ============================================================================

// makeXmlElement creates Element(tag, attrs, children)
func makeXmlElement(tag string, attrs []eval.Value, children []eval.Value) eval.Value {
	var attrList, childList *eval.ListValue
	if len(attrs) == 0 {
		attrList = xmlEmptyList
	} else {
		attrList = &eval.ListValue{Elements: attrs}
	}
	if len(children) == 0 {
		childList = xmlEmptyList
	} else {
		childList = &eval.ListValue{Elements: children}
	}
	return &eval.TaggedValue{
		ModulePath: "std/xml",
		TypeName:   "XmlNode",
		CtorName:   "Element",
		Fields: []eval.Value{
			&eval.StringValue{Value: tag},
			attrList,
			childList,
		},
	}
}

// makeXmlText creates Text(content)
func makeXmlText(content string) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/xml",
		TypeName:   "XmlNode",
		CtorName:   "Text",
		Fields:     []eval.Value{&eval.StringValue{Value: content}},
	}
}

// makeXmlComment creates Comment(content)
func makeXmlComment(content string) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/xml",
		TypeName:   "XmlNode",
		CtorName:   "Comment",
		Fields:     []eval.Value{&eval.StringValue{Value: content}},
	}
}

// makeXmlAttr creates {name: string, value: string} record
func makeXmlAttr(name, value string) eval.Value {
	return &eval.RecordValue{
		Fields: map[string]eval.Value{
			"name":  &eval.StringValue{Value: name},
			"value": &eval.StringValue{Value: value},
		},
	}
}

// Result helpers reusing the same pattern as zip.go
func xmlMakeOk(val eval.Value) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{val},
	}
}

func xmlMakeErr(msg string) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Err",
		Fields:     []eval.Value{&eval.StringValue{Value: msg}},
	}
}

// Option helpers
func xmlMakeSome(val eval.Value) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/option",
		TypeName:   "Option",
		CtorName:   "Some",
		Fields:     []eval.Value{val},
	}
}

func xmlMakeNone() eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/option",
		TypeName:   "Option",
		CtorName:   "None",
		Fields:     []eval.Value{},
	}
}

// ============================================================================
// _xml_parse: string -> Result[XmlNode, string]
// ============================================================================

func registerXmlParse() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/xml",
		Name:    "_xml_parse",
		NumArgs: 1,
		IsPure:  true,
		Type:    makeXmlParseType,
		Impl:    xmlParseImpl,
		Metadata: &BuiltinMetadata{
			Description: "Parse an XML string into an XmlNode tree",
			LongDesc:    "Parses well-formed XML into an XmlNode algebraic data type tree. Supports elements, text, CDATA, and comments. Namespace prefixes are preserved on tags and attributes (e.g., w:p, w:val); the implicitly-bound xml prefix is recognised structurally, so xml:space/xml:lang/xml:id keep it. Whitespace-only text nodes are dropped unless xml:space=\"preserve\" is in scope, which is inherited by descendants until an xml:space=\"default\" overrides it. Rejects input >50MB and depth >256.",
			Params: []ParamDoc{
				{Name: "xml", Description: "XML string to parse"},
			},
			Returns: "Result[XmlNode, string] - Ok(XmlNode tree) or Err(error message)",
			Examples: []Example{
				{Code: `_xml_parse("<root><item>hello</item></root>")`, Description: `Returns Ok(Element("root", [], [Element("item", [], [Text("hello")])]))`},
				{Code: `_xml_parse("not xml")`, Description: `Returns Err("XML parse error: ...")`},
			},
			SeeAlso:   []string{"_xml_findAll", "_xml_findFirst", "_xml_getText", "_xml_getAttr"},
			Since:     "v0.7.3",
			Stability: StabilityStable,
			Tags:      []string{"xml", "parsing", "tree", "adt"},
			Category:  "xml",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _xml_parse: %v", err))
	}
}

func makeXmlParseType() types.Type {
	T := types.NewBuilder()
	xmlNodeType := T.Con("XmlNode")
	return T.Func(T.String()).Returns(
		T.App("Result", xmlNodeType, T.String()),
	).Build()
}

func xmlParseImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	strVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_xml_parse: expected String, got %T", args[0])
	}

	input := strVal.Value
	if len(input) > xmlMaxInputSize {
		return xmlMakeErr(fmt.Sprintf("XML input too large: %d bytes (max %d)", len(input), xmlMaxInputSize)), nil
	}

	if res, ok := fastParseXml(input, false, 0); ok {
		return res, nil
	}

	decoder := xml.NewDecoder(strings.NewReader(input))
	arena := newXmlParseArena()
	defer arena.release()
	children, err := parseXmlChildrenArena(decoder, 0, nil, false, arena)
	if err != nil {
		return xmlMakeErr(fmt.Sprintf("XML parse error: %v", err)), nil
	}

	if len(children) == 0 {
		return xmlMakeErr("XML parse error: empty document"), nil
	}
	if len(children) == 1 {
		return xmlMakeOk(children[0]), nil
	}
	return xmlMakeOk(arena.makeElement("", nil, children)), nil
}

// ============================================================================
// _xml_parseElements: string -> string -> int -> Result[List[XmlNode], string]
// Streaming element extraction — never builds full tree
// ============================================================================

func registerXmlParseElements() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/xml",
		Name:    "_xml_parseElements",
		NumArgs: 3,
		IsPure:  true,
		Type:    makeXmlParseElementsType,
		Impl:    xmlParseElementsImpl,
		Metadata: &BuiltinMetadata{
			Description: "Stream-parse XML extracting up to N elements matching a tag",
			LongDesc:    "Scans the XML token stream without building a full tree. Only builds subtrees for elements matching the given tag name, stopping after maxResults matches. Memory usage is O(largest matched element) instead of O(entire document).",
			Params: []ParamDoc{
				{Name: "xml", Description: "XML string to parse"},
				{Name: "tagName", Description: "Tag name to extract"},
				{Name: "maxResults", Description: "Maximum number of elements to extract"},
			},
			Returns: "Result[List[XmlNode], string] - Ok(list of matched elements) or Err(message)",
			Examples: []Example{
				{Code: `_xml_parseElements(sheetXml, "row", 10000)`, Description: "Extract first 10000 <row> elements from large spreadsheet XML"},
			},
			SeeAlso:   []string{"_xml_parse", "_xml_findAll", "_xml_parseWithLimit"},
			Since:     "v0.9.3",
			Stability: StabilityStable,
			Tags:      []string{"xml", "parsing", "streaming", "performance"},
			Category:  "xml",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _xml_parseElements: %v", err))
	}
}

func makeXmlParseElementsType() types.Type {
	T := types.NewBuilder()
	xmlNodeType := T.Con("XmlNode")
	return T.Func(T.String(), T.String(), T.Int()).Returns(
		T.App("Result", T.List(xmlNodeType), T.String()),
	).Build()
}

func xmlParseElementsImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	strVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_xml_parseElements: expected String for xml, got %T", args[0])
	}
	tagVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_xml_parseElements: expected String for tagName, got %T", args[1])
	}
	limitVal, ok := args[2].(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("_xml_parseElements: expected Int for maxResults, got %T", args[2])
	}

	input := strVal.Value
	if len(input) > xmlMaxInputSize {
		return xmlMakeErr(fmt.Sprintf("XML input too large: %d bytes (max %d)", len(input), xmlMaxInputSize)), nil
	}

	tagName := tagVal.Value
	limit := int(limitVal.Value)
	if limit <= 0 {
		return xmlMakeOk(&eval.ListValue{Elements: nil}), nil
	}

	decoder := xml.NewDecoder(strings.NewReader(input))
	var results []eval.Value
	scanForElements(decoder, parseXmlTagQuery(tagName), nil, limit, &results)

	return xmlMakeOk(&eval.ListValue{Elements: results}), nil
}

// scanForElements walks the XML token stream, building subtrees only for matching
// elements and descending (without allocation) into non-matching elements.
// Returns true if the limit was reached.
func scanForElements(decoder *xml.Decoder, q xmlTagQuery, pm *prefixMap, limit int, results *[]eval.Value) bool {
	for {
		tok, err := decoder.Token()
		if err != nil {
			return false // EOF or error — stop scanning
		}

		switch t := tok.(type) {
		case xml.StartElement:
			localPM := extractPrefixMap(t, pm)
			resolvedName := resolveTagName(t.Name, localPM)
			if q.matches(resolvedName, localPM) {
				// Build subtree for this matched element
				attrs := buildAttrs(t, localPM)
				childNodes, err := parseXmlChildren(decoder, 1, localPM, spaceMode(t, false))
				if err != nil {
					return false
				}
				*results = append(*results, makeXmlElement(resolvedName, attrs, childNodes))
				if len(*results) >= limit {
					return true
				}
			} else {
				// Descend into non-matching element (just keep scanning)
				if scanForElements(decoder, q, localPM, limit, results) {
					return true
				}
			}
		case xml.EndElement:
			return false // End of current element scope
		}
		// CharData, Comment, etc. — skip without allocation
	}
}

// extractPrefixMap builds a prefixMap from a StartElement's xmlns attributes.
// Returns parent unchanged when no xmlns declarations are present.
func extractPrefixMap(start xml.StartElement, parent *prefixMap) *prefixMap {
	var pm *prefixMap
	for _, a := range start.Attr {
		if a.Name.Space == "xmlns" {
			if pm == nil {
				pm = &prefixMap{parent: parent, entries: make(map[string]string)}
			}
			pm.entries[a.Name.Local] = a.Value
		} else if a.Name.Local == "xmlns" && a.Name.Space == "" {
			if pm == nil {
				pm = &prefixMap{parent: parent, entries: make(map[string]string)}
			}
			pm.entries[""] = a.Value
		}
	}
	if pm == nil {
		return parent
	}
	return pm
}

// buildAttrs extracts a StartElement's attributes in document order.
//
// Namespace declarations are kept, named "xmlns" and "xmlns:<prefix>" (#2715).
// They must be handled before resolveTagName: it would map xmlns:a to the bare
// local name "a", which is indistinguishable from an ordinary attribute, and
// serialize(parse(x)) would then lose the declarations its prefixes need.
func buildAttrs(start xml.StartElement, pm *prefixMap) []eval.Value {
	attrs := make([]eval.Value, 0, len(start.Attr))
	for _, a := range start.Attr {
		attrs = append(attrs, makeXmlAttr(attrName(a.Name, pm), a.Value))
	}
	return attrs
}

// attrName renders an attribute name, keeping namespace declarations as such.
func attrName(name xml.Name, pm *prefixMap) string {
	switch {
	case name.Space == "xmlns":
		return "xmlns:" + name.Local
	case name.Space == "" && name.Local == "xmlns":
		return "xmlns"
	}
	return resolveTagName(name, pm)
}

// ============================================================================
// _xml_parseWithLimit: string -> int -> Result[XmlNode, string]
// Full parse with node count limit — fail fast on huge documents
// ============================================================================

func registerXmlParseWithLimit() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/xml",
		Name:    "_xml_parseWithLimit",
		NumArgs: 2,
		IsPure:  true,
		Type:    makeXmlParseWithLimitType,
		Impl:    xmlParseWithLimitImpl,
		Metadata: &BuiltinMetadata{
			Description: "Parse XML with a node count limit to prevent OOM on large documents",
			LongDesc:    "Like parse() but tracks the total number of nodes created. Returns Err if the count exceeds maxNodes, preventing memory exhaustion on pathologically large XML documents.",
			Params: []ParamDoc{
				{Name: "xml", Description: "XML string to parse"},
				{Name: "maxNodes", Description: "Maximum number of nodes to allow before failing"},
			},
			Returns: "Result[XmlNode, string] - Ok(XmlNode tree) or Err(message)",
			Examples: []Example{
				{Code: `_xml_parseWithLimit(xml, 100000)`, Description: "Parse XML, fail if tree exceeds 100K nodes"},
			},
			SeeAlso:   []string{"_xml_parse", "_xml_parseElements"},
			Since:     "v0.9.3",
			Stability: StabilityStable,
			Tags:      []string{"xml", "parsing", "safety", "limit"},
			Category:  "xml",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _xml_parseWithLimit: %v", err))
	}
}

func makeXmlParseWithLimitType() types.Type {
	T := types.NewBuilder()
	xmlNodeType := T.Con("XmlNode")
	return T.Func(T.String(), T.Int()).Returns(
		T.App("Result", xmlNodeType, T.String()),
	).Build()
}

func xmlParseWithLimitImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	strVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_xml_parseWithLimit: expected String, got %T", args[0])
	}
	limitVal, ok := args[1].(*eval.IntValue)
	if !ok {
		return nil, fmt.Errorf("_xml_parseWithLimit: expected Int for maxNodes, got %T", args[1])
	}

	input := strVal.Value
	if len(input) > xmlMaxInputSize {
		return xmlMakeErr(fmt.Sprintf("XML input too large: %d bytes (max %d)", len(input), xmlMaxInputSize)), nil
	}

	maxNodes := int(limitVal.Value)
	nodeCount := 0

	if res, ok := fastParseXml(input, true, maxNodes); ok {
		return res, nil
	}

	decoder := xml.NewDecoder(strings.NewReader(input))
	arena := newXmlParseArena()
	defer arena.release()
	children, err := parseXmlChildrenLimitedArena(decoder, 0, nil, &nodeCount, maxNodes, false, arena)
	if err != nil {
		return xmlMakeErr(fmt.Sprintf("XML parse error: %v", err)), nil
	}

	if len(children) == 0 {
		return xmlMakeErr("XML parse error: empty document"), nil
	}
	if len(children) == 1 {
		return xmlMakeOk(children[0]), nil
	}
	return xmlMakeOk(arena.makeElement("", nil, children)), nil
}

func parseXmlChildrenLimited(decoder *xml.Decoder, depth int, pm *prefixMap, nodeCount *int, maxNodes int, preserve bool) ([]eval.Value, error) {
	arena := newXmlParseArena()
	defer arena.release()
	return parseXmlChildrenLimitedArena(decoder, depth, pm, nodeCount, maxNodes, preserve, arena)
}

func parseXmlChildrenLimitedArena(decoder *xml.Decoder, depth int, pm *prefixMap, nodeCount *int, maxNodes int, preserve bool, arena *xmlParseArena) ([]eval.Value, error) {
	if depth > xmlMaxDepth {
		return nil, fmt.Errorf("maximum depth exceeded (%d)", xmlMaxDepth)
	}

	base := len(arena.scratch.childStack)
	for {
		tok, err := decoder.Token()
		if err == io.EOF {
			res := arena.copyValues(arena.scratch.childStack[base:])
			arena.scratch.childStack = arena.scratch.childStack[:base]
			return res, nil
		}
		if err != nil {
			arena.scratch.childStack = arena.scratch.childStack[:base]
			return nil, err
		}

		switch t := tok.(type) {
		case xml.StartElement:
			*nodeCount++
			if *nodeCount > maxNodes {
				arena.scratch.childStack = arena.scratch.childStack[:base]
				return nil, fmt.Errorf("node limit exceeded: %d nodes (max %d)", *nodeCount, maxNodes)
			}
			localPM := extractPrefixMap(t, pm)
			attrs := arena.buildAttrs(t, localPM)
			childNodes, err := parseXmlChildrenLimitedArena(decoder, depth+1, localPM, nodeCount, maxNodes, spaceMode(t, preserve), arena)
			if err != nil {
				arena.scratch.childStack = arena.scratch.childStack[:base]
				return nil, err
			}
			tagName := arena.resolveQName(t.Name, localPM)
			arena.scratch.childStack = append(arena.scratch.childStack, arena.makeElement(tagName, attrs, childNodes))

		case xml.EndElement:
			res := arena.copyValues(arena.scratch.childStack[base:])
			arena.scratch.childStack = arena.scratch.childStack[:base]
			return res, nil

		case xml.CharData:
			if preserve || !isAllWhitespace(t) {
				*nodeCount++
				if *nodeCount > maxNodes {
					arena.scratch.childStack = arena.scratch.childStack[:base]
					return nil, fmt.Errorf("node limit exceeded: %d nodes (max %d)", *nodeCount, maxNodes)
				}
				arena.scratch.childStack = append(arena.scratch.childStack, arena.makeText(string(t)))
			}

		case xml.Comment:
			*nodeCount++
			if *nodeCount > maxNodes {
				arena.scratch.childStack = arena.scratch.childStack[:base]
				return nil, fmt.Errorf("node limit exceeded: %d nodes (max %d)", *nodeCount, maxNodes)
			}
			arena.scratch.childStack = append(arena.scratch.childStack, arena.makeComment(string(t)))

		case xml.Directive:
		case xml.ProcInst:
		}
	}
}

// ============================================================================
// Shared XML infrastructure
// ============================================================================

type prefixMap struct {
	parent  *prefixMap
	entries map[string]string // prefix → URI
}

func (pm *prefixMap) lookupPrefix(uri string) (string, bool) {
	sawDefault := false
	for p := pm; p != nil; p = p.parent {
		if !sawDefault {
			if u, ok := p.entries[""]; ok {
				sawDefault = true
				if u == uri {
					return "", true
				}
			}
		}
		best := ""
		for prefix, u := range p.entries {
			if prefix != "" && u == uri {
				if best == "" || prefix < best {
					best = prefix
				}
			}
		}
		if best != "" {
			return best, true
		}
	}
	return "", false
}

func (pm *prefixMap) lookupURI(prefix string) string {
	for p := pm; p != nil; p = p.parent {
		if u, ok := p.entries[prefix]; ok {
			return u
		}
	}
	return ""
}

// extractPrefixMapFromValue extends parent with xmlns / xmlns:<prefix>
// declarations stored in an Element node's attribute list.
// Returns parent unchanged when no declarations are present.
func extractPrefixMapFromValue(tv *eval.TaggedValue, parent *prefixMap) *prefixMap {
	attrList, ok := tv.Fields[1].(*eval.ListValue)
	if !ok {
		return parent
	}
	var pm *prefixMap
	for _, attr := range attrList.Elements {
		rec, ok := attr.(*eval.RecordValue)
		if !ok {
			continue
		}
		nameVal, ok := rec.Fields["name"].(*eval.StringValue)
		if !ok {
			continue
		}
		name := nameVal.Value
		if name != "xmlns" && !strings.HasPrefix(name, "xmlns:") {
			continue
		}
		valVal, ok := rec.Fields["value"].(*eval.StringValue)
		if !ok {
			continue
		}
		if pm == nil {
			pm = &prefixMap{parent: parent, entries: make(map[string]string)}
		}
		if name == "xmlns" {
			pm.entries[""] = valVal.Value
		} else {
			pm.entries[strings.TrimPrefix(name, "xmlns:")] = valVal.Value
		}
	}
	if pm == nil {
		return parent
	}
	return pm
}

func resolveTagName(name xml.Name, pm *prefixMap) string {
	if name.Space == "" {
		return name.Local
	}
	// The "xml" prefix is bound by definition and must not be declared, so no
	// prefixMap can ever resolve it. Without this, xml:space / xml:lang / xml:id
	// all arrive as bare "space" / "lang" / "id" — indistinguishable from an
	// unprefixed attribute of the same name, and unreachable via getAttr.
	if name.Space == xmlNamespaceURI {
		return "xml:" + name.Local
	}
	if pm != nil {
		if prefix, ok := pm.lookupPrefix(name.Space); ok {
			if prefix == "" {
				return name.Local
			}
			return prefix + ":" + name.Local
		}
	}
	// Undeclared prefix: Go's encoding/xml leaves the raw prefix string in
	// name.Space when no xmlns declaration binds it. Keep it intact so
	// declared and undeclared prefixes behave consistently instead of
	// silently dropping the prefix (#2608).
	return name.Space + ":" + name.Local
}

// xmlTagQuery parses a tag query for findAll/findFirst/findAllTexts/findAllAttrs
// and streaming scanners (#2608):
//   - "{namespaceURI}localName" (Clark notation) matches by resolved URI + local name
//   - "prefix:localName" matches the exact qualified tag name (backward compatible)
//   - "localName" matches by local name regardless of prefix or namespace
type xmlTagQuery struct {
	raw       string
	uri       string
	local     string
	clark     bool
	hasPrefix bool
}

func parseXmlTagQuery(tagName string) xmlTagQuery {
	if strings.HasPrefix(tagName, "{") {
		if idx := strings.IndexByte(tagName, '}'); idx > 0 {
			return xmlTagQuery{
				raw:   tagName,
				uri:   tagName[1:idx],
				local: tagName[idx+1:],
				clark: true,
			}
		}
	}
	return xmlTagQuery{
		raw:       tagName,
		hasPrefix: strings.IndexByte(tagName, ':') >= 0,
	}
}

func (q xmlTagQuery) matches(tag string, pm *prefixMap) bool {
	if q.clark {
		prefix, local := splitXmlQName(tag)
		if local != q.local {
			return false
		}
		var elemURI string
		if prefix == "xml" {
			elemURI = xmlNamespaceURI
		} else if pm != nil {
			elemURI = pm.lookupURI(prefix)
		}
		return elemURI == q.uri
	}
	if q.hasPrefix {
		return tag == q.raw
	}
	return xmlLocalName(tag) == q.raw
}

func xmlLocalName(tag string) string {
	if i := strings.IndexByte(tag, ':'); i >= 0 {
		return tag[i+1:]
	}
	return tag
}

func splitXmlQName(tag string) (prefix, local string) {
	if i := strings.IndexByte(tag, ':'); i >= 0 {
		return tag[:i], tag[i+1:]
	}
	return "", tag
}

// spaceMode reports whether whitespace inside start's content is significant.
//
// xml:space (XML 1.0 §2.10) takes exactly "preserve" or "default" and is
// INHERITED by descendants until overridden, so the answer for an element is a
// function of its own attribute and its ancestors'. A value the spec does not
// define is not an override — it inherits, which is the lenient reading and
// matches parseLenient's contract for real-world documents.
func spaceMode(start xml.StartElement, inherited bool) bool {
	for _, a := range start.Attr {
		if a.Name.Local != "space" || a.Name.Space != xmlNamespaceURI {
			continue
		}
		switch a.Value {
		case "preserve":
			return true
		case "default":
			return false
		}
	}
	return inherited
}

func parseXmlChildren(decoder *xml.Decoder, depth int, pm *prefixMap, preserve bool) ([]eval.Value, error) {
	arena := newXmlParseArena()
	defer arena.release()
	return parseXmlChildrenArena(decoder, depth, pm, preserve, arena)
}

func parseXmlChildrenArena(decoder *xml.Decoder, depth int, pm *prefixMap, preserve bool, arena *xmlParseArena) ([]eval.Value, error) {
	if depth > xmlMaxDepth {
		return nil, fmt.Errorf("maximum depth exceeded (%d)", xmlMaxDepth)
	}

	base := len(arena.scratch.childStack)
	for {
		tok, err := decoder.Token()
		if err == io.EOF {
			res := arena.copyValues(arena.scratch.childStack[base:])
			arena.scratch.childStack = arena.scratch.childStack[:base]
			return res, nil
		}
		if err != nil {
			arena.scratch.childStack = arena.scratch.childStack[:base]
			return nil, err
		}

		switch t := tok.(type) {
		case xml.StartElement:
			localPM := extractPrefixMap(t, pm)
			attrs := arena.buildAttrs(t, localPM)
			childNodes, err := parseXmlChildrenArena(decoder, depth+1, localPM, spaceMode(t, preserve), arena)
			if err != nil {
				arena.scratch.childStack = arena.scratch.childStack[:base]
				return nil, err
			}
			tagName := arena.resolveQName(t.Name, localPM)
			arena.scratch.childStack = append(arena.scratch.childStack, arena.makeElement(tagName, attrs, childNodes))

		case xml.EndElement:
			res := arena.copyValues(arena.scratch.childStack[base:])
			arena.scratch.childStack = arena.scratch.childStack[:base]
			return res, nil

		case xml.CharData:
			if preserve || !isAllWhitespace(t) {
				arena.scratch.childStack = append(arena.scratch.childStack, arena.makeText(string(t)))
			}

		case xml.Comment:
			arena.scratch.childStack = append(arena.scratch.childStack, arena.makeComment(string(t)))

		case xml.Directive:
		case xml.ProcInst:
		}
	}
}

func isAllWhitespace(data []byte) bool {
	for _, b := range data {
		if b != ' ' && b != '\t' && b != '\n' && b != '\r' {
			return false
		}
	}
	return true
}
