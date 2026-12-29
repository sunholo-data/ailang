package smt

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

// checkQualified is the guard on qualifyModules. It walks each original program
// and its renamed copy side by side and requires them to be identical except
// that every identifier is exactly what the renaming rule says. A wrong name
// could otherwise prove a contract about another function, and
// firstMisresolvedCallee, which compares modules, would not see a wrong function
// of the right module.
//
// It deliberately shares nothing with the pass: it derives the colliding names
// again, states the rule again, and compares by reflection, so a field or node
// kind the pass forgot is still compared.
func checkQualified(rootPath string, root, newRoot *core.Program, modules, renamed map[string]VerifyModule) error {
	defs := map[string]map[string]int{} // module -> its top-level names
	count := map[string]int{}           // name -> modules defining it
	record := func(path string, p *core.Program) {
		if p == nil || defs[path] != nil {
			return
		}
		defs[path] = map[string]int{}
		for _, decl := range p.Decls {
			var names []string
			if let, ok := decl.(*core.Let); ok {
				names = append(names, let.Name)
			}
			if rec, ok := decl.(*core.LetRec); ok {
				for _, b := range rec.Bindings {
					names = append(names, b.Name)
				}
			}
			for _, n := range names {
				if defs[path][n]++; defs[path][n] == 1 {
					count[n]++
				}
			}
		}
	}
	record(rootPath, root)
	for path, mod := range modules {
		record(path, mod.Core)
	}
	want := func(module, n string) string {
		collides := defs[module][n] > 0 && count[n] > 1
		if module != rootPath && collides && n != "result" && qualifiablePath(module) {
			return module + "." + n
		}
		return n
	}

	c := &qualifiedChecker{module: rootPath, want: want}
	if err := c.program(root, newRoot); err != nil {
		return err
	}
	if len(modules) != len(renamed) {
		return fmt.Errorf("name check: %d modules became %d", len(modules), len(renamed))
	}
	for path, mod := range modules {
		out := renamed[path]
		if mod.Core == nil || mod.Core == root {
			if (mod.Core == nil && out.Core != nil) || (mod.Core == root && out.Core != newRoot) || out.File != mod.File {
				return fmt.Errorf("name check: module %s was replaced", path)
			}
			continue
		}
		c := &qualifiedChecker{module: path, want: want}
		if err := c.program(mod.Core, out.Core); err != nil {
			return err
		}
		if err := c.surface(mod, out); err != nil {
			return err
		}
	}
	return nil
}

func qualifiablePath(path string) bool {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_"
	return path != "" && strings.Contains(letters, path[:1]) && strings.Trim(path, letters+"0123456789/-.") == ""
}

type qualifiedChecker struct {
	module string
	want   func(module, name string) string
}

func (c *qualifiedChecker) ident(where, before, after string) error {
	if want := c.want(c.module, before); after != want {
		return fmt.Errorf("name check: in module %s, %s %q became %q, want %q", c.module, where, before, after, want)
	}
	return nil
}

func (c *qualifiedChecker) program(before, after *core.Program) error {
	if after == nil || len(before.Meta) != len(after.Meta) {
		return fmt.Errorf("name check: module %s lost its metadata", c.module)
	}
	for name, meta := range before.Meta {
		got, ok := after.Meta[c.want(c.module, name)]
		if !ok {
			return fmt.Errorf("name check: in module %s, the metadata of %q is missing", c.module, name)
		}
		if err := c.same(reflect.ValueOf(meta), reflect.ValueOf(got)); err != nil {
			return err
		}
	}
	return c.same(reflect.ValueOf(before.Decls), reflect.ValueOf(after.Decls))
}

func (c *qualifiedChecker) surface(before, after VerifyModule) error {
	if before.File == nil || after.File == nil {
		if before.File != after.File {
			return fmt.Errorf("name check: module %s lost its declarations", c.module)
		}
		return nil
	}
	if len(before.File.Funcs) != len(after.File.Funcs) {
		return fmt.Errorf("name check: module %s lost a declaration", c.module)
	}
	for i, fd := range before.File.Funcs {
		got := after.File.Funcs[i]
		if err := c.ident("the declaration", fd.Name, got.Name); err != nil {
			return err
		}
		if len(fd.Params) != len(got.Params) || fd.ReturnType != got.ReturnType {
			return fmt.Errorf("name check: in module %s, the signature of %q changed", c.module, fd.Name)
		}
		for j, p := range fd.Params {
			if err := c.ident("the parameter", p.Name, got.Params[j].Name); err != nil {
				return err
			}
			if p.Type != got.Params[j].Type {
				return fmt.Errorf("name check: in module %s, a parameter type of %q changed", c.module, fd.Name)
			}
		}
	}
	return nil
}

