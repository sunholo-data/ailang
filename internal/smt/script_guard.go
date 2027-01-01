package smt

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/verification"
)

// functionMark starts the Z3 name of every AILANG function. A function may be
// called div or abs; unmarked, it replaces Z3's operator in the whole script.
const functionMark = "$f_"

// functionSymbol is the Z3 name of an AILANG function, one of its unrolled levels
// or a specialization made for it. A name the encoder made has a mark already.
func functionSymbol(name string) string {
	if strings.HasPrefix(name, "$") {
		return name
	}
	return functionMark + name
}

// solveChecked is Solve for a script the encoder built. One in which a name could
// mean two things is an error, never a verdict; one that uses a symbol it does not
// declare is beyond the encoder, which solverVerifyResult reports as a skip.
func solveChecked(script string, cfg SolverConfig) (*SolverResult, error) {
	input, err := checkedScript(script)
	switch {
	case errors.Is(err, errUndeclared):
		return &SolverResult{Status: StatusError, ReasonCode: verification.UnsupportedEncoding, SMTLib: script,
			Error: fmt.Sprintf("the encoder could not express everything this contract needs: %v", err)}, nil
	case err != nil:
		return &SolverResult{Status: StatusError, ReasonCode: verification.VerifierError, SMTLib: script,
			Error: fmt.Sprintf("the encoder built a script in which %v; this is a bug in ailang verify", err)}, nil
	}
	return solveCached(input, cfg)
}

// emittedOperators are the Z3 symbols the encoder writes. An operator missing here
// makes checkScript refuse the script; nothing is proved because of it.
var emittedOperators = func() map[string]bool {
	m := map[string]bool{}
	for _, name := range strings.Fields(`
and or not => = distinct ite + - * / div mod abs < <= > >= to_real to_int is_int true false
let forall exists match _ as is select Int Real Bool String Seq Array BitVec
seq.++ seq.contains seq.empty seq.extract seq.len seq.map seq.nth seq.unit
str.++ str.< str.<= str.at str.contains str.from_code str.from_int str.indexof str.len
str.prefixof str.replace_all str.substr str.suffixof str.to_code str.to_int
bvadd bvsub bvmul bvneg bvand bvor bvxor bvnot bvshl bvlshr bvashr bvsdiv bvsrem
int2bv bv2int sign_extend bvslt bvsle bvsgt bvsge bvult bvule bvugt bvuge bvsaddo bvssubo bvsmulo bvnego bvsdivo`) {
		m[name] = true
	}
	return m
}()

// markedName reports whether a declared name has a form no Z3 operator above has.
// AILANG functions, variables and fields start with $ here; constructors and types
// start with a capital (lowerCaseConstructor refuses the others); the rest is
// the encoder's.
func markedName(name string) bool {
	return strings.HasPrefix(name, "$") || name != "" && name[0] >= 'A' && name[0] <= 'Z' ||
		name == "result" || strings.HasPrefix(name, "mk_") || strings.HasPrefix(name, "_list_")
}

type scriptKind string

const (
	kindFunction    scriptKind = "function"
	kindConstructor scriptKind = "constructor"
	kindField       scriptKind = "field"
	kindSort        scriptKind = "type"
)

// scriptChecker holds what a script declares. Sorts are a namespace of their own in Z3.
type scriptChecker struct {
	kinds  map[string]scriptKind
	sorts  map[string]bool
	fields map[fieldKey]bool
}

// checkScript refuses a script in which a name is unmarked, declared twice, hidden
// by a variable, or used without a declaration. It reads the finished text and does
// not know how a name was chosen, so it does not repeat an encoder's mistake.
func checkScript(script string) error {
	_, err := checkedScript(script)
	return err
}

func checkedScript(script string) (string, error) {
	symbols := symbolQuoter{src: script}
	exprs, err := parseSExprs(script, symbols.visit)
	if err != nil {
		return "", err
	}
	c := scriptChecker{
		kinds:  map[string]scriptKind{},
		sorts:  map[string]bool{},
		fields: map[fieldKey]bool{},
	}
	for _, e := range exprs {
		if err := c.declare(e); err != nil {
			return "", err
		}
	}
	for _, e := range exprs {
		if err := c.checkCommand(e); err != nil {
			return "", err
		}
	}
	return symbols.script()
}

var (
	errMalformedScript = errors.New("a command is malformed")
	errUndeclared      = errors.New("is not declared")
)

func (c *scriptChecker) add(name string, kind scriptKind) error {
	if kind == kindSort {
		if c.sorts[name] {
			return fmt.Errorf("the type %s is declared twice", name)
		}
		c.sorts[name] = true
		return nil
	}
	if !markedName(name) {
		return fmt.Errorf("the %s %s has no mark", kind, name)
	}
	if other, ok := c.kinds[name]; ok {
		return fmt.Errorf("%s is both a %s and a %s", name, other, kind)
	}
	c.kinds[name] = kind
	return nil
}

type fieldKey struct {
	name, receiver string
}

// Z3 distinguishes selectors by the input sort, never by the result sort.
// Only marked fields and the projections from newtypeRecordAccessors share
// this namespace. A constant or constructor with the same mark still clashes.
func (c *scriptChecker) addField(name, receiver string) error {
	if c.kinds[name] != kindField || !strings.HasPrefix(name, fieldMark) {
		if err := c.add(name, kindField); err != nil {
			return err
		}
	}
	key := fieldKey{name, receiver}
	if c.fields[key] {
		return fmt.Errorf("field %s is declared twice for %s", name, receiver)
	}
	c.fields[key] = true
	return nil
}

