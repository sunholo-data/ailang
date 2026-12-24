package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
)

// std/html on the VM: the evaluator's parser, building the VM's XmlNode values
// directly (M-VM-FULL-COVERAGE C).

func htmlArg(name string, args []bytecode.Value) (string, error) {
	if err := arity(name, args, 1); err != nil {
		return "", err
	}
	if args[0].Tag != bytecode.TagString {
		return "", fmt.Errorf("%s: arg 0 must be string, got %s", name, args[0].Tag)
	}
	return args[0].AsString(), nil
}

// builtinHtmlParse implements __html_parse: string -> Result[XmlNode, string].
func builtinHtmlParse(args []bytecode.Value) (bytecode.Value, error) {
	input, err := htmlArg("_html_parse", args)
	if err != nil {
		return bytecode.Value{}, err
	}
	node, errMsg := builtins.ParseHTML(input, vmXMLBuilder)
	if errMsg != "" {
		return vmResultErr(errMsg), nil
	}
	return vmResultOk(node), nil
}

// builtinHtmlParseFragment implements __html_parseFragment:
// string -> Result[[XmlNode], string].
func builtinHtmlParseFragment(args []bytecode.Value) (bytecode.Value, error) {
	input, err := htmlArg("_html_parseFragment", args)
	if err != nil {
		return bytecode.Value{}, err
	}
	nodes, errMsg := builtins.ParseHTMLFragment(input, vmXMLBuilder)
	if errMsg != "" {
		return vmResultErr(errMsg), nil
	}
	return vmResultOk(bytecode.NewList(nodes)), nil
}
