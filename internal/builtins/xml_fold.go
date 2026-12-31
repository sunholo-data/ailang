package builtins

import (
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// M-STREAMING-ZIP-XML: XML fold builtin + streaming element scanner
//
// parseFold scans the XML token stream for matching elements and calls a
// handler for each one, threading an accumulator. Memory: O(largest element
// + accumulator) instead of O(all matched elements).
//
// scanElements is the shared walker under _xml_parseFold and _xml_parseFoldStep
// (pure, over a string) and _zip_xml_scanFold(Step) (effectful, over a ZIP stream).

func init() {
	registerXmlParseFold()
	registerXmlParseFoldStep()
}

// ============================================================================
// _xml_parseFold: Fold over matching XML elements without collecting into list
// ============================================================================

func registerXmlParseFold() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/xml",
		Name:    "_xml_parseFold",
		NumArgs: 4,
		IsPure:  true,
		Type:    makeXmlParseFoldType,
		Impl:    xmlParseFoldImpl,
		Metadata: &BuiltinMetadata{
			Description: "Fold over XML elements matching a tag without building a result list",
			LongDesc:    "Scans the XML token stream for elements matching the given tag. For each match, calls the handler function with the accumulator and the matched XmlNode, threading the accumulator through. Memory usage is O(largest matched element + accumulator) instead of O(all matched elements).",
			Params: []ParamDoc{
				{Name: "xml", Description: "XML string to parse"},
				{Name: "tagName", Description: "Tag name to match"},
				{Name: "init", Description: "Initial accumulator value"},
				{Name: "handler", Description: "Fold function: (acc, XmlNode) -> acc"},
			},
			Returns: "Result[a, string] - Ok(final accumulator) or Err(message)",
			Examples: []Example{
				{Code: `_xml_parseFold(xml, "si", [], \acc, node. append(acc, getText(node)))`, Description: "Fold shared strings into an array without holding all XmlNodes in memory"},
			},
			SeeAlso:   []string{"_xml_parseElements", "_xml_parse"},
			Since:     "v0.11.0",
			Stability: StabilityStable,
			Tags:      []string{"xml", "parsing", "streaming", "fold", "performance"},
			Category:  "xml",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _xml_parseFold: %v", err))
	}
}

// Type: forall a. (string, string, a, (a, XmlNode) -> a) -> Result[a, string]
func makeXmlParseFoldType() types.Type {
	T := types.NewBuilder()
	a := T.Var("a")
	xmlNodeType := T.Con("XmlNode")
	fn := T.Func(a, xmlNodeType).Returns(a).Build()
	return T.Func(T.String(), T.String(), a, fn).Returns(
		T.App("Result", a, T.String()),
	).Build()
}

func xmlParseFoldImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	strVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_xml_parseFold: expected String for xml, got %T", args[0])
	}
	tagVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_xml_parseFold: expected String for tagName, got %T", args[1])
	}
	acc := args[2]
	handler := args[3]

	if ctx == nil || ctx.FnCallerN == nil {
		return nil, fmt.Errorf("_xml_parseFold: FnCallerN not set (evaluator not wired)")
	}

	errMsg := ScanXMLElements(strVal.Value, tagVal.Value, func(node eval.Value) (bool, error) {
		next, err := ctx.FnCallerN(handler, []eval.Value{acc, node})
		if err != nil {
			return false, err
		}
		acc = next
		return false, nil
	})
	if errMsg != "" {
		return xmlMakeErr(errMsg), nil
	}

	return xmlMakeOk(acc), nil
}

// ============================================================================
// _xml_parseFoldStep: Bounded fold — handler returns FoldStep[a] = Continue(a) | Stop(a)
// ============================================================================

func registerXmlParseFoldStep() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/xml",
		Name:    "_xml_parseFoldStep",
		NumArgs: 4,
		IsPure:  true,
		Type:    makeXmlParseFoldStepType,
		Impl:    xmlParseFoldStepImpl,
		Metadata: &BuiltinMetadata{
			Description: "Fold over XML elements with early termination via FoldStep[a]",
			LongDesc:    "Like _xml_parseFold, but the handler returns FoldStep[a] = Continue(a) | Stop(a). Returning Stop(acc') ends the scan immediately without consuming the rest of the input — critical for extracting a bounded prefix of matches from a large XML stream.",
			Params: []ParamDoc{
				{Name: "xml", Description: "XML string to parse"},
				{Name: "tagName", Description: "Tag name to match"},
				{Name: "init", Description: "Initial accumulator value"},
				{Name: "handler", Description: "Fold function: (acc, XmlNode) -> FoldStep[acc]"},
			},
			Returns:   "Result[a, string] - Ok(final accumulator) or Err(message)",
			SeeAlso:   []string{"_xml_parseFold", "_zip_xml_scanFoldStep"},
			Since:     "v0.11.3",
			Stability: StabilityStable,
			Tags:      []string{"xml", "fold", "streaming", "bounded"},
			Category:  "xml",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _xml_parseFoldStep: %v", err))
	}
}

// Type: forall a. (string, string, a, (a, XmlNode) -> FoldStep[a]) -> Result[a, string]
func makeXmlParseFoldStepType() types.Type {
	T := types.NewBuilder()
	a := T.Var("a")
	xmlNodeType := T.Con("XmlNode")
	stepType := T.App("FoldStep", a)
	fn := T.Func(a, xmlNodeType).Returns(stepType).Build()
	return T.Func(T.String(), T.String(), a, fn).Returns(
		T.App("Result", a, T.String()),
	).Build()
}

func xmlParseFoldStepImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	strVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_xml_parseFoldStep: expected String for xml, got %T", args[0])
	}
	tagVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_xml_parseFoldStep: expected String for tagName, got %T", args[1])
	}
	acc := args[2]
	handler := args[3]

	if ctx == nil || ctx.FnCallerN == nil {
		return nil, fmt.Errorf("_xml_parseFoldStep: FnCallerN not set (evaluator not wired)")
	}

	errMsg := ScanXMLElements(strVal.Value, tagVal.Value, func(node eval.Value) (bool, error) {
		stepVal, err := ctx.FnCallerN(handler, []eval.Value{acc, node})
		if err != nil {
			return false, err
		}
		next, stop, err := foldStepResult(stepVal)
		if err != nil {
			return false, err
		}
		acc = next
		return stop, nil
	})
	if errMsg != "" {
		return xmlMakeErr(errMsg), nil
	}
	return xmlMakeOk(acc), nil
}

// foldStepResult takes a handler's FoldStep apart: the next accumulator and
// whether to stop.
func foldStepResult(stepVal eval.Value) (acc eval.Value, stop bool, err error) {
	tagged, ok := stepVal.(*eval.TaggedValue)
	if !ok || len(tagged.Fields) != 1 {
		return nil, false, fmt.Errorf("handler must return FoldStep[a] (Continue(acc)|Stop(acc)), got %T", stepVal)
	}
	switch tagged.CtorName {
	case "Stop":
		return tagged.Fields[0], true, nil
	case "Continue":
		return tagged.Fields[0], false, nil
	}
	return nil, false, UnknownFoldStepErr(tagged.CtorName)
}

// UnknownFoldStepErr is the error for a handler result that is neither
// Continue nor Stop. Shared with the VM.
func UnknownFoldStepErr(ctor string) error {
	return fmt.Errorf("handler returned unknown FoldStep constructor %q (expected Continue or Stop)", ctor)
}

// scanForElementsFoldStepInner is like scanForElementsFold, but the handler
// returns a FoldStep, and Stop(acc') ends the scan.
func scanForElementsFoldStepInner(decoder *xml.Decoder, tagName string, acc eval.Value, handler func(node eval.Value, acc eval.Value) (eval.Value, error)) (eval.Value, bool, error) {
	stopped, err := scanElements(decoder, parseXmlTagQuery(tagName), nil, func(node eval.Value) (bool, error) {
		stepVal, err := handler(node, acc)
		if err != nil {
			return false, err
		}
		next, stop, err := foldStepResult(stepVal)
		if err != nil {
			return false, err
		}
		acc = next
		return stop, nil
	})
	return acc, stopped, err
}

// ============================================================================
// scanForElementsFold: Shared streaming XML fold helper
// ============================================================================

// scanForElementsFold walks the XML token stream, calling handler for each
// element matching tagName with a threaded accumulator. This is the fold
// variant of scanForElements — O(largest element + accumulator) memory.
//
// Used by _zip_xml_scanFold (stream input); _xml_parseFold (string input) goes
// through ScanXMLElements.
func scanForElementsFold(decoder *xml.Decoder, tagName string, acc eval.Value, handler func(node eval.Value, acc eval.Value) (eval.Value, error)) (eval.Value, error) {
	_, err := scanElements(decoder, parseXmlTagQuery(tagName), nil, func(node eval.Value) (bool, error) {
		next, err := handler(node, acc)
		if err != nil {
			return false, err
		}
		acc = next
		return false, nil
	})
	return acc, err
}

// ScanXMLElements calls visit with each outermost element of input that matches
// tagName, in document order, until visit asks to stop. It holds one matched
// element at a time. errMsg is the Err text of _xml_parseFold and
// _xml_parseFoldStep, or "". Both engines run their folds through it.
func ScanXMLElements(input, tagName string, visit func(node eval.Value) (stop bool, err error)) (errMsg string) {
	if len(input) > xmlMaxInputSize {
		return fmt.Sprintf("XML input too large: %d bytes (max %d)", len(input), xmlMaxInputSize)
	}
	decoder := xml.NewDecoder(strings.NewReader(input))
	if _, err := scanElements(decoder, parseXmlTagQuery(tagName), nil, visit); err != nil {
		return "fold handler error: " + eval.ErrorText(err)
	}
	return ""
}

func scanElements(decoder *xml.Decoder, q xmlTagQuery, pm *prefixMap, visit func(node eval.Value) (stop bool, err error)) (stopped bool, err error) {
	var arena xmlScanArena
	defer arena.release()
	return scanElementsArena(decoder, q, pm, visit, &arena)
}

func scanElementsArena(decoder *xml.Decoder, q xmlTagQuery, pm *prefixMap, visit func(node eval.Value) (stop bool, err error), arena *xmlScanArena) (stopped bool, err error) {
	for {
		tok, err := decoder.Token()
		if err != nil {
			return false, nil // EOF, or malformed input outside a match: stop scanning
		}
		switch t := tok.(type) {
		case xml.StartElement:
			localPM := extractPrefixMap(t, pm)
			resolvedName := resolveTagName(t.Name, localPM)
			var stop bool
			if q.matches(resolvedName, localPM) {
				// Build the subtree of this matched element only.
				attrs := buildAttrs(t, localPM)
				childNodes, parseErr := parseXmlChildrenArena(decoder, 1, localPM, spaceMode(t, false), arena.get())
				if parseErr != nil {
					return false, parseErr
				}
				stop, err = visit(makeXmlElement(resolvedName, attrs, childNodes))
			} else {
				stop, err = scanElementsArena(decoder, q, localPM, visit, arena)
			}
			if stop || err != nil {
				return stop, err
			}
		case xml.EndElement:
			return false, nil // End of current element scope
		}
		// CharData, Comment, etc. — skip without allocation
	}
}
