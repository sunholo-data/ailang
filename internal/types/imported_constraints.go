package types

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
)

// TC_CONSTRAINT_001 codes a use of an imported function at a type that lacks
// a class instance the function's scheme requires (#2290): `add[a](x: a, y: a)
// -> a = x + y` exports `Num[a] => (a, a) -> a`, and `add("s", "t")` in another
// module is rejected at the call. Until v0.60.x the constraint was dropped at
// the module boundary, so such a call passed `check` and failed at run time (or,
// for `==` on two functions on the VM, answered false).
const TC_CONSTRAINT_001 = "TC_CONSTRAINT_001"

// importedOrigin records the imported module and function a local let aliases
// (e.g. `let f = add` where `add` is imported from `lib/boxes`), so a missing
// instance error at a call to `f` locates at the call site while still naming
// `add` and its defining module (#2377).
type importedOrigin struct {
	module string
	name   string
}

// aliasOriginOf returns the imported origin carried by expr when expr is a
// direct reference to an imported function or a variable aliasing one.
func aliasOriginOf(expr core.CoreExpr, env *TypeEnv) *importedOrigin {
	switch e := expr.(type) {
	case *core.VarGlobal:
		if strings.HasPrefix(e.Ref.Module, "$") {
			return nil
		}
		return &importedOrigin{module: e.Ref.Module, name: e.Ref.Name}
	case *core.Var:
		if env == nil {
			return nil
		}
		if typ, err := env.Lookup(e.Name); err == nil {
			if s, ok := typ.(*Scheme); ok {
				return s.origin
			}
		}
	}
	return nil
}

// globalUsePath is the diagnostic path of a class constraint that a use of the
// global v re-emits from its scheme. A function another module exports names
// that module and carries TC_CONSTRAINT_001, so the error reads as a broken
// promise of the call, not of an operator the caller never wrote. Builtins
// ($builtin) and synthesized constructors ($adt) keep the plain form.
func globalUsePath(v *core.VarGlobal, class string) string {
	return globalUsePathAt(v.Span(), v.Ref.Module, v.Ref.Name, class)
}

func globalUsePathAt(span ast.Pos, module, name, class string) string {
	if strings.HasPrefix(module, "$") {
		return fmt.Sprintf("use of %s at %v", name, span)
	}
	return fmt.Sprintf("%v: %s: `%s` from %s requires %s for the type it is used at here",
		span, TC_CONSTRAINT_001, name, module, class)
}
