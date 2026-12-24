package builtins

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// M-STREAMING-ZIP-XML: Combined ZIP entry + XML fold builtin
//
// Pipes a ZIP entry's decompressed stream directly into an XML decoder,
// folding over matching elements via callback. The decompressed XML is
// never materialized as a contiguous string in memory.
//
// Memory: O(largest matched element + accumulator) instead of O(entire entry)

func init() {
	registerZipXmlScanFold()
	registerZipXmlScanFoldStep()
}

// ============================================================================
// _zip_xml_scanFoldStep: Streaming ZIP+XML fold with early termination
// ============================================================================

func registerZipXmlScanFoldStep() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_xml_scanFoldStep",
		NumArgs: 5,
		IsPure:  false,
		Effect:  "FS",
		Type:    makeZipXmlScanFoldStepType,
		Impl:    zipXmlScanFoldStepImpl,
		Metadata: &BuiltinMetadata{
			Description: "Streaming ZIP+XML fold with bounded prefix (handler returns FoldStep[a])",
			LongDesc:    "Like _zip_xml_scanFold, but the handler returns FoldStep[a] = Continue(a) | Stop(a). Returning Stop(acc') closes the stream and halts without reading the rest of the entry — essential for extracting a small prefix from a large XLSX sheet.",
			Params: []ParamDoc{
				{Name: "zipPath", Description: "Path to the ZIP archive"},
				{Name: "entryName", Description: "Name of the XML entry within the archive"},
				{Name: "tagName", Description: "XML tag name to match"},
				{Name: "init", Description: "Initial accumulator value"},
				{Name: "handler", Description: "Fold function: (acc, XmlNode) -> FoldStep[acc]"},
			},
			Returns:   "Result[a, string] - Ok(final accumulator) or Err(message)",
			SeeAlso:   []string{"_zip_xml_scanFold", "_xml_parseFoldStep"},
			Since:     "v0.11.3",
			Stability: StabilityStable,
			Tags:      []string{"zip", "xml", "fold", "streaming", "bounded"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_xml_scanFoldStep: %v", err))
	}
}

func makeZipXmlScanFoldStepType() types.Type {
	T := types.NewBuilder()
	a := T.Var("a")
	xmlNodeType := T.Con("XmlNode")
	stepType := T.App("FoldStep", a)
	fn := T.Func(a, xmlNodeType).Returns(stepType).Build()
	return T.Func(T.String(), T.String(), T.String(), a, fn).Returns(
		T.App("Result", a, T.String()),
	).Effects("FS")
}

func zipXmlScanFoldStepImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	pathVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_xml_scanFoldStep: expected String for zipPath, got %T", args[0])
	}
	entryVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_xml_scanFoldStep: expected String for entryName, got %T", args[1])
	}
	tagVal, ok := args[2].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_xml_scanFoldStep: expected String for tagName, got %T", args[2])
	}
	acc := args[3]
	handler := args[4]

	if ctx == nil || ctx.FnCallerN == nil {
		return nil, fmt.Errorf("_zip_xml_scanFoldStep: FnCallerN not set (evaluator not wired)")
	}

	entryName := entryVal.Value
	if strings.Contains(entryName, "..") {
		return zipMakeErr(fmt.Sprintf("path traversal rejected: %s", entryName)), nil
	}

	archive, closeZip, err := openZipReader(ctx, pathVal.Value)
	if err != nil {
		return zipMakeErr(fmt.Sprintf("cannot open ZIP: %v", err)), nil
	}
	defer closeZip()

	return scanZipEntryFoldStep(ctx, archive, entryName, tagVal.Value, acc, handler), nil
}

// scanZipEntryFoldStep streams an entry from an open *zip.Reader into the
// bounded XML fold engine, shared by the FS and in-memory builtins.
func scanZipEntryFoldStep(ctx *effects.EffContext, archive *zip.Reader, entryName, tagName string, acc, handler eval.Value) eval.Value {
	entry, err := findZipEntry(archive, entryName)
	if err != nil {
		return zipMakeErr(err.Error())
	}

	rc, err := entry.Open()
	if err != nil {
		return zipMakeErr(fmt.Sprintf("cannot read entry: %v", err))
	}
	defer rc.Close()

	decoder := xml.NewDecoder(rc)

	finalAcc, _, foldErr := scanForElementsFoldStepInner(decoder, tagName, acc, func(node eval.Value, currentAcc eval.Value) (eval.Value, error) {
		return ctx.FnCallerN(handler, []eval.Value{currentAcc, node})
	})
	if foldErr != nil {
		return zipMakeErr("fold handler error: " + eval.ErrorText(foldErr))
	}
	return zipMakeOk(finalAcc)
}

