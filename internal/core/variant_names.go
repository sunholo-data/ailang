package core

import (
	"github.com/sunholo-data/ailang/internal/strutil"
)

// compiledNameSuffix matches the suffixes compilation adds to a binding's
// name: a numeric variant's (#2378, types.NumVariantName: `inc$numF`,
// `qi$numFI`) and the local uniquifier's (gen/lower uniquify: `h$s2`), also
// inside a derived name (`f$numF$lambda3`).
var compiledNameSuffix = strutil.NewLazyRegexp(`\$(num[IF]+|s[0-9]+)`)

// CalleeName names the function a call calls, as the call writes it, for the
// function events of a deep trace. Both engines take it from here.
func CalleeName(callee CoreExpr) string {
	switch e := callee.(type) {
	case *Var:
		return e.Name
	case *VarGlobal:
		return e.Ref.Module + "." + e.Ref.Name
	default:
		return "<lambda>"
	}
}

// DisplayFuncName is a compiled function's name as the author wrote it: a
// numeric variant (`inc$numF`) is shown as its binding (`inc`), a uniquified
// local (`h$s2`) as the local (`h`). A message or trace that names a compiled
// function to a user goes through it.
func DisplayFuncName(name string) string {
	return compiledNameSuffix.Get().ReplaceAllString(name, "")
}
