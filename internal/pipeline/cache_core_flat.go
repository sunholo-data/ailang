package pipeline

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"reflect"
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
)

// core.Program is encoded as flat node tables rather than nested gob structs
// (#2595). Go's encoding/gob wraps every interface-typed child in a
// length-prefixed sub-buffer and copies the entire inner buffer into its parent
// on writeMessage, so a right-nested ANF Let chain of depth D costs O(D^2)
// bytes copied and allocated (a 64-row nested-record table allocated 1.1 GB in
// encBuffer.Write alone). Storing expressions and patterns in flat slices
// referenced by int32 indices makes encoding and decoding O(N) time and memory
// with zero gob nesting.
const coreFlatFormat uint8 = 1

const (
	ceTagVar uint8 = iota + 1
	ceTagVarGlobal
	ceTagLit
	ceTagLambda
	ceTagLet
	ceTagLetRec
	ceTagApp
	ceTagIf
	ceTagMatch
	ceTagBinOp
	ceTagUnOp
	ceTagRecord
	ceTagRecordAccess
	ceTagRecordUpdate
	ceTagList
	ceTagArray
	ceTagTuple
	ceTagIntrinsic
	ceTagDictAbs
	ceTagDictApp
	ceTagDictRef
	ceTagForall
)

const (
	cpTagVar uint8 = iota + 1
	cpTagLit
	cpTagConstructor
	cpTagList
	cpTagRecord
	cpTagWildcard
	cpTagTuple
)

const (
	ceFlagEmptyMap   uint8 = 1 << iota // preserves non-nil empty map vs nil
	ceFlagExhaustive                   // core.Match.Exhaustive
	cpFlagRest                         // core.RecordPattern.Rest
	cpFlagHasTail                      // core.ListPattern.Tail != nil
)

// coreFlatBlob is the flat gob payload stored in core.gob.
// Expression and pattern refs are slice index + 1; 0 represents nil.
type coreFlatBlob struct {
	Format            uint8
	Exprs             []coreFlatExpr
	Patterns          []coreFlatPattern
	Decls             []int32
	Meta              map[string]*coreFlatDeclMeta
	Flags             core.ProgramFlags
	NumVariantMissing map[string]string
	InlineRowVariants map[string]string
}

type coreFlatDeclMeta struct {
	Name        string
	IsExport    bool
	IsPure      bool
	SID         string
	Contracts   []coreFlatContract
	VerifyDepth int
	VariantOf   string
	ShowResidue []core.ShowResidueNote
}

type coreFlatContract struct {
	Kind     core.ContractKind
	Expr     int32
	Message  string
	Location string
}

type coreFlatArm struct {
	Pattern int32
	Guard   int32
	Body    int32
}

type coreFlatRecBinding struct {
	Name  string
	Value int32
}

type coreFlatExpr struct {
	Tag        uint8
	Flags      uint8
	Node       core.CoreNode
	Name       string
	Module     string
	LitKind    core.LitKind
	LitVal     any
	Params     []string
	DictParams []core.DictParam
	Op         core.IntrinsicOp
	A, B, C    int32
	Kids       []int32
	Keys       []string
	Arms       []coreFlatArm
	Recs       []coreFlatRecBinding
}

type coreFlatPattern struct {
	Tag        uint8
	Flags      uint8
	Name       string
	TypeName   string
	TypeModule string
	Pos        ast.Pos
	LitVal     any
	Tail       int32
	Kids       []int32
	Keys       []string
}

