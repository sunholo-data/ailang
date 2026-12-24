package vm

import (
	"fmt"
	"html"
	"strings"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// Native VM-side XML accessor, query, classification, and serialization
// builtins operating directly on bytecode.Value ADTs with zero conversion
// through eval.Value.
//
// XmlNode ADT tag ordering (std/xml.ail):
//   Element(tag, attrs, children) -> tag 0
//   Text(content)                 -> tag 1
//   Comment(content)              -> tag 2
//
// NodeKind ADT tag ordering (std/xml.ail):
//   KindElement -> tag 0
//   KindText    -> tag 1
//   KindComment -> tag 2

const (
	nodeKindTagElement = 0
	nodeKindTagText    = 1
	nodeKindTagComment = 2

	vmXmlMaxDepth     = 256
	vmXmlNamespaceURI = "http://www.w3.org/XML/1998/namespace"
)

// Immutable singleton return values for zero-allocation hot paths.
var (
	vmXmlKindElement = bytecode.NewADT(bytecode.NodeKindType, nodeKindTagElement)
	vmXmlKindText    = bytecode.NewADT(bytecode.NodeKindType, nodeKindTagText)
	vmXmlKindComment = bytecode.NewADT(bytecode.NodeKindType, nodeKindTagComment)
	vmXmlEmptyString = bytecode.NewString("")
	vmXmlEmptyList   = bytecode.NewList(nil)
	vmXmlOptionNone  = bytecode.NewADT(bytecode.OptionType, optionTagNone)
)

// ---------------------------------------------------------------------------
// Classification: __xml_nodeKind
// ---------------------------------------------------------------------------

func builtinXmlNodeKind(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_xml_nodeKind: expected 1 arg, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagADT {
		// Defensive default matching internal/builtins/xml_query.go:xmlNodeKindImpl.
		return vmXmlKindComment, nil
	}
	switch args[0].AsADT().Tag {
	case xmlNodeTagElement:
		return vmXmlKindElement, nil
	case xmlNodeTagText:
		return vmXmlKindText, nil
	default:
		return vmXmlKindComment, nil
	}
}

// ---------------------------------------------------------------------------
// Accessors: __xml_getTag, __xml_getChildren, __xml_getText, __xml_getAttr
// ---------------------------------------------------------------------------

func builtinXmlGetTag(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_xml_getTag: expected 1 arg, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagADT {
		return vmXmlEmptyString, nil
	}
	adt := args[0].AsADT()
	if adt.Tag != xmlNodeTagElement || len(adt.Fields) < 1 || adt.Fields[0].Tag != bytecode.TagString {
		return vmXmlEmptyString, nil
	}
	return adt.Fields[0], nil
}

func builtinXmlGetChildren(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_xml_getChildren: expected 1 arg, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagADT {
		return vmXmlEmptyList, nil
	}
	adt := args[0].AsADT()
	if adt.Tag != xmlNodeTagElement || len(adt.Fields) < 3 || adt.Fields[2].Tag != bytecode.TagList {
		return vmXmlEmptyList, nil
	}
	return adt.Fields[2], nil
}

func builtinXmlGetText(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_xml_getText: expected 1 arg, got %d", len(args))
	}
	node := args[0]
	if node.Tag != bytecode.TagADT {
		return vmXmlEmptyString, nil
	}
	adt := node.AsADT()
	switch adt.Tag {
	case xmlNodeTagText:
		if len(adt.Fields) >= 1 && adt.Fields[0].Tag == bytecode.TagString {
			return adt.Fields[0], nil
		}
		return vmXmlEmptyString, nil
	case xmlNodeTagElement:
		if adt.Ctor() == "CData" {
			if len(adt.Fields) >= 1 && adt.Fields[0].Tag == bytecode.TagString {
				return adt.Fields[0], nil
			}
			return vmXmlEmptyString, nil
		}
		if len(adt.Fields) < 3 || adt.Fields[2].Tag != bytecode.TagList {
			return vmXmlEmptyString, nil
		}
		children := adt.Fields[2].AsList()
		if len(children) == 0 {
			return vmXmlEmptyString, nil
		}
		// Zero-alloc fast path for single Text child (the common <w:t>...</w:t> case).
		if len(children) == 1 && children[0].Tag == bytecode.TagADT {
			cadt := children[0].AsADT()
			if (cadt.Tag == xmlNodeTagText || cadt.Ctor() == "CData") &&
				len(cadt.Fields) >= 1 && cadt.Fields[0].Tag == bytecode.TagString {
				return cadt.Fields[0], nil
			}
		}
		var buf strings.Builder
		for _, child := range children {
			collectVMXmlText(child, &buf)
		}
		return bytecode.NewString(buf.String()), nil
	default:
		if adt.Ctor() == "CData" && len(adt.Fields) >= 1 && adt.Fields[0].Tag == bytecode.TagString {
			return adt.Fields[0], nil
		}
		return vmXmlEmptyString, nil
	}
}

