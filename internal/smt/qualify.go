package smt

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
)

// Qualified names (M-VERIFY-QUALIFIED-NAMES, #3017).
//
// The encoder keys everything it knows about a function by its bare name. When
// two loaded modules define the same name, that lookup can find the wrong one,
// and firstMisresolvedCallee refuses the call. This pass makes the names unique
// first: in a copy of each IMPORTED module m, a top-level name n that another
// loaded module also defines becomes `m.n`.
//
//   - Every identifier n of m is renamed, parameters and local bindings too. That
//     keeps the program's meaning without any scope analysis: the renaming is
//     one-to-one, because a source identifier contains neither `/` nor `.`.
//   - A global reference (m, n) becomes (m, m.n) in every module, except to a name
//     the encoder maps natively, which it recognises by (module, name). The
//     definition of such a name IS renamed, so library functions that call each
//     other by local name reach the right body.
//   - Names of the module being checked never change, nor does `result`.
//
// checkQualified then compares the outcome with the originals.

// qualifyModules returns root and modules with colliding names qualified. The
// arguments are not modified: the runtime replay uses them. A non-empty problem
// means the outcome failed its check, and nothing in it may be proved.
func qualifyModules(root *core.Program, file *ast.File, modules map[string]VerifyModule) (*core.Program, map[string]VerifyModule, string) {
	rootPath := surfaceModulePath(file)
	q := &qualifier{root: rootPath, owners: map[string]map[string]bool{}}
	q.addOwner(rootPath, root)
	for path, mod := range modules {
		q.addOwner(path, mod.Core)
	}
	if !q.anyRenamed() {
		return root, modules, ""
	}
	newRoot, err := q.program(root, rootPath)
	if err != nil {
		return nil, nil, err.Error()
	}
	out := make(map[string]VerifyModule, len(modules))
	for path, mod := range modules {
		switch {
		case mod.Core == nil:
		case mod.Core == root:
			mod.Core = newRoot
		default:
			if mod.Core, err = q.program(mod.Core, path); err != nil {
				return nil, nil, err.Error()
			}
			mod.File = q.file(mod.File, path)
		}
		out[path] = mod
	}
	if err := checkQualified(rootPath, root, newRoot, modules, out); err != nil {
		return nil, nil, err.Error()
	}
	return newRoot, out, ""
}

func surfaceModulePath(file *ast.File) string {
	if file.Module != nil {
		return file.Module.Path
	}
	return file.Path
}

type qualifier struct {
	root   string
	owners map[string]map[string]bool // top-level name -> modules that define it
}

func (q *qualifier) addOwner(path string, p *core.Program) {
	for _, name := range collectFunctionNames(p) {
		if q.owners[name] == nil {
			q.owners[name] = map[string]bool{}
		}
		q.owners[name][path] = true
	}
}

func (q *qualifier) anyRenamed() bool {
	for name, owners := range q.owners {
		for path := range owners {
			if q.name(path, name) != name {
				return true
			}
		}
	}
	return false
}

// name is identifier n of module m after the pass.
func (q *qualifier) name(m, n string) string {
	if m == q.root || n == "result" || len(q.owners[n]) < 2 || !q.owners[n][m] || !smtSymbolPath(m) {
		return n
	}
	return m + "." + n
}

// smtSymbolPath reports whether path can begin an SMT-LIB simple symbol. A
// module with any other path keeps its names, and a collision stays refused.
func smtSymbolPath(path string) bool {
	for i, r := range path {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_'
		if !letter && (i == 0 || !(r >= '0' && r <= '9' || r == '/' || r == '-' || r == '.')) {
			return false
		}
	}
	return path != ""
}

func (q *qualifier) ref(ref core.GlobalRef) core.GlobalRef {
	if !nativelyEncoded(ref) {
		ref.Name = q.name(ref.Module, ref.Name)
	}
	return ref
}

func (q *qualifier) file(f *ast.File, m string) *ast.File {
	if f == nil {
		return nil
	}
	out := *f
	out.Funcs = make([]*ast.FuncDecl, len(f.Funcs))
	for i, fd := range f.Funcs {
		decl := *fd
		decl.Name = q.name(m, fd.Name)
		decl.Params = make([]*ast.Param, len(fd.Params))
		for j, p := range fd.Params {
			param := *p
			param.Name = q.name(m, p.Name)
			decl.Params[j] = &param
		}
		out.Funcs[i] = &decl
	}
	return &out
}

func (q *qualifier) program(p *core.Program, m string) (*core.Program, error) {
	c := &moduleRenamer{q: q, module: m}
	out := *p
	out.Decls = c.exprs(p.Decls)
	out.Meta = make(map[string]*core.DeclMeta, len(p.Meta))
	for name, meta := range p.Meta {
		if meta != nil {
			renamed := *meta
			renamed.Name = q.name(m, meta.Name)
			renamed.VariantOf = q.name(m, meta.VariantOf)
			renamed.Contracts = make([]*core.Contract, len(meta.Contracts))
			for i, contract := range meta.Contracts {
				if contract != nil {
					clause := *contract
					clause.Expr = c.expr(contract.Expr)
					renamed.Contracts[i] = &clause
				}
			}
			meta = &renamed
		}
		out.Meta[q.name(m, name)] = meta
	}
	return &out, c.err
}

// moduleRenamer copies one module's Core. Every node kind has its own case: a
// kind added to Core later is an error here, never copied unrenamed.
type moduleRenamer struct {
	q      *qualifier
	module string
	err    error
}

func (c *moduleRenamer) name(n string) string { return c.q.name(c.module, n) }