func encodeCoreFlat(program *core.Program) ([]byte, error) {
	if program == nil {
		return nil, fmt.Errorf("cannot encode nil *core.Program")
	}
	e := &coreFlatEncoder{}
	blob := coreFlatBlob{
		Format:            coreFlatFormat,
		Flags:             program.Flags,
		NumVariantMissing: program.NumVariantMissing,
		InlineRowVariants: program.InlineRowVariants,
	}
	if program.Decls != nil {
		blob.Decls = make([]int32, len(program.Decls))
		for i, decl := range program.Decls {
			ref, err := e.encodeExpr(decl)
			if err != nil {
				return nil, fmt.Errorf("decl %d: %w", i, err)
			}
			blob.Decls[i] = ref
		}
	}
	if program.Meta != nil {
		blob.Meta = make(map[string]*coreFlatDeclMeta, len(program.Meta))
		keys := make([]string, 0, len(program.Meta))
		for k := range program.Meta {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			m := program.Meta[k]
			if m == nil {
				continue
			}
			fm := &coreFlatDeclMeta{
				Name:        m.Name,
				IsExport:    m.IsExport,
				IsPure:      m.IsPure,
				SID:         m.SID,
				VerifyDepth: m.VerifyDepth,
				VariantOf:   m.VariantOf,
				ShowResidue: m.ShowResidue,
			}
			if m.Contracts != nil {
				fm.Contracts = make([]coreFlatContract, len(m.Contracts))
				for i, c := range m.Contracts {
					if c == nil {
						continue
					}
					ref, err := e.encodeExpr(c.Expr)
					if err != nil {
						return nil, fmt.Errorf("meta %s contract %d: %w", k, i, err)
					}
					fm.Contracts[i] = coreFlatContract{
						Kind:     c.Kind,
						Expr:     ref,
						Message:  c.Message,
						Location: c.Location,
					}
				}
			}
			blob.Meta[k] = fm
		}
	}
	blob.Exprs = e.exprs
	blob.Patterns = e.patterns
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(&blob); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type coreFlatEncoder struct {
	exprs    []coreFlatExpr
	patterns []coreFlatPattern
}

func (e *coreFlatEncoder) pushExpr(node coreFlatExpr) int32 {
	e.exprs = append(e.exprs, node)
	return int32(len(e.exprs))
}

func (e *coreFlatEncoder) pushPattern(node coreFlatPattern) int32 {
	e.patterns = append(e.patterns, node)
	return int32(len(e.patterns))
}

func (e *coreFlatEncoder) encodeExprs(xs []core.CoreExpr) ([]int32, error) {
	if len(xs) == 0 {
		return nil, nil
	}
	out := make([]int32, len(xs))
	for i, x := range xs {
		ref, err := e.encodeExpr(x)
		if err != nil {
			return nil, err
		}
		out[i] = ref
	}
	return out, nil
}

func (e *coreFlatEncoder) encodeExprMap(m map[string]core.CoreExpr) ([]string, []int32, uint8, error) {
	if m == nil {
		return nil, nil, 0, nil
	}
	if len(m) == 0 {
		return nil, nil, ceFlagEmptyMap, nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	kids := make([]int32, len(keys))
	for i, k := range keys {
		ref, err := e.encodeExpr(m[k])
		if err != nil {
			return nil, nil, 0, err
		}
		kids[i] = ref
	}
	return keys, kids, 0, nil
}

func (e *coreFlatEncoder) encodeExpr(expr core.CoreExpr) (int32, error) {
	if expr == nil {
		return 0, nil
	}
	if v := reflect.ValueOf(expr); v.Kind() == reflect.Pointer && v.IsNil() {
		return 0, fmt.Errorf("cannot encode nil %T held in a core.CoreExpr", expr)
	}
	// Flatten right-recursive *core.Let chains iteratively so deeply nested
	// ANF tables never consume O(D) Go stack frames.
	if firstLet, ok := expr.(*core.Let); ok {
		var slots []int32
		cur := firstLet
		var tailRef int32
		for {
			valRef, err := e.encodeExpr(cur.Value)
			if err != nil {
				return 0, err
			}
			idx := e.pushExpr(coreFlatExpr{
				Tag:  ceTagLet,
				Node: cur.CoreNode,
				Name: cur.Name,
				A:    valRef,
			})
			slots = append(slots, idx)
			nextLet, isLet := cur.Body.(*core.Let)
			if !isLet || nextLet == nil {
				tailRef, err = e.encodeExpr(cur.Body)
				if err != nil {
					return 0, err
				}
				break
			}
			cur = nextLet
		}
		next := tailRef
		for i := len(slots) - 1; i >= 0; i-- {
			e.exprs[slots[i]-1].B = next
			next = slots[i]
		}
		return slots[0], nil
	}
	switch x := expr.(type) {
	case *core.Var:
		return e.pushExpr(coreFlatExpr{Tag: ceTagVar, Node: x.CoreNode, Name: x.Name}), nil
	case *core.VarGlobal:
		return e.pushExpr(coreFlatExpr{Tag: ceTagVarGlobal, Node: x.CoreNode, Module: x.Ref.Module, Name: x.Ref.Name}), nil
	case *core.Lit:
		return e.pushExpr(coreFlatExpr{Tag: ceTagLit, Node: x.CoreNode, LitKind: x.Kind, LitVal: x.Value}), nil
	case *core.Lambda:
		body, err := e.encodeExpr(x.Body)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagLambda, Node: x.CoreNode, Params: x.Params, A: body}), nil
	case *core.LetRec:
		recs := make([]coreFlatRecBinding, len(x.Bindings))
		for i, b := range x.Bindings {
			ref, err := e.encodeExpr(b.Value)
			if err != nil {
				return 0, err
			}
			recs[i] = coreFlatRecBinding{Name: b.Name, Value: ref}
		}
		body, err := e.encodeExpr(x.Body)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagLetRec, Node: x.CoreNode, Recs: recs, A: body}), nil
	case *core.App:
		fn, err := e.encodeExpr(x.Func)
		if err != nil {
			return 0, err
		}
		args, err := e.encodeExprs(x.Args)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagApp, Node: x.CoreNode, Name: x.TraceRedact, A: fn, Kids: args}), nil
	case *core.If:
		cond, err := e.encodeExpr(x.Cond)
		if err != nil {
			return 0, err
		}
		thenRef, err := e.encodeExpr(x.Then)
		if err != nil {
			return 0, err
		}
		elseRef, err := e.encodeExpr(x.Else)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagIf, Node: x.CoreNode, A: cond, B: thenRef, C: elseRef}), nil
	case *core.Match:
		scrut, err := e.encodeExpr(x.Scrutinee)
		if err != nil {
			return 0, err
		}
		arms := make([]coreFlatArm, len(x.Arms))
		for i, arm := range x.Arms {
			pat, err := e.encodePattern(arm.Pattern)
			if err != nil {
				return 0, err
			}
			guard, err := e.encodeExpr(arm.Guard)
			if err != nil {
				return 0, err
			}
			body, err := e.encodeExpr(arm.Body)
			if err != nil {
				return 0, err
			}
			arms[i] = coreFlatArm{Pattern: pat, Guard: guard, Body: body}
		}
		var flags uint8
		if x.Exhaustive {
			flags |= ceFlagExhaustive
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagMatch, Flags: flags, Node: x.CoreNode, A: scrut, Arms: arms}), nil
	case *core.BinOp:
		left, err := e.encodeExpr(x.Left)
		if err != nil {
			return 0, err
		}
		right, err := e.encodeExpr(x.Right)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagBinOp, Node: x.CoreNode, Name: x.Op, A: left, B: right}), nil
	case *core.UnOp:
		op, err := e.encodeExpr(x.Operand)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagUnOp, Node: x.CoreNode, Name: x.Op, A: op}), nil
	case *core.Record:
		keys, kids, flags, err := e.encodeExprMap(x.Fields)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagRecord, Flags: flags, Node: x.CoreNode, Keys: keys, Kids: kids}), nil
	case *core.RecordAccess:
		rec, err := e.encodeExpr(x.Record)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagRecordAccess, Node: x.CoreNode, Name: x.Field, A: rec}), nil
	case *core.RecordUpdate:
		base, err := e.encodeExpr(x.Base)
		if err != nil {
			return 0, err
		}
		keys, kids, flags, err := e.encodeExprMap(x.Updates)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagRecordUpdate, Flags: flags, Node: x.CoreNode, A: base, Keys: keys, Kids: kids}), nil
	case *core.List:
		elems, err := e.encodeExprs(x.Elements)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagList, Node: x.CoreNode, Kids: elems}), nil
	case *core.Array:
		elems, err := e.encodeExprs(x.Elements)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagArray, Node: x.CoreNode, Kids: elems}), nil
	case *core.Tuple:
		elems, err := e.encodeExprs(x.Elements)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagTuple, Node: x.CoreNode, Kids: elems}), nil
	case *core.Intrinsic:
		args, err := e.encodeExprs(x.Args)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagIntrinsic, Node: x.CoreNode, Op: x.Op, Kids: args}), nil
	case *core.DictAbs:
		body, err := e.encodeExpr(x.Body)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagDictAbs, Node: x.CoreNode, DictParams: x.Params, A: body}), nil
	case *core.DictApp:
		dict, err := e.encodeExpr(x.Dict)
		if err != nil {
			return 0, err
		}
		args, err := e.encodeExprs(x.Args)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagDictApp, Node: x.CoreNode, Name: x.Method, A: dict, Kids: args}), nil
	case *core.DictRef:
		return e.pushExpr(coreFlatExpr{Tag: ceTagDictRef, Node: x.CoreNode, Module: x.ClassName, Name: x.TypeName}), nil
	case *core.Forall:
		lo, err := e.encodeExpr(x.Lo)
		if err != nil {
			return 0, err
		}
		hi, err := e.encodeExpr(x.Hi)
		if err != nil {
			return 0, err
		}
		body, err := e.encodeExpr(x.Body)
		if err != nil {
			return 0, err
		}
		return e.pushExpr(coreFlatExpr{Tag: ceTagForall, Node: x.CoreNode, Name: x.Var, A: lo, B: hi, C: body}), nil
	default:
		return 0, fmt.Errorf("unsupported core.CoreExpr type %T", expr)
	}
}