// ============================================================================
// _zip_xml_scanFold: Streaming ZIP+XML fold
// (zipPath, entryName, tag, init, handler) -> Result[a, string] ! {FS}
// ============================================================================

func registerZipXmlScanFold() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_xml_scanFold",
		NumArgs: 5,
		IsPure:  false,
		Effect:  "FS",
		Type:    makeZipXmlScanFoldType,
		Impl:    zipXmlScanFoldImpl,
		Metadata: &BuiltinMetadata{
			Description: "Stream a ZIP entry through XML parser, folding over matching elements",
			LongDesc:    "Opens a ZIP entry as a decompressed stream, pipes it directly into an XML decoder, and folds over elements matching the given tag. The decompressed XML is never held entirely in memory — only the current element and accumulator exist at any time. Memory usage is O(largest element + accumulator) instead of O(entire decompressed entry).",
			Params: []ParamDoc{
				{Name: "zipPath", Description: "Path to the ZIP archive"},
				{Name: "entryName", Description: "Name of the XML entry within the archive"},
				{Name: "tagName", Description: "XML tag name to match"},
				{Name: "init", Description: "Initial accumulator value"},
				{Name: "handler", Description: "Fold function: (acc, XmlNode) -> acc"},
			},
			Returns: "Result[a, string] - Ok(final accumulator) or Err(message)",
			Examples: []Example{
				{Code: `_zip_xml_scanFold("doc.xlsx", "xl/sharedStrings.xml", "si", [], \acc, node. acc ++ [getText(node)])`, Description: "Extract shared strings from XLSX without OOM"},
			},
			SeeAlso:   []string{"_xml_parseFold", "_zip_readEntry", "_xml_parseElements"},
			Since:     "v0.11.0",
			Stability: StabilityStable,
			Tags:      []string{"zip", "xml", "streaming", "fold", "performance"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_xml_scanFold: %v", err))
	}
}

// Type: forall a. (string, string, string, a, (a, XmlNode) -> a) -> Result[a, string] ! {FS}
func makeZipXmlScanFoldType() types.Type {
	T := types.NewBuilder()
	a := T.Var("a")
	xmlNodeType := T.Con("XmlNode")
	fn := T.Func(a, xmlNodeType).Returns(a).Build()
	return T.Func(T.String(), T.String(), T.String(), a, fn).Returns(
		T.App("Result", a, T.String()),
	).Effects("FS")
}

func zipXmlScanFoldImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	pathVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_xml_scanFold: expected String for zipPath, got %T", args[0])
	}
	entryVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_xml_scanFold: expected String for entryName, got %T", args[1])
	}
	tagVal, ok := args[2].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_xml_scanFold: expected String for tagName, got %T", args[2])
	}
	acc := args[3]
	handler := args[4]

	if ctx == nil || ctx.FnCallerN == nil {
		return nil, fmt.Errorf("_zip_xml_scanFold: FnCallerN not set (evaluator not wired)")
	}

	entryName := entryVal.Value
	if strings.Contains(entryName, "..") {
		return zipMakeErr(fmt.Sprintf("path traversal rejected: %s", entryName)), nil
	}

	// 1. Open ZIP archive (through the sandbox root when one is set)
	archive, closeZip, err := openZipReader(ctx, pathVal.Value)
	if err != nil {
		return zipMakeErr(fmt.Sprintf("cannot open ZIP: %v", err)), nil
	}
	defer closeZip()

	return scanZipEntryFold(ctx, archive, entryName, tagVal.Value, acc, handler), nil
}

// scanZipEntryFold streams an entry from an open *zip.Reader into the XML fold
// engine, shared by the FS and in-memory builtins.
func scanZipEntryFold(ctx *effects.EffContext, archive *zip.Reader, entryName, tagName string, acc, handler eval.Value) eval.Value {
	entry, err := findZipEntry(archive, entryName)
	if err != nil {
		return zipMakeErr(err.Error())
	}

	// Open decompressed stream (NOT io.ReadAll!)
	rc, err := entry.Open()
	if err != nil {
		return zipMakeErr(fmt.Sprintf("cannot read entry: %v", err))
	}
	defer rc.Close()

	// Pipe stream directly into XML decoder
	decoder := xml.NewDecoder(rc)

	// Fold over matching elements using shared scanForElementsFold
	var foldErr error
	acc, foldErr = scanForElementsFold(decoder, tagName, acc, func(node eval.Value, currentAcc eval.Value) (eval.Value, error) {
		return ctx.FnCallerN(handler, []eval.Value{currentAcc, node})
	})
	if foldErr != nil {
		return zipMakeErr("fold handler error: " + eval.ErrorText(foldErr))
	}

	return zipMakeOk(acc)
}