func collectVMXmlText(node bytecode.Value, buf *strings.Builder) {
	if node.Tag != bytecode.TagADT {
		return
	}
	adt := node.AsADT()
	if adt.Ctor() == "CData" || adt.Tag == xmlNodeTagText {
		if len(adt.Fields) >= 1 && adt.Fields[0].Tag == bytecode.TagString {
			buf.WriteString(adt.Fields[0].AsString())
		}
		return
	}
	if adt.Tag == xmlNodeTagElement && len(adt.Fields) >= 3 && adt.Fields[2].Tag == bytecode.TagList {
		for _, child := range adt.Fields[2].AsList() {
			collectVMXmlText(child, buf)
		}
	}
}

func vmXmlAttrNameValue(attr bytecode.Value) (name, value string, ok bool) {
	if attr.Tag != bytecode.TagRecord {
		return "", "", false
	}
	fields := attr.AsRecord()
	// Fast path: bytecode.NewRecord keeps fields sorted alphabetically ("name", "value").
	if len(fields) == 2 && fields[0].Name == "name" && fields[1].Name == "value" {
		if fields[0].Value.Tag == bytecode.TagString && fields[1].Value.Tag == bytecode.TagString {
			return fields[0].Value.AsString(), fields[1].Value.AsString(), true
		}
		return "", "", false
	}
	var gotName, gotVal bool
	for _, f := range fields {
		switch f.Name {
		case "name":
			if f.Value.Tag != bytecode.TagString {
				return "", "", false
			}
			name = f.Value.AsString()
			gotName = true
		case "value":
			if f.Value.Tag != bytecode.TagString {
				return "", "", false
			}
			value = f.Value.AsString()
			gotVal = true
		}
	}
	return name, value, gotName && gotVal
}

func builtinXmlGetAttr(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 {
		return bytecode.Value{}, fmt.Errorf("_xml_getAttr: expected 2 args, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagADT {
		return vmXmlOptionNone, nil
	}
	if args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_xml_getAttr: arg 1 must be string")
	}
	adt := args[0].AsADT()
	if adt.Tag != xmlNodeTagElement || len(adt.Fields) < 2 || adt.Fields[1].Tag != bytecode.TagList {
		return vmXmlOptionNone, nil
	}
	target := args[1].AsString()
	for _, attr := range adt.Fields[1].AsList() {
		name, val, ok := vmXmlAttrNameValue(attr)
		if !ok || name != target {
			continue
		}
		return bytecode.NewADT(bytecode.OptionType, optionTagSome, bytecode.NewString(val)), nil
	}
	return vmXmlOptionNone, nil
}

// ---------------------------------------------------------------------------
// Namespace-aware tag matching (#2608 parity with internal/builtins/xml.go)
// ---------------------------------------------------------------------------

type vmPrefixMap struct {
	parent  *vmPrefixMap
	entries map[string]string
}

func (pm *vmPrefixMap) lookupURI(prefix string) string {
	for p := pm; p != nil; p = p.parent {
		if u, ok := p.entries[prefix]; ok {
			return u
		}
	}
	return ""
}