// identifierFields are the Core fields that hold an identifier of the module.
var identifierFields = map[reflect.Type][]string{
	reflect.TypeOf(core.Var{}):        {"Name"},
	reflect.TypeOf(core.Lambda{}):     {"Params"},
	reflect.TypeOf(core.Let{}):        {"Name"},
	reflect.TypeOf(core.RecBinding{}): {"Name"},
	reflect.TypeOf(core.VarPattern{}): {"Name"},
	reflect.TypeOf(core.DictParam{}):  {"Name"},
	reflect.TypeOf(core.Forall{}):     {"Var"},
	reflect.TypeOf(core.DeclMeta{}):   {"Name", "VariantOf"},
}

func (c *qualifiedChecker) same(before, after reflect.Value) error {
	if before.IsValid() != after.IsValid() || (before.IsValid() && before.Type() != after.Type()) {
		return fmt.Errorf("name check: in module %s, a node changed its kind", c.module)
	}
	changed := func() error {
		return fmt.Errorf("name check: in module %s, a %s changed", c.module, before.Type())
	}
	switch before.Kind() {
	case reflect.Invalid:
		return nil
	case reflect.Pointer, reflect.Interface:
		if before.IsNil() != after.IsNil() {
			return changed()
		}
		return c.same(before.Elem(), after.Elem())
	case reflect.Slice:
		if before.Len() != after.Len() {
			return changed()
		}
		for i := 0; i < before.Len(); i++ {
			if err := c.same(before.Index(i), after.Index(i)); err != nil {
				return err
			}
		}
		return nil
	case reflect.Map:
		if before.Len() != after.Len() {
			return changed()
		}
		for _, key := range before.MapKeys() {
			value := after.MapIndex(key)
			if !value.IsValid() {
				return changed()
			}
			if err := c.same(before.MapIndex(key), value); err != nil {
				return err
			}
		}
		return nil
	case reflect.Struct:
		return c.sameStruct(before, after)
	default:
		if !before.Equal(after) {
			return changed()
		}
		return nil
	}
}

func (c *qualifiedChecker) sameStruct(before, after reflect.Value) error {
	if ref, ok := before.Interface().(core.GlobalRef); ok {
		return c.sameRef(ref, after.Interface().(core.GlobalRef))
	}
	idents := identifierFields[before.Type()]
	for i := 0; i < before.NumField(); i++ {
		field, isIdent := before.Type().Field(i).Name, false
		for _, name := range idents {
			isIdent = isIdent || name == field
		}
		x, y := before.Field(i), after.Field(i)
		switch {
		case !isIdent:
			if err := c.same(x, y); err != nil {
				return err
			}
		case x.Kind() == reflect.String:
			if err := c.ident(before.Type().Name(), x.String(), y.String()); err != nil {
				return err
			}
		default: // Lambda.Params
			if x.Len() != y.Len() {
				return fmt.Errorf("name check: in module %s, a function changed its arity", c.module)
			}
			for j := 0; j < x.Len(); j++ {
				if err := c.ident("the parameter", x.Index(j).String(), y.Index(j).String()); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// sameRef: a reference keeps its module, and names the qualified definition
// unless the encoder treats that library function as an operation of its own.
func (c *qualifiedChecker) sameRef(before, after core.GlobalRef) error {
	want := core.GlobalRef{Module: before.Module, Name: c.want(before.Module, before.Name)}
	_, mapped := ResolveStdlibToBuiltin(before.Module, before.Name)
	if before.Module == "std/list" {
		_, isHOF := knownHOFStdlib[before.Name]
		_, isOp := ListBuiltinSpecial[before.Name]
		mapped = mapped || isHOF || isOp
	}
	if mapped {
		want = before
	}
	if after != want {
		return fmt.Errorf("name check: in module %s, the reference %s.%s became %s.%s", c.module, before.Module, before.Name, after.Module, after.Name)
	}
	return nil
}
