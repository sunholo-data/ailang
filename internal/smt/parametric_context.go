package smt

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

type parametricContext struct {
	intEncoding intEncodingMode
	resultSort  string
	adts        map[string][]ADTVariant
	params      map[string][]string
	ti          types.CoreTypeInfo
	programTI   map[*core.Program]types.CoreTypeInfo
	contractTI  map[*core.Contract]types.CoreTypeInfo // see underContractTypes
	constants   map[string]bool                       // see moduleConstantError
}

var activeADTContext *parametricContext

func activateADTContext(adts map[string][]ADTVariant, opts []EncodeFunctionOpts) func() {
	previous := activeADTContext
	if len(opts) > 0 {
		o := opts[0]
		c := &parametricContext{intEncoding: o.intEncoding, adts: adts, params: o.ADTTypeParams, ti: o.CoreTI, programTI: make(map[*core.Program]types.CoreTypeInfo), contractTI: make(map[*core.Contract]types.CoreTypeInfo), constants: make(map[string]bool)}
		if o.Program != nil {
			c.programTI[o.Program] = o.CoreTI
		}
		for path, p := range o.ImportedPrograms {
			c.programTI[p] = o.ImportedCoreTI[path]
		}
		for p, ti := range c.programTI {
			addModuleConstants(c.constants, p)
			for _, meta := range p.Meta {
				if meta == nil {
					continue
				}
				for _, contract := range meta.Contracts {
					c.contractTI[contract] = ti
				}
			}
		}
		activeADTContext = c
		if o.ReturnType != nil {
			c.resultSort, _ = MapType(o.ReturnType)
		}
	} else {
		activeADTContext = nil
	}
	return func() { activeADTContext = previous }
}

// underContractTypes runs encode with the type table of the module that declares
// contract. Node numbers are unique only within a module, so a callee's requires
// or ensures read under its caller's table gets no type, or another node's type.
// Arguments substituted into the contract are already SMT text by then.
func underContractTypes(contract *core.Contract, encode func() (string, error)) (string, error) {
	c := activeADTContext
	if c == nil {
		return encode()
	}
	ti, ok := c.contractTI[contract]
	if !ok {
		return encode()
	}
	previous := c.ti
	c.ti = ti
	defer func() { c.ti = previous }()
	return encode()
}

// addModuleConstants adds the names p defines at top level that are not functions.
func addModuleConstants(names map[string]bool, p *core.Program) {
	add := func(name string, value core.CoreExpr) {
		switch value.(type) {
		case *core.Lambda, *core.DictAbs:
		default:
			names[name] = true
		}
	}
	for _, decl := range p.Decls {
		switch d := decl.(type) {
		case *core.Let:
			add(d.Name, d.Value)
		case *core.LetRec:
			for _, b := range d.Bindings {
				add(b.Name, b.Value)
			}
		}
	}
}

// moduleConstantError refuses a name that no parameter, let or pattern binds and
// that a module defines as a constant. Constants are not declared in the script,
// so the name would reach Z3 as an unknown constant. `result` is left alone: in a
// contract it is the function's result, whatever a module calls its constants.
func moduleConstantError(name string) error {
	if c := activeADTContext; c == nil || name == "result" || !c.constants[name] {
		return nil
	}
	return fmt.Errorf("%w: module constant %q", ErrUnsupportedConstruct, name)
}

// unboundNameError refuses a local name that nothing in scope binds and that is not
// a constructor. Passed to Z3 as it stands, it could mean an unrelated function
// without arguments that has the same name. `result` is the function's own result.
func unboundNameError(name string) error {
	c := activeADTContext
	if c == nil || name == "result" {
		return nil
	}
	for _, variants := range c.adts {
		for _, v := range variants {
			if v.Name == name {
				return nil
			}
		}
	}
	return fmt.Errorf("%w: name %q is not bound here", ErrUnsupportedConstruct, name)
}

func constructorSymbol(expr core.CoreExpr, name string) (string, error) {
	c := activeADTContext
	if c == nil {
		return name, nil
	}
	var owners []string
	for owner, variants := range c.adts {
		for _, v := range variants {
			if v.Name == name {
				owners = append(owners, owner)
			}
		}
	}
	needsType := len(owners) > 1
	for _, owner := range owners {
		needsType = needsType || len(c.params[owner]) > 0
	}
	if !needsType {
		return name, nil
	}
	typ, ok := c.ti.GetForExpr(expr)
	if !ok {
		return "", fmt.Errorf("%w: constructor %s has no checked node type", ErrUnresolvableTypes, name)
	}
	if fn, ok := typ.(*types.TFunc2); ok {
		typ = fn.Return
	}
	sort, err := MapType(typ)
	if err != nil {
		return "", fmt.Errorf("%w: constructor %s has unsupported/open type: %v", ErrUnresolvableTypes, name, err)
	}
	head := sort
	if strings.HasPrefix(sort, "(") {
		parts := smtListParts(sort)
		if len(parts) > 0 {
			head = parts[0]
		}
	}
	found := false
	for _, owner := range owners {
		if head == owner {
			found = true
		}
	}
	if !found {
		return "", fmt.Errorf("%w: checked constructor %s type %s does not match declaration", ErrUnresolvableTypes, name, sort)
	}
	return fmt.Sprintf("(as %s %s)", name, sort), nil
}

func encodeCheckedConstructor(expr core.CoreExpr, name string, args []core.CoreExpr) (string, error) {
	symbol, err := constructorSymbol(expr, name)
	if err != nil {
		return "", err
	}
	var fieldHints []string
	if fields, ok := constructorFields(checkedSort(expr), name); ok && len(fields) == len(args) {
		fieldHints = make([]string, len(fields))
		for i, f := range fields {
			fieldHints[i] = f.Sort
		}
	}
	return encodeConstructorApp(symbol, args, fieldHints)
}