func extractVMPrefixMap(adt *bytecode.ADTObj, parent *vmPrefixMap) *vmPrefixMap {
	if len(adt.Fields) < 2 || adt.Fields[1].Tag != bytecode.TagList {
		return parent
	}
	var pm *vmPrefixMap
	for _, attr := range adt.Fields[1].AsList() {
		name, val, ok := vmXmlAttrNameValue(attr)
		if !ok {
			continue
		}
		if name != "xmlns" && !strings.HasPrefix(name, "xmlns:") {
			continue
		}
		if pm == nil {
			pm = &vmPrefixMap{parent: parent, entries: make(map[string]string)}
		}
		if name == "xmlns" {
			pm.entries[""] = val
		} else {
			pm.entries[strings.TrimPrefix(name, "xmlns:")] = val
		}
	}
	if pm == nil {
		return parent
	}
	return pm
}

type vmXmlTagQuery struct {
	raw       string
	uri       string
	local     string
	clark     bool
	hasPrefix bool
}

func parseVMXmlTagQuery(tagName string) vmXmlTagQuery {
	if strings.HasPrefix(tagName, "{") {
		if idx := strings.IndexByte(tagName, '}'); idx > 0 {
			return vmXmlTagQuery{
				raw:   tagName,
				uri:   tagName[1:idx],
				local: tagName[idx+1:],
				clark: true,
			}
		}
	}
	return vmXmlTagQuery{
		raw:       tagName,
		hasPrefix: strings.IndexByte(tagName, ':') >= 0,
	}
}

func (q vmXmlTagQuery) matches(tag string, pm *vmPrefixMap) bool {
	if q.clark {
		prefix, local := splitVMXmlQName(tag)
		if local != q.local {
			return false
		}
		var elemURI string
		if prefix == "xml" {
			elemURI = vmXmlNamespaceURI
		} else if pm != nil {
			elemURI = pm.lookupURI(prefix)
		}
		return elemURI == q.uri
	}
	if q.hasPrefix {
		return tag == q.raw
	}
	return vmXmlLocalName(tag) == q.raw
}

func vmXmlLocalName(tag string) string {
	if i := strings.IndexByte(tag, ':'); i >= 0 {
		return tag[i+1:]
	}
	return tag
}

func splitVMXmlQName(tag string) (prefix, local string) {
	if i := strings.IndexByte(tag, ':'); i >= 0 {
		return tag[:i], tag[i+1:]
	}
	return "", tag
}

// ---------------------------------------------------------------------------
// Queries: __xml_findAll, __xml_findFirst, __xml_findAllTexts, __xml_findAllAttrs
// ---------------------------------------------------------------------------

func builtinXmlFindAll(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 {
		return bytecode.Value{}, fmt.Errorf("_xml_findAll: expected 2 args, got %d", len(args))
	}
	if args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_xml_findAll: arg 1 must be string")
	}
	var results []bytecode.Value
	findAllVMRecursive(args[0], parseVMXmlTagQuery(args[1].AsString()), nil, &results)
	if len(results) == 0 {
		return vmXmlEmptyList, nil
	}
	return bytecode.NewList(results), nil
}

func findAllVMRecursive(node bytecode.Value, q vmXmlTagQuery, pm *vmPrefixMap, results *[]bytecode.Value) {
	if node.Tag != bytecode.TagADT {
		return
	}
	adt := node.AsADT()
	if adt.Tag != xmlNodeTagElement || len(adt.Fields) < 3 {
		return
	}
	localPM := pm
	if q.clark {
		localPM = extractVMPrefixMap(adt, pm)
	}
	if adt.Fields[0].Tag == bytecode.TagString && q.matches(adt.Fields[0].AsString(), localPM) {
		*results = append(*results, node)
	}
	if adt.Fields[2].Tag == bytecode.TagList {
		for _, child := range adt.Fields[2].AsList() {
			findAllVMRecursive(child, q, localPM, results)
		}
	}
}

func builtinXmlFindFirst(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 {
		return bytecode.Value{}, fmt.Errorf("_xml_findFirst: expected 2 args, got %d", len(args))
	}
	if args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_xml_findFirst: arg 1 must be string")
	}
	found, ok := findFirstVMRecursive(args[0], parseVMXmlTagQuery(args[1].AsString()), nil)
	if !ok {
		return vmXmlOptionNone, nil
	}
	return bytecode.NewADT(bytecode.OptionType, optionTagSome, found), nil
}

