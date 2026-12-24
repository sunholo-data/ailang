package vm

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
)

// headerField looks a header up by name in a record whose field names are lower
// case, as serve-api builds it.
func headerField(name string, args []bytecode.Value) (value bytecode.Value, found bool, err error) {
	if err := arity(name, args, 2); err != nil {
		return bytecode.Value{}, false, err
	}
	if args[0].Tag != bytecode.TagRecord {
		return bytecode.Value{}, false, builtins.HeadersNotRecordErr(name)
	}
	if args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, false, fmt.Errorf("%s: arg 1 must be string, got %s", name, args[1].Tag)
	}
	header := strings.ToLower(args[1].AsString())
	for _, f := range args[0].AsRecord() {
		if f.Name == header {
			return f.Value, true, nil
		}
	}
	return bytecode.Value{}, false, nil
}

// builtinGetHeader implements __get_header: (record, string) -> Option[string].
// A field that is not a string counts as absent.
func builtinGetHeader(args []bytecode.Value) (bytecode.Value, error) {
	v, found, err := headerField("_get_header", args)
	if err != nil {
		return bytecode.Value{}, err
	}
	if !found || v.Tag != bytecode.TagString {
		return vmXmlOptionNone, nil
	}
	return bytecode.NewADT(bytecode.OptionType, optionTagSome, v), nil
}

// builtinHasHeader implements __has_header: (record, string) -> bool.
func builtinHasHeader(args []bytecode.Value) (bytecode.Value, error) {
	_, found, err := headerField("_has_header", args)
	if err != nil {
		return bytecode.Value{}, err
	}
	return bytecode.NewBool(found), nil
}
