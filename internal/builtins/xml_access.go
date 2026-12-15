package builtins

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// XML accessor builtins (getText, getAttr, getChildren, getTag), split from
// xml.go to keep it under the 800-line file-size gate. Registration is still
// driven by xml.go's init().

// ============================================================================
// Accessor builtins: getText, getAttr, getChildren, getTag
// ============================================================================

func registerXmlGetText() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/xml",
		Name:    "_xml_getText",
		NumArgs: 1,
		IsPure:  true,
		Type:    makeXmlNodeToStringType,
		Impl:    xmlGetTextImpl,
		Metadata: &BuiltinMetadata{
			Description: "Get concatenated text content of a node and all descendants",
			LongDesc:    "Recursively collects all Text and CData content from the node and its descendants, concatenating them in document order.",
			Params: []ParamDoc{
				{Name: "node", Description: "XmlNode to extract text from"},
			},
			Returns:   "string - concatenated text content",
			Examples:  []Example{{Code: `_xml_getText(Element("p", [], [Text("hello "), Element("b", [], [Text("world")])]))`, Description: `Returns "hello world"`}},
			SeeAlso:   []string{"_xml_getTag", "_xml_getAttr"},
			Since:     "v0.7.3",
			Stability: StabilityStable,
			Tags:      []string{"xml", "query", "text"},
			Category:  "xml",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _xml_getText: %v", err))
	}
}

func makeXmlNodeToStringType() types.Type {
	T := types.NewBuilder()
	xmlNodeType := T.Con("XmlNode")
	return T.Func(xmlNodeType).Returns(T.String()).Build()
}

func xmlGetTextImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	var buf strings.Builder
	collectText(args[0], &buf)
	return &eval.StringValue{Value: buf.String()}, nil
}

func collectText(node eval.Value, buf *strings.Builder) {
	tv, ok := node.(*eval.TaggedValue)
	if !ok {
		return
	}
	switch tv.CtorName {
	case "Text", "CData":
		if sv, ok := tv.Fields[0].(*eval.StringValue); ok {
			buf.WriteString(sv.Value)
		}
	case "Element":
		if lv, ok := tv.Fields[2].(*eval.ListValue); ok {
			for _, child := range lv.Elements {
				collectText(child, buf)
			}
		}
	}
}

func registerXmlGetAttr() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/xml",
		Name:    "_xml_getAttr",
		NumArgs: 2,
		IsPure:  true,
		Type:    makeXmlGetAttrType,
		Impl:    xmlGetAttrImpl,
		Metadata: &BuiltinMetadata{
			Description: "Get an attribute value by name from an Element node",
			LongDesc:    "Looks up an attribute by name in the Element's attribute list. Returns Some(value) if found, None otherwise.",
			Params: []ParamDoc{
				{Name: "node", Description: "XmlNode to look up attribute on"},
				{Name: "attrName", Description: "Attribute name to find"},
			},
			Returns:   "Option[string] - Some(value) or None",
			Examples:  []Example{{Code: `_xml_getAttr(element, "class")`, Description: `Returns Some("main") if attribute exists`}},
			SeeAlso:   []string{"_xml_getText", "_xml_getTag"},
			Since:     "v0.7.3",
			Stability: StabilityStable,
			Tags:      []string{"xml", "query", "attribute"},
			Category:  "xml",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _xml_getAttr: %v", err))
	}
}

func makeXmlGetAttrType() types.Type {
	T := types.NewBuilder()
	xmlNodeType := T.Con("XmlNode")
	return T.Func(xmlNodeType, T.String()).Returns(T.App("Option", T.String())).Build()
}

func xmlGetAttrImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	tv, ok := args[0].(*eval.TaggedValue)
	if !ok || tv.CtorName != "Element" {
		return xmlMakeNone(), nil
	}
	attrName, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_xml_getAttr: expected String for attrName, got %T", args[1])
	}
	attrList, ok := tv.Fields[1].(*eval.ListValue)
	if !ok {
		return xmlMakeNone(), nil
	}
	for _, attr := range attrList.Elements {
		rec, ok := attr.(*eval.RecordValue)
		if !ok {
			continue
		}
		nameVal, ok := rec.Fields["name"].(*eval.StringValue)
		if !ok {
			continue
		}
		if nameVal.Value == attrName.Value {
			valVal, ok := rec.Fields["value"].(*eval.StringValue)
			if !ok {
				continue
			}
			return xmlMakeSome(&eval.StringValue{Value: valVal.Value}), nil
		}
	}
	return xmlMakeNone(), nil
}

func registerXmlGetChildren() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/xml",
		Name:    "_xml_getChildren",
		NumArgs: 1,
		IsPure:  true,
		Type:    makeXmlNodeToListType,
		Impl:    xmlGetChildrenImpl,
		Metadata: &BuiltinMetadata{
			Description: "Get direct child nodes of an Element",
			LongDesc:    "Returns the list of direct child nodes of an Element. Non-Element nodes return an empty list.",
			Params: []ParamDoc{
				{Name: "node", Description: "XmlNode to get children from"},
			},
			Returns:   "[XmlNode] - list of direct child nodes",
			Examples:  []Example{{Code: `_xml_getChildren(root)`, Description: "Returns direct children of root element"}},
			SeeAlso:   []string{"_xml_findAll", "_xml_getTag"},
			Since:     "v0.7.3",
			Stability: StabilityStable,
			Tags:      []string{"xml", "query", "children"},
			Category:  "xml",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _xml_getChildren: %v", err))
	}
}

func makeXmlNodeToListType() types.Type {
	T := types.NewBuilder()
	xmlNodeType := T.Con("XmlNode")
	return T.Func(xmlNodeType).Returns(T.List(xmlNodeType)).Build()
}

func xmlGetChildrenImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	tv, ok := args[0].(*eval.TaggedValue)
	if !ok || tv.CtorName != "Element" {
		return &eval.ListValue{Elements: []eval.Value{}}, nil
	}
	if lv, ok := tv.Fields[2].(*eval.ListValue); ok {
		return lv, nil
	}
	return &eval.ListValue{Elements: []eval.Value{}}, nil
}

func registerXmlGetTag() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/xml",
		Name:    "_xml_getTag",
		NumArgs: 1,
		IsPure:  true,
		Type:    makeXmlNodeToStringType,
		Impl:    xmlGetTagImpl,
		Metadata: &BuiltinMetadata{
			Description: "Get the tag name of an Element node",
			LongDesc:    "Returns the tag name of an Element node. For non-Element nodes (Text, CData, Comment), returns an empty string.",
			Params: []ParamDoc{
				{Name: "node", Description: "XmlNode to get tag name from"},
			},
			Returns:   "string - tag name or empty string",
			Examples:  []Example{{Code: `_xml_getTag(Element("div", [], []))`, Description: `Returns "div"`}},
			SeeAlso:   []string{"_xml_getText", "_xml_getAttr"},
			Since:     "v0.7.3",
			Stability: StabilityStable,
			Tags:      []string{"xml", "query", "tag"},
			Category:  "xml",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _xml_getTag: %v", err))
	}
}

func xmlGetTagImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	tv, ok := args[0].(*eval.TaggedValue)
	if !ok || tv.CtorName != "Element" {
		return &eval.StringValue{Value: ""}, nil
	}
	if sv, ok := tv.Fields[0].(*eval.StringValue); ok {
		return sv, nil
	}
	return &eval.StringValue{Value: ""}, nil
}