func findFirstVMRecursive(node bytecode.Value, q vmXmlTagQuery, pm *vmPrefixMap) (bytecode.Value, bool) {
	if node.Tag != bytecode.TagADT {
		return bytecode.Value{}, false
	}
	adt := node.AsADT()
	if adt.Tag != xmlNodeTagElement || len(adt.Fields) < 3 {
		return bytecode.Value{}, false
	}
	localPM := pm
	if q.clark {
		localPM = extractVMPrefixMap(adt, pm)
	}
	if adt.Fields[0].Tag == bytecode.TagString && q.matches(adt.Fields[0].AsString(), localPM) {
		return node, true
	}
	if adt.Fields[2].Tag == bytecode.TagList {
		for _, child := range adt.Fields[2].AsList() {
			if found, ok := findFirstVMRecursive(child, q, localPM); ok {
				return found, true
			}
		}
	}
	return bytecode.Value{}, false
}

func builtinXmlFindAllTexts(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 {
		return bytecode.Value{}, fmt.Errorf("_xml_findAllTexts: expected 2 args, got %d", len(args))
	}
	if args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_xml_findAllTexts: arg 1 must be string")
	}
	var results []bytecode.Value
	findAllTextsVMRecursive(args[0], parseVMXmlTagQuery(args[1].AsString()), nil, &results)
	if len(results) == 0 {
		return vmXmlEmptyList, nil
	}
	return bytecode.NewList(results), nil
}

func findAllTextsVMRecursive(node bytecode.Value, q vmXmlTagQuery, pm *vmPrefixMap, results *[]bytecode.Value) {
	if node.Tag != bytecode.TagADT {
		return
	}
	adt := node.AsADT()
	if adt.Tag != xmlNodeTagElement || len(adt.Fields) < 3 {
		return
	}
	localPM := pm
	if q.clark {
		localPM = extractVMPrefixMap(adt, pm)
	}
	if adt.Fields[0].Tag == bytecode.TagString && q.matches(adt.Fields[0].AsString(), localPM) {
		var buf strings.Builder
		collectVMXmlText(node, &buf)
		*results = append(*results, bytecode.NewString(buf.String()))
	}
	if adt.Fields[2].Tag == bytecode.TagList {
		for _, child := range adt.Fields[2].AsList() {
			findAllTextsVMRecursive(child, q, localPM, results)
		}
	}
}

func builtinXmlFindAllAttrs(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 3 {
		return bytecode.Value{}, fmt.Errorf("_xml_findAllAttrs: expected 3 args, got %d", len(args))
	}
	if args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_xml_findAllAttrs: arg 1 must be string")
	}
	if args[2].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("_xml_findAllAttrs: arg 2 must be string")
	}
	var results []bytecode.Value
	findAllAttrsVMRecursive(args[0], parseVMXmlTagQuery(args[1].AsString()), nil, args[2].AsString(), &results)
	if len(results) == 0 {
		return vmXmlEmptyList, nil
	}
	return bytecode.NewList(results), nil
}

func findAllAttrsVMRecursive(node bytecode.Value, q vmXmlTagQuery, pm *vmPrefixMap, attrName string, results *[]bytecode.Value) {
	if node.Tag != bytecode.TagADT {
		return
	}
	adt := node.AsADT()
	if adt.Tag != xmlNodeTagElement || len(adt.Fields) < 3 {
		return
	}
	localPM := pm
	if q.clark {
		localPM = extractVMPrefixMap(adt, pm)
	}
	if adt.Fields[0].Tag == bytecode.TagString && q.matches(adt.Fields[0].AsString(), localPM) {
		if adt.Fields[1].Tag == bytecode.TagList {
			for _, attr := range adt.Fields[1].AsList() {
				name, val, ok := vmXmlAttrNameValue(attr)
				if !ok || name != attrName {
					continue
				}
				*results = append(*results, bytecode.NewString(val))
			}
		}
	}
	if adt.Fields[2].Tag == bytecode.TagList {
		for _, child := range adt.Fields[2].AsList() {
			findAllAttrsVMRecursive(child, q, localPM, attrName, results)
		}
	}
}

// ---------------------------------------------------------------------------
// Serialization: __xml_serialize, __xml_serializeWithDecl
// ---------------------------------------------------------------------------