func (c *scriptChecker) declare(e *SExpr) error {
	switch e.Head() {
	case "define-fun", "declare-fun", "define-const", "declare-const":
		if len(e.List) < 3 {
			return errMalformedScript
		}
		name := e.List[1].Atom
		if e.Head() == "define-fun" && strings.HasPrefix(name, fieldMark) && len(e.List[2].List) == 1 {
			param := e.List[2].List[0]
			if param.Head() == newtypeAccessorParam && len(param.List) == 2 {
				return c.addField(name, param.List[1].Atom)
			}
		}
		return c.add(name, kindFunction)
	case "declare-datatype":
		if len(e.List) != 3 {
			return errMalformedScript
		}
		if err := c.add(e.List[1].Atom, kindSort); err != nil {
			return err
		}
		return c.addConstructors(e.List[1].Atom, e.List[2])
	case "declare-datatypes":
		if len(e.List) != 3 {
			return errMalformedScript
		}
		for _, sort := range e.List[1].List {
			if err := c.add(sort.Head(), kindSort); err != nil {
				return err
			}
		}
		if len(e.List[1].List) != len(e.List[2].List) {
			return errMalformedScript
		}
		for i, body := range e.List[2].List {
			if err := c.addConstructors(e.List[1].List[i].Head(), body); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *scriptChecker) addConstructors(receiver string, body *SExpr) error {
	if body.Head() == "par" && len(body.List) == 3 {
		body = body.List[2]
	}
	for _, ctor := range body.List {
		if !ctor.IsList {
			if err := c.add(ctor.Atom, kindConstructor); err != nil {
				return err
			}
			continue
		}
		if len(ctor.List) == 0 {
			return errMalformedScript
		}
		if err := c.add(ctor.Head(), kindConstructor); err != nil {
			return err
		}
		for _, field := range ctor.List[1:] {
			if err := c.addField(field.Head(), receiver); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *scriptChecker) checkCommand(e *SExpr) error {
	switch e.Head() {
	case "define-fun":
		if len(e.List) != 5 {
			return errMalformedScript
		}
		bound, err := c.bind(nil, e.List[2].List)
		if err != nil {
			return err
		}
		return c.checkTerm(e.List[4], bound)
	case "define-const":
		if len(e.List) != 4 {
			return errMalformedScript
		}
		return c.checkTerm(e.List[3], nil)
	case "assert":
		if len(e.List) != 2 {
			return errMalformedScript
		}
		return c.checkTerm(e.List[1], nil)
	}
	return nil
}

// bind adds the variables of a parameter list, let, forall or exists to outer.
func (c *scriptChecker) bind(outer map[string]bool, binders []*SExpr) (map[string]bool, error) {
	names := make([]string, len(binders))
	for i, b := range binders {
		names[i] = b.Head()
	}
	return c.bindNames(outer, names)
}

func (c *scriptChecker) bindNames(outer map[string]bool, names []string) (map[string]bool, error) {
	bound := make(map[string]bool, len(outer)+len(names))
	for name := range outer {
		bound[name] = true
	}
	for _, name := range names {
		if kind, ok := c.kinds[name]; ok {
			return nil, fmt.Errorf("a variable hides the %s %s", kind, name)
		}
		bound[name] = true
	}
	return bound, nil
}

func (c *scriptChecker) checkTerm(e *SExpr, bound map[string]bool) error {
	if !e.IsList {
		name := e.Atom
		switch {
		case e.Str != nil, name == "", name[0] >= '0' && name[0] <= '9', name[0] == '#':
			return nil
		case bound[name], c.kinds[name] != "", c.sorts[name], emittedOperators[name]:
			return nil
		}
		return fmt.Errorf("%s %w", name, errUndeclared)
	}
	switch head := e.Head(); {
	case (head == "let" || head == "forall" || head == "exists") && len(e.List) == 3:
		for _, b := range e.List[1].List {
			if len(b.List) != 2 {
				return errMalformedScript
			}
			if err := c.checkTerm(b.List[1], bound); err != nil {
				return err
			}
		}
		inner, err := c.bind(bound, e.List[1].List)
		if err != nil {
			return err
		}
		return c.checkTerm(e.List[2], inner)
	case head == "match" && len(e.List) == 3:
		return c.checkMatch(e, bound)
	}
	for _, sub := range e.List {
		if err := c.checkTerm(sub, bound); err != nil {
			return err
		}
	}
	return nil
}

func (c *scriptChecker) checkMatch(e *SExpr, bound map[string]bool) error {
	if err := c.checkTerm(e.List[1], bound); err != nil {
		return err
	}
	for _, arm := range e.List[2].List {
		if len(arm.List) != 2 {
			return errMalformedScript
		}
		var names []string
		switch pattern := arm.List[0]; {
		case !pattern.IsList:
			if c.kinds[pattern.Atom] != kindConstructor {
				names = append(names, pattern.Atom)
			}
		default:
			if c.kinds[pattern.Head()] != kindConstructor {
				return fmt.Errorf("the pattern %s names no constructor", pattern)
			}
			for _, v := range pattern.List[1:] {
				names = append(names, v.Atom)
			}
		}
		inner, err := c.bindNames(bound, names)
		if err != nil {
			return err
		}
		if err := c.checkTerm(arm.List[1], inner); err != nil {
			return err
		}
	}
	return nil
}
