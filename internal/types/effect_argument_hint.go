package types

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

// Effectful argument to a pure parameter (#1958 follow-up, noted in #2074).
//
// Since #1958, a function argument whose effect row carries labels no longer
// unifies with a parameter whose function type is closed and pure:
// `map(\x. { println(x); x }, xs)` is rejected, because std/list's `map` takes
// `a -> b` and the lambda performs {IO}. The error is right, but the
// application's path also carried the name-collision note ("`map` is also
// exported by std/option, std/result — import it with an alias"), which points
// at the wrong fix: no other `map` accepts an IO function either. The fix is
// the effectful variant, `mapE`, which the prompt already teaches.
//
// effectArgumentPath recognises exactly that failure shape: the application's
// unification fails on one argument (a paramUnifyError at the top), and the
// cause inside it is the argument's effect row carrying labels the parameter's
// closed row does not permit. That is either an open row with those labels (a
// lambda) or a closed row with extra labels (a named function such as
// `println`). It then replaces the collision note with a note naming the effect
// and the variant to use. Any other failure keeps its path unchanged.
// Design: design_docs/planned/v0_57_1/m-dx-effectful-callback-diagnostic.md.

// appCallee is the applied function of an application constraint.
type appCallee struct {
	name string // bare name, e.g. "map"
	from string // module it resolved from, "" when unknown (a local or lambda)
}

// applicationCallee returns the callee record for app, or nil for an anonymous head.
func applicationCallee(app *core.App) *appCallee {
	name, from := coreCalleeName(app.Func)
	if name == "" {
		return nil
	}
	return &appCallee{name: name, from: from}
}

// paramUnifyError is a function-type unification that failed on parameter index.
type paramUnifyError struct {
	index int
	err   error
}

func (e *paramUnifyError) Error() string {
	return fmt.Sprintf("failed to unify parameter %d: %v", e.index+1, e.err)
}

func (e *paramUnifyError) Unwrap() error { return e.err }

// closedRowLabelsError is an open row whose own labels a closed row does not
// permit (#1958). openOnRight is true when the open row was UnifyRows' r2.
type closedRowLabelsError struct {
	open, closed *Row
	labels       []string
	openOnRight  bool
}

func (e *closedRowLabelsError) Error() string {
	return fmt.Sprintf("row %s carries labels %v which the closed row %s does not permit", e.open, e.labels, e.closed)
}

// closedRowsMismatchError is two closed rows with different labels; leftExtra
// and rightExtra are the labels only UnifyRows' r1, respectively r2, has.
type closedRowsMismatchError struct {
	kind                  Kind
	leftExtra, rightExtra []string
}

func (e *closedRowsMismatchError) Error() string {
	return fmt.Sprintf("incompatible closed rows: r1 has extra labels %v, r2 has extra labels %v", e.leftExtra, e.rightExtra)
}

// effectArgumentPath returns eq.Path for a failed equality, with the collision
// note replaced by an effect note when err is an effectful argument passed to a
// pure function parameter. It returns eq.Path itself in every other case.
func effectArgumentPath(eq TypeEq, err error) []string {
	if eq.callee == nil {
		return eq.Path
	}
	param, ok := err.(*paramUnifyError)
	if !ok {
		return eq.Path
	}
	labels := effectLabelsNotPermitted(param.err)
	if len(labels) == 0 {
		return eq.Path
	}
	path := make([]string, 0, len(eq.Path)+1)
	for _, p := range eq.Path {
		if !isCollisionNote(p) {
			path = append(path, p)
		}
	}
	return append(path, effectArgumentNote(eq.callee, param.index, labels))
}

// effectLabelsNotPermitted returns the effects the ARGUMENT performs that its
// parameter's closed effect row does not permit, or nil. Inside a parameter's
// unification the declared parameter type is the left operand and the argument
// the right one (unifyFunctions passes p1[i], p2[i]; UnifyRows keeps the order),
// so only labels on the right side are the argument's. The walk stops at a
// nested parameter: below it the orientation is contravariant, and record rows
// are never effects.
func effectLabelsNotPermitted(err error) []string {
	for err != nil {
		switch e := err.(type) {
		case *closedRowLabelsError:
			if e.openOnRight && e.open != nil && e.open.Kind.Equals(EffectRow) {
				return e.labels
			}
			return nil
		case *closedRowsMismatchError:
			if e.kind.Equals(EffectRow) && len(e.leftExtra) == 0 && len(e.rightExtra) > 0 {
				return e.rightExtra
			}
			return nil
		case *paramUnifyError:
			return nil
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return nil
		}
		err = u.Unwrap()
	}
	return nil
}

// effectArgumentNote explains the failure and names the fix: the callee's
// effectful variant `<name>E` when its module exports one, otherwise moving the
// effect out of the argument (or, for a function of the user's own, declaring
// it on the parameter).
func effectArgumentNote(c *appCallee, index int, labels []string) string {
	effects := "{" + strings.Join(labels, ", ") + "}"
	head := fmt.Sprintf("note: argument %d of `%s` performs %s, but `%s` takes a pure function there", index+1, c.name, effects, c.name)
	if mod := effectfulVariantModule(c); mod != "" {
		return fmt.Sprintf("%s — use `%sE` from %s, which accepts an effectful function (`import %s (%sE)`)", head, c.name, mod, mod, c.name)
	}
	if strings.HasPrefix(c.from, "std/") {
		return head + " — perform the effect outside the call"
	}
	return fmt.Sprintf("%s — perform the effect outside the call, or give that parameter an effect row, e.g. `a -> b ! %s`", head, effects)
}

// effectfulVariantModule returns the module exporting `<name>E` alongside the
// callee: the callee's own module when it exports one, or the only exporter
// when the callee's module is unknown. "" when there is none.
func effectfulVariantModule(c *appCallee) string {
	if ImportSuggester == nil {
		return ""
	}
	mods := ImportSuggester(c.name + "E")
	for _, m := range mods {
		if m == c.from {
			return m
		}
	}
	if c.from == "" && len(mods) == 1 {
		return mods[0]
	}
	return ""
}
