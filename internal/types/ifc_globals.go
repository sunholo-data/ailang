package types

import (
	"fmt"
	"maps"

	"github.com/sunholo-data/ailang/internal/ast"
)

// Top-level values. `let hidden = token()` binds a name for the whole module, so
// its label, type and callable are part of the environment that every function
// body starts from. Values and functions refer to each other in any order: the
// environment is computed to a fixed point, in which labels only grow.

// topLevelLets lists the top-level values of file. No other form binds one: the
// elaborator rejects a pattern let and a let with a body there (MOD017).
func topLevelLets(file *ast.File) []*ast.Let {
	var lets []*ast.Let
	for _, d := range file.Statements {
		switch d := d.(type) {
		case *ast.Let:
			lets = append(lets, d)
		case *ast.LetRec:
			if d.Body == nil {
				lets = append(lets, &ast.Let{Name: d.Name, Type: d.Type, Value: d.Value, Pos: d.Pos})
			}
		}
	}
	return lets
}

// moduleEnv is the environment outside every function.
func (c *ifcChecker) moduleEnv() ifcEnv {
	if len(c.globals) == 0 {
		return ifcEnv{}
	}
	return maps.Clone(c.globals)
}

// walkGlobals walks every top-level value once in the environment of the walk
// before, and reports whether that changed any.
func (c *ifcChecker) walkGlobals(file *ast.File) bool {
	lets := topLevelLets(file)
	if len(lets) == 0 {
		return false
	}
	if c.globals == nil {
		c.globals = make(ifcEnv, len(lets))
	}
	changed := false
	for _, let := range lets {
		c.where = let.Name
		v := c.bindValue(let.Value, let.Type, c.moduleEnv())
		v.top = true
		key := v.key()
		if len(key) > ifcSummaryBytes {
			panic(ifcAnalysisLimit{reason: "summary size", where: let.Name, observed: len(key), limit: ifcSummaryBytes, unit: "bytes"})
		}
		if old, ok := c.globals[let.Name]; !ok || old.key() != key {
			changed = true
		}
		c.globals[let.Name] = v
	}
	return changed
}

func (v ifcVar) key() string {
	return fmt.Sprint(v.label, "|", v.typ, "|", callableKey(v.fn), "|", shapeKey(v.shape))
}

// recomputeGlobals is walkGlobals without diagnostics.
func (c *ifcChecker) recomputeGlobals(file *ast.File) bool {
	silent := c.silent
	c.silent = true
	defer func() { c.silent = silent }()
	return c.walkGlobals(file)
}

// convergeGlobals repeats recomputeGlobals until nothing changes, and reports
// whether anything did. What is remembered about function bodies depends on the
// values, so it is forgotten each time.
func (c *ifcChecker) convergeGlobals(file *ast.File) bool {
	changed := false
	for c.recomputeGlobals(file) {
		c.analysisStep()
		changed = true
		if c.exportSummaries {
			c.convergeExportIntrinsics(file)
		} else {
			clear(c.effLabel)
		}
	}
	return changed
}

// bindPattern gives every variable of pattern the full label (flow and declared)
// and the callable of the value it takes apart. That is conservative, not
// precise by field.
func bindPattern(env ifcEnv, pattern ast.Pattern, v ifcVal) ifcEnv {
	for _, name := range patternVars(pattern) {
		env = extendEnv(env, name, ifcVar{label: v.label, fn: v.fn})
	}
	return env
}

func (c *ifcChecker) bindLetPattern(let *ast.LetPattern, env ifcEnv) ifcEnv {
	v := c.bindValue(let.Value, let.Type, env)
	return bindPattern(env, let.Pattern, ifcVal{label: LabelJoin(v.label, c.types.deepLabel(v.typ)), fn: v.fn})
}
