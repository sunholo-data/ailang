package pipeline

import (
	"bytes"
	"encoding/gob"
	"fmt"

	"github.com/sunholo-data/ailang/internal/core"
)

func decodeCoreFlat(data []byte) (*core.Program, error) {
	var blob coreFlatBlob
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&blob); err != nil {
		return nil, err
	}
	if blob.Format != coreFlatFormat {
		return nil, fmt.Errorf("core flat blob format %d, want %d", blob.Format, coreFlatFormat)
	}
	d := &coreFlatDecoder{
		blob:     &blob,
		exprs:    make([]core.CoreExpr, len(blob.Exprs)),
		patterns: make([]core.CorePattern, len(blob.Patterns)),
		visiting: make([]uint8, len(blob.Exprs)),
		patState: make([]uint8, len(blob.Patterns)),
	}
	// Decode non-Let expressions and iteratively link Let chains to avoid stack overflow.
	prog := &core.Program{
		Flags:             blob.Flags,
		NumVariantMissing: blob.NumVariantMissing,
		InlineRowVariants: blob.InlineRowVariants,
	}
	if blob.Decls != nil {
		prog.Decls = make([]core.CoreExpr, len(blob.Decls))
		for i, ref := range blob.Decls {
			expr, err := d.decodeExpr(ref)
			if err != nil {
				return nil, fmt.Errorf("decl %d: %w", i, err)
			}
			prog.Decls[i] = expr
		}
	}
	if blob.Meta != nil {
		prog.Meta = make(map[string]*core.DeclMeta, len(blob.Meta))
		for k, fm := range blob.Meta {
			if fm == nil {
				continue
			}
			m := &core.DeclMeta{
				Name:        fm.Name,
				IsExport:    fm.IsExport,
				IsPure:      fm.IsPure,
				SID:         fm.SID,
				VerifyDepth: fm.VerifyDepth,
				VariantOf:   fm.VariantOf,
				ShowResidue: fm.ShowResidue,
			}
			if fm.Contracts != nil {
				m.Contracts = make([]*core.Contract, len(fm.Contracts))
				for i, fc := range fm.Contracts {
					expr, err := d.decodeExpr(fc.Expr)
					if err != nil {
						return nil, fmt.Errorf("meta %s contract %d: %w", k, i, err)
					}
					m.Contracts[i] = &core.Contract{
						Kind:     fc.Kind,
						Expr:     expr,
						Message:  fc.Message,
						Location: fc.Location,
					}
				}
			}
			prog.Meta[k] = m
		}
	}
	return prog, nil
}

type coreFlatDecoder struct {
	blob     *coreFlatBlob
	exprs    []core.CoreExpr
	patterns []core.CorePattern
	visiting []uint8 // 0=unvisited, 1=visiting, 2=done
	patState []uint8
}

func (d *coreFlatDecoder) decodeExprs(refs []int32) ([]core.CoreExpr, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	out := make([]core.CoreExpr, len(refs))
	for i, ref := range refs {
		expr, err := d.decodeExpr(ref)
		if err != nil {
			return nil, err
		}
		out[i] = expr
	}
	return out, nil
}

func (d *coreFlatDecoder) decodeExprMap(keys []string, kids []int32, flags uint8) (map[string]core.CoreExpr, error) {
	if len(keys) != len(kids) {
		return nil, fmt.Errorf("core flat map keys/kids length mismatch: %d vs %d", len(keys), len(kids))
	}
	if len(keys) == 0 {
		if flags&ceFlagEmptyMap != 0 {
			return map[string]core.CoreExpr{}, nil
		}
		return nil, nil
	}
	out := make(map[string]core.CoreExpr, len(keys))
	for i, k := range keys {
		if _, exists := out[k]; exists {
			return nil, fmt.Errorf("core flat duplicate record field %q", k)
		}
		expr, err := d.decodeExpr(kids[i])
		if err != nil {
			return nil, err
		}
		out[k] = expr
	}
	return out, nil
}

