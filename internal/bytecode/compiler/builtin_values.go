package compiler

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// First-class $builtin.* function values (#2311).
//
// Direct calls to a `$builtin.<name>` global are lowered by internal/gen/lower
// into stmt.BuiltinCall (or an arithmetic/bitwise opcode). When a builtin is
// referenced as a first-class value (e.g. `map(intToFloat, xs)` or
// `let f = intToFloat`), lower emits a bare stmt.GlobalRef{Module: "$builtin",
// Name: name}.
//
// builtinFunc lazily synthesizes a top-level wrapper FuncPrototype
// (`$builtin.<name>`) of the builtin's declared arity that forwards its
// parameters to stmt.BuiltinCall{Name: "_" + name, Args: ...}. The wrapper is
// compiled once per image and cached in funcIdx under "$builtin.<name>". If
// the builtin is not supported by the VM (unported pure or unwired effect),
// compiling the wrapper returns the same compile error as a direct call,
// causing the enclosing function to be rolled back and marked EvalOnly.

func builtinGlobalKey(name string) string { return "$builtin." + name }

// builtinFunc returns the funcIdx key of the synthetic wrapper prototype for
// `$builtin.<name>`, compiling it into the image on first use.
func (fc *funcCompiler) builtinFunc(name string) (string, error) {
	key := builtinGlobalKey(name)
	if _, done := fc.funcIdx[key]; done {
		return key, nil
	}
	arity, ok := bytecode.BuiltinArity(name)
	if !ok {
		return "", fmt.Errorf("compiler: unknown global %q", key)
	}
	if arity < 0 || arity > 255 {
		return "", fmt.Errorf("compiler: builtin %q has invalid arity %d", key, arity)
	}
	params := make([]stmt.Param, arity)
	args := make([]stmt.Expr, arity)
	for i := range params {
		params[i] = stmt.Param{Name: fmt.Sprintf("$a%d", i)}
		args[i] = stmt.VarRef{Name: params[i].Name}
	}
	proto := &bytecode.FuncPrototype{
		Name:      key,
		NumParams: uint8(arity),
		File:      fc.proto.File,
	}
	fc.funcIdx[key] = fc.img.AddPrototype(proto)
	inner := fc.child(proto)
	inner.wideFns = nil
	inner.edges = map[int]bool{}
	fd := &stmt.FuncDecl{
		Name:   key,
		Params: params,
		Return: stmt.BuiltinCall{Name: "_" + name, Args: args},
		File:   fc.proto.File,
	}
	if err := inner.compile(fd); err != nil {
		return "", err
	}
	return key, nil
}