func builtinXmlSerialize(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_xml_serialize: expected 1 arg, got %d", len(args))
	}
	var buf strings.Builder
	if err := serializeVMXmlNode(args[0], &buf, 0); err != nil {
		return bytecode.Value{}, err
	}
	return bytecode.NewString(buf.String()), nil
}

func builtinXmlSerializeWithDecl(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_xml_serializeWithDecl: expected 1 arg, got %d", len(args))
	}
	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	if err := serializeVMXmlNode(args[0], &buf, 0); err != nil {
		return bytecode.Value{}, err
	}
	return bytecode.NewString(buf.String()), nil
}

func serializeVMXmlNode(node bytecode.Value, buf *strings.Builder, depth int) error {
	if depth > vmXmlMaxDepth {
		return fmt.Errorf("serialize: maximum nesting depth exceeded (%d)", vmXmlMaxDepth)
	}
	if node.Tag != bytecode.TagADT {
		return fmt.Errorf("serialize: expected XmlNode, got %s", node.Tag)
	}
	adt := node.AsADT()
	if adt.Ctor() == "CData" {
		if len(adt.Fields) < 1 {
			return fmt.Errorf("serialize: CData requires 1 field")
		}
		if adt.Fields[0].Tag != bytecode.TagString {
			return fmt.Errorf("serialize: CData content must be string, got %s", adt.Fields[0].Tag)
		}
		buf.WriteString("<![CDATA[")
		buf.WriteString(adt.Fields[0].AsString())
		buf.WriteString("]]>")
		return nil
	}
	switch adt.Tag {
	case xmlNodeTagElement:
		if len(adt.Fields) < 3 {
			return fmt.Errorf("serialize: Element requires 3 fields, got %d", len(adt.Fields))
		}
		if adt.Fields[0].Tag != bytecode.TagString {
			return fmt.Errorf("serialize: Element tag must be string, got %s", adt.Fields[0].Tag)
		}
		if adt.Fields[1].Tag != bytecode.TagList {
			return fmt.Errorf("serialize: Element attrs must be list, got %s", adt.Fields[1].Tag)
		}
		if adt.Fields[2].Tag != bytecode.TagList {
			return fmt.Errorf("serialize: Element children must be list, got %s", adt.Fields[2].Tag)
		}
		tag := adt.Fields[0].AsString()
		escapedTag := html.EscapeString(tag)
		buf.WriteByte('<')
		buf.WriteString(escapedTag)
		for _, attr := range adt.Fields[1].AsList() {
			if attr.Tag != bytecode.TagRecord {
				return fmt.Errorf("serialize: attribute must be record, got %s", attr.Tag)
			}
			name, val, ok := vmXmlAttrNameValue(attr)
			if !ok {
				continue
			}
			buf.WriteByte(' ')
			buf.WriteString(html.EscapeString(name))
			buf.WriteString(`="`)
			buf.WriteString(html.EscapeString(val))
			buf.WriteByte('"')
		}
		children := adt.Fields[2].AsList()
		if len(children) == 0 {
			buf.WriteString("/>")
			return nil
		}
		buf.WriteByte('>')
		for _, child := range children {
			if err := serializeVMXmlNode(child, buf, depth+1); err != nil {
				return err
			}
		}
		buf.WriteString("</")
		buf.WriteString(escapedTag)
		buf.WriteByte('>')
		return nil

	case xmlNodeTagText:
		if len(adt.Fields) < 1 {
			return fmt.Errorf("serialize: Text requires 1 field")
		}
		if adt.Fields[0].Tag != bytecode.TagString {
			return fmt.Errorf("serialize: Text content must be string, got %s", adt.Fields[0].Tag)
		}
		buf.WriteString(html.EscapeString(adt.Fields[0].AsString()))
		return nil

	case xmlNodeTagComment:
		if len(adt.Fields) < 1 {
			return fmt.Errorf("serialize: Comment requires 1 field")
		}
		if adt.Fields[0].Tag != bytecode.TagString {
			return fmt.Errorf("serialize: Comment content must be string, got %s", adt.Fields[0].Tag)
		}
		buf.WriteString("<!--")
		buf.WriteString(adt.Fields[0].AsString())
		buf.WriteString("-->")
		return nil

	default:
		return fmt.Errorf("serialize: unknown XmlNode tag %d", adt.Tag)
	}
}