func (e *coreFlatEncoder) encodePatterns(ps []core.CorePattern) ([]int32, error) {
	if len(ps) == 0 {
		return nil, nil
	}
	out := make([]int32, len(ps))
	for i, p := range ps {
		ref, err := e.encodePattern(p)
		if err != nil {
			return nil, err
		}
		out[i] = ref
	}
	return out, nil
}

func (e *coreFlatEncoder) encodePattern(pat core.CorePattern) (int32, error) {
	if pat == nil {
		return 0, nil
	}
	if v := reflect.ValueOf(pat); v.Kind() == reflect.Pointer && v.IsNil() {
		return 0, fmt.Errorf("cannot encode nil %T held in a core.CorePattern", pat)
	}
	switch p := pat.(type) {
	case *core.VarPattern:
		return e.pushPattern(coreFlatPattern{Tag: cpTagVar, Name: p.Name}), nil
	case *core.LitPattern:
		return e.pushPattern(coreFlatPattern{Tag: cpTagLit, LitVal: p.Value}), nil
	case *core.ConstructorPattern:
		args, err := e.encodePatterns(p.Args)
		if err != nil {
			return 0, err
		}
		return e.pushPattern(coreFlatPattern{
			Tag:        cpTagConstructor,
			Name:       p.Name,
			TypeName:   p.TypeName,
			TypeModule: p.TypeModule,
			Pos:        p.Pos,
			Kids:       args,
		}), nil
	case *core.ListPattern:
		elems, err := e.encodePatterns(p.Elements)
		if err != nil {
			return 0, err
		}
		var flags uint8
		var tail int32
		if p.Tail != nil {
			flags |= cpFlagHasTail
			tail, err = e.encodePattern(*p.Tail)
			if err != nil {
				return 0, err
			}
		}
		return e.pushPattern(coreFlatPattern{Tag: cpTagList, Flags: flags, Kids: elems, Tail: tail}), nil
	case *core.RecordPattern:
		var flags uint8
		if p.Rest {
			flags |= cpFlagRest
		}
		var keys []string
		var kids []int32
		if p.Fields != nil {
			if len(p.Fields) == 0 {
				flags |= ceFlagEmptyMap
			} else {
				keys = make([]string, 0, len(p.Fields))
				for k := range p.Fields {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				kids = make([]int32, len(keys))
				for i, k := range keys {
					ref, err := e.encodePattern(p.Fields[k])
					if err != nil {
						return 0, err
					}
					kids[i] = ref
				}
			}
		}
		return e.pushPattern(coreFlatPattern{Tag: cpTagRecord, Flags: flags, Keys: keys, Kids: kids}), nil
	case *core.WildcardPattern:
		return e.pushPattern(coreFlatPattern{Tag: cpTagWildcard}), nil
	case *core.TuplePattern:
		elems, err := e.encodePatterns(p.Elements)
		if err != nil {
			return 0, err
		}
		return e.pushPattern(coreFlatPattern{Tag: cpTagTuple, Kids: elems}), nil
	default:
		return 0, fmt.Errorf("unsupported core.CorePattern type %T", pat)
	}
}