func (d *coreFlatDecoder) decodeExpr(ref int32) (core.CoreExpr, error) {
	if ref == 0 {
		return nil, nil
	}
	if ref < 0 || int(ref) > len(d.blob.Exprs) {
		return nil, fmt.Errorf("core flat expr ref %d out of range [0,%d]", ref, len(d.blob.Exprs))
	}
	if d.visiting[ref-1] == 2 {
		return d.exprs[ref-1], nil
	}
	if d.visiting[ref-1] == 1 {
		return nil, fmt.Errorf("core flat expr cycle at ref %d", ref)
	}
	if d.blob.Exprs[ref-1].Tag == ceTagLet {
		return d.decodeLetChain(ref)
	}
	idx := ref - 1
	d.visiting[idx] = 1
	n := d.blob.Exprs[idx]
	var out core.CoreExpr
	var err error
	switch n.Tag {
	case ceTagVar:
		out = &core.Var{CoreNode: n.Node, Name: n.Name}
	case ceTagVarGlobal:
		out = &core.VarGlobal{CoreNode: n.Node, Ref: core.GlobalRef{Module: n.Module, Name: n.Name}}
	case ceTagLit:
		out = &core.Lit{CoreNode: n.Node, Kind: n.LitKind, Value: n.LitVal}
	case ceTagLambda:
		body, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		out = &core.Lambda{CoreNode: n.Node, Params: n.Params, Body: body}
	case ceTagLetRec:
		recs := make([]core.RecBinding, len(n.Recs))
		for i, r := range n.Recs {
			val, err := d.decodeExpr(r.Value)
			if err != nil {
				return nil, err
			}
			recs[i] = core.RecBinding{Name: r.Name, Value: val}
		}
		body, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		out = &core.LetRec{CoreNode: n.Node, Bindings: recs, Body: body}
	case ceTagApp:
		fn, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		args, err := d.decodeExprs(n.Kids)
		if err != nil {
			return nil, err
		}
		out = &core.App{CoreNode: n.Node, Func: fn, Args: args, TraceRedact: n.Name}
	case ceTagIf:
		cond, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		thenExpr, err := d.decodeExpr(n.B)
		if err != nil {
			return nil, err
		}
		elseExpr, err := d.decodeExpr(n.C)
		if err != nil {
			return nil, err
		}
		out = &core.If{CoreNode: n.Node, Cond: cond, Then: thenExpr, Else: elseExpr}
	case ceTagMatch:
		scrut, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		arms := make([]core.MatchArm, len(n.Arms))
		for i, a := range n.Arms {
			pat, err := d.decodePattern(a.Pattern)
			if err != nil {
				return nil, err
			}
			guard, err := d.decodeExpr(a.Guard)
			if err != nil {
				return nil, err
			}
			body, err := d.decodeExpr(a.Body)
			if err != nil {
				return nil, err
			}
			arms[i] = core.MatchArm{Pattern: pat, Guard: guard, Body: body}
		}
		out = &core.Match{CoreNode: n.Node, Scrutinee: scrut, Arms: arms, Exhaustive: n.Flags&ceFlagExhaustive != 0}
	case ceTagBinOp:
		left, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		right, err := d.decodeExpr(n.B)
		if err != nil {
			return nil, err
		}
		out = &core.BinOp{CoreNode: n.Node, Op: n.Name, Left: left, Right: right}
	case ceTagUnOp:
		op, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		out = &core.UnOp{CoreNode: n.Node, Op: n.Name, Operand: op}
	case ceTagRecord:
		fields, err := d.decodeExprMap(n.Keys, n.Kids, n.Flags)
		if err != nil {
			return nil, err
		}
		out = &core.Record{CoreNode: n.Node, Fields: fields}
	case ceTagRecordAccess:
		rec, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		out = &core.RecordAccess{CoreNode: n.Node, Record: rec, Field: n.Name}
	case ceTagRecordUpdate:
		base, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		updates, err := d.decodeExprMap(n.Keys, n.Kids, n.Flags)
		if err != nil {
			return nil, err
		}
		out = &core.RecordUpdate{CoreNode: n.Node, Base: base, Updates: updates}
	case ceTagList:
		elems, err := d.decodeExprs(n.Kids)
		if err != nil {
			return nil, err
		}
		out = &core.List{CoreNode: n.Node, Elements: elems}
	case ceTagArray:
		elems, err := d.decodeExprs(n.Kids)
		if err != nil {
			return nil, err
		}
		out = &core.Array{CoreNode: n.Node, Elements: elems}
	case ceTagTuple:
		elems, err := d.decodeExprs(n.Kids)
		if err != nil {
			return nil, err
		}
		out = &core.Tuple{CoreNode: n.Node, Elements: elems}
	case ceTagIntrinsic:
		args, err := d.decodeExprs(n.Kids)
		if err != nil {
			return nil, err
		}
		out = &core.Intrinsic{CoreNode: n.Node, Op: n.Op, Args: args}
	case ceTagDictAbs:
		body, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		out = &core.DictAbs{CoreNode: n.Node, Params: n.DictParams, Body: body}
	case ceTagDictApp:
		dict, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		args, err := d.decodeExprs(n.Kids)
		if err != nil {
			return nil, err
		}
		out = &core.DictApp{CoreNode: n.Node, Dict: dict, Method: n.Name, Args: args}
	case ceTagDictRef:
		out = &core.DictRef{CoreNode: n.Node, ClassName: n.Module, TypeName: n.Name}
	case ceTagForall:
		lo, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		hi, err := d.decodeExpr(n.B)
		if err != nil {
			return nil, err
		}
		body, err := d.decodeExpr(n.C)
		if err != nil {
			return nil, err
		}
		out = &core.Forall{CoreNode: n.Node, Var: n.Name, Lo: lo, Hi: hi, Body: body}
	default:
		return nil, fmt.Errorf("unknown core flat expr tag %d", n.Tag)
	}
	if err != nil {
		return nil, err
	}
	d.exprs[idx] = out
	d.visiting[idx] = 2
	return out, nil
}