func (c *moduleRenamer) exprs(in []core.CoreExpr) []core.CoreExpr {
	if in == nil {
		return nil
	}
	out := make([]core.CoreExpr, len(in))
	for i, e := range in {
		out[i] = c.expr(e)
	}
	return out
}

func (c *moduleRenamer) fields(in map[string]core.CoreExpr) map[string]core.CoreExpr {
	if in == nil {
		return nil
	}
	out := make(map[string]core.CoreExpr, len(in))
	for label, e := range in {
		out[label] = c.expr(e)
	}
	return out
}

func (c *moduleRenamer) expr(expr core.CoreExpr) core.CoreExpr {
	switch e := expr.(type) {
	case nil:
		return nil
	case *core.Var:
		out := *e
		out.Name = c.name(e.Name)
		return &out
	case *core.VarGlobal:
		out := *e
		out.Ref = c.q.ref(e.Ref)
		return &out
	case *core.Lit, *core.DictRef:
		return e
	case *core.Lambda:
		out := *e
		out.Params = make([]string, len(e.Params))
		for i, p := range e.Params {
			out.Params[i] = c.name(p)
		}
		out.Body = c.expr(e.Body)
		return &out
	case *core.Let:
		out := *e
		out.Name, out.Value, out.Body = c.name(e.Name), c.expr(e.Value), c.expr(e.Body)
		return &out
	case *core.LetRec:
		out := *e
		out.Bindings = make([]core.RecBinding, len(e.Bindings))
		for i, b := range e.Bindings {
			out.Bindings[i] = core.RecBinding{Name: c.name(b.Name), Value: c.expr(b.Value)}
		}
		out.Body = c.expr(e.Body)
		return &out
	case *core.App:
		out := *e
		out.Func, out.Args = c.expr(e.Func), c.exprs(e.Args)
		return &out
	case *core.If:
		out := *e
		out.Cond, out.Then, out.Else = c.expr(e.Cond), c.expr(e.Then), c.expr(e.Else)
		return &out
	case *core.Match:
		out := *e
		out.Scrutinee = c.expr(e.Scrutinee)
		out.Arms = make([]core.MatchArm, len(e.Arms))
		for i, arm := range e.Arms {
			out.Arms[i] = core.MatchArm{Pattern: c.pattern(arm.Pattern), Guard: c.expr(arm.Guard), Body: c.expr(arm.Body)}
		}
		return &out
	case *core.BinOp:
		out := *e
		out.Left, out.Right = c.expr(e.Left), c.expr(e.Right)
		return &out
	case *core.UnOp:
		out := *e
		out.Operand = c.expr(e.Operand)
		return &out
	case *core.Record:
		out := *e
		out.Fields = c.fields(e.Fields)
		return &out
	case *core.RecordAccess:
		out := *e
		out.Record = c.expr(e.Record)
		return &out
	case *core.RecordUpdate:
		out := *e
		out.Base, out.Updates = c.expr(e.Base), c.fields(e.Updates)
		return &out
	case *core.List:
		out := *e
		out.Elements = c.exprs(e.Elements)
		return &out
	case *core.Array:
		out := *e
		out.Elements = c.exprs(e.Elements)
		return &out
	case *core.Tuple:
		out := *e
		out.Elements = c.exprs(e.Elements)
		return &out
	case *core.Intrinsic:
		out := *e
		out.Args = c.exprs(e.Args)
		return &out
	case *core.DictAbs:
		out := *e
		out.Params = append([]core.DictParam(nil), e.Params...)
		for i := range out.Params {
			out.Params[i].Name = c.name(out.Params[i].Name)
		}
		out.Body = c.expr(e.Body)
		return &out
	case *core.DictApp:
		out := *e
		out.Dict, out.Args = c.expr(e.Dict), c.exprs(e.Args)
		return &out
	case *core.Forall:
		out := *e
		out.Var, out.Lo, out.Hi, out.Body = c.name(e.Var), c.expr(e.Lo), c.expr(e.Hi), c.expr(e.Body)
		return &out
	default:
		c.unknown(expr)
		return expr
	}
}

func (c *moduleRenamer) patterns(in []core.CorePattern) []core.CorePattern {
	if in == nil {
		return nil
	}
	out := make([]core.CorePattern, len(in))
	for i, p := range in {
		out[i] = c.pattern(p)
	}
	return out
}

func (c *moduleRenamer) pattern(pattern core.CorePattern) core.CorePattern {
	switch p := pattern.(type) {
	case nil:
		return nil
	case *core.VarPattern:
		return &core.VarPattern{Name: c.name(p.Name)}
	case *core.LitPattern, *core.WildcardPattern:
		return p
	case *core.ConstructorPattern:
		out := *p
		out.Args = c.patterns(p.Args)
		return &out
	case *core.ListPattern:
		out := *p
		out.Elements = c.patterns(p.Elements)
		if p.Tail != nil {
			tail := c.pattern(*p.Tail)
			out.Tail = &tail
		}
		return &out
	case *core.TuplePattern:
		out := *p
		out.Elements = c.patterns(p.Elements)
		return &out
	case *core.RecordPattern:
		out := *p
		out.Fields = make(map[string]core.CorePattern, len(p.Fields))
		for label, field := range p.Fields {
			out.Fields[label] = c.pattern(field)
		}
		return &out
	default:
		c.unknown(pattern)
		return pattern
	}
}

func (c *moduleRenamer) unknown(node any) {
	if c.err == nil {
		c.err = fmt.Errorf("cannot qualify names in %s: unknown Core node %T", c.module, node)
	}
}