func (d *coreFlatDecoder) decodeLetChain(startRef int32) (core.CoreExpr, error) {
	var refs []int32
	var nodes []*core.Let
	cur := startRef
	var tail core.CoreExpr
	for {
		if cur == 0 {
			break
		}
		if cur < 0 || int(cur) > len(d.blob.Exprs) {
			return nil, fmt.Errorf("core flat expr ref %d out of range [0,%d]", cur, len(d.blob.Exprs))
		}
		idx := cur - 1
		if d.visiting[idx] == 2 {
			tail = d.exprs[idx]
			break
		}
		if d.visiting[idx] == 1 {
			return nil, fmt.Errorf("core flat expr cycle at ref %d", cur)
		}
		n := d.blob.Exprs[idx]
		if n.Tag != ceTagLet {
			var err error
			tail, err = d.decodeExpr(cur)
			if err != nil {
				return nil, err
			}
			break
		}
		d.visiting[idx] = 1
		val, err := d.decodeExpr(n.A)
		if err != nil {
			return nil, err
		}
		letNode := &core.Let{CoreNode: n.Node, Name: n.Name, Value: val}
		refs = append(refs, cur)
		nodes = append(nodes, letNode)
		cur = n.B
	}
	next := tail
	for i := len(nodes) - 1; i >= 0; i-- {
		nodes[i].Body = next
		d.exprs[refs[i]-1] = nodes[i]
		d.visiting[refs[i]-1] = 2
		next = nodes[i]
	}
	return next, nil
}

func (d *coreFlatDecoder) decodePatterns(refs []int32) ([]core.CorePattern, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	out := make([]core.CorePattern, len(refs))
	for i, ref := range refs {
		pat, err := d.decodePattern(ref)
		if err != nil {
			return nil, err
		}
		out[i] = pat
	}
	return out, nil
}

func (d *coreFlatDecoder) decodePattern(ref int32) (core.CorePattern, error) {
	if ref == 0 {
		return nil, nil
	}
	if ref < 0 || int(ref) > len(d.blob.Patterns) {
		return nil, fmt.Errorf("core flat pattern ref %d out of range [0,%d]", ref, len(d.blob.Patterns))
	}
	idx := ref - 1
	if d.patState[idx] == 2 {
		return d.patterns[idx], nil
	}
	if d.patState[idx] == 1 {
		return nil, fmt.Errorf("core flat pattern cycle at ref %d", ref)
	}
	d.patState[idx] = 1
	n := d.blob.Patterns[idx]
	var out core.CorePattern
	switch n.Tag {
	case cpTagVar:
		out = &core.VarPattern{Name: n.Name}
	case cpTagLit:
		out = &core.LitPattern{Value: n.LitVal}
	case cpTagConstructor:
		args, err := d.decodePatterns(n.Kids)
		if err != nil {
			return nil, err
		}
		out = &core.ConstructorPattern{
			Name:       n.Name,
			Args:       args,
			TypeName:   n.TypeName,
			TypeModule: n.TypeModule,
			Pos:        n.Pos,
		}
	case cpTagList:
		elems, err := d.decodePatterns(n.Kids)
		if err != nil {
			return nil, err
		}
		var tail *core.CorePattern
		if n.Flags&cpFlagHasTail != 0 {
			tp, err := d.decodePattern(n.Tail)
			if err != nil {
				return nil, err
			}
			tail = &tp
		}
		out = &core.ListPattern{Elements: elems, Tail: tail}
	case cpTagRecord:
		if len(n.Keys) != len(n.Kids) {
			return nil, fmt.Errorf("core flat record pattern keys/kids mismatch: %d vs %d", len(n.Keys), len(n.Kids))
		}
		var fields map[string]core.CorePattern
		if len(n.Keys) == 0 {
			if n.Flags&ceFlagEmptyMap != 0 {
				fields = map[string]core.CorePattern{}
			}
		} else {
			fields = make(map[string]core.CorePattern, len(n.Keys))
			for i, k := range n.Keys {
				if _, exists := fields[k]; exists {
					return nil, fmt.Errorf("core flat duplicate record pattern field %q", k)
				}
				fp, err := d.decodePattern(n.Kids[i])
				if err != nil {
					return nil, err
				}
				fields[k] = fp
			}
		}
		out = &core.RecordPattern{Fields: fields, Rest: n.Flags&cpFlagRest != 0}
	case cpTagWildcard:
		out = &core.WildcardPattern{}
	case cpTagTuple:
		elems, err := d.decodePatterns(n.Kids)
		if err != nil {
			return nil, err
		}
		out = &core.TuplePattern{Elements: elems}
	default:
		return nil, fmt.Errorf("unknown core flat pattern tag %d", n.Tag)
	}
	d.patterns[idx] = out
	d.patState[idx] = 2
	return out, nil
}
