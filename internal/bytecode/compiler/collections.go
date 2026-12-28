package compiler

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// recordTypeInfo stores per-record-type metadata: the canonical
// alphabetically-sorted field-name list. Used for both record literals
// (to compute the local-constant-index sequence after MAKE_RECORD) and
// field accesses (to translate field name → sorted index).
//
// ambiguous marks a name declared more than once with different field sets
// (two modules each defining `Point`): the compiler cannot tell which one a
// receiver is, so accesses through that name resolve by name at runtime.
type recordTypeInfo struct {
	sortedFields []string
	ambiguous    bool
}

// registerRecordType records a declared record's sorted field list. A name
// declared again with a different field set (two modules each defining
// `Point`) becomes ambiguous: no static slot is ever taken from it.
func registerRecordType(recordTypes map[string]recordTypeInfo, name string, sortedFields []string) {
	if prev, ok := recordTypes[name]; ok {
		if prev.ambiguous || !slices.Equal(prev.sortedFields, sortedFields) {
			recordTypes[name] = recordTypeInfo{ambiguous: true}
		}
		return
	}
	recordTypes[name] = recordTypeInfo{sortedFields: sortedFields}
}

// resolveRecordAliases registers each alias (`type P = V`) that names a
// record type — directly or through a chain of aliases — under the alias's
// own name. A cycle, a dangling target or a name already declared as
// something else leaves the alias unregistered, so accesses through it
// resolve by name at runtime.
func resolveRecordAliases(recordTypes map[string]recordTypeInfo, aliases map[string]string) {
	for alias := range aliases {
		target := aliases[alias]
		seen := map[string]bool{alias: true}
		for {
			if _, isAlias := aliases[target]; !isAlias || seen[target] {
				break
			}
			seen[target] = true
			target = aliases[target]
		}
		info, ok := recordTypes[target]
		if !ok {
			continue
		}
		if prev, clash := recordTypes[alias]; clash && (prev.ambiguous || !slices.Equal(prev.sortedFields, info.sortedFields)) {
			info = recordTypeInfo{ambiguous: true}
		}
		recordTypes[alias] = info
	}
}

// adtTypeInfo stores per-ADT metadata: the source-order tag → integer ordinal
// mapping. Tag ordinals are stable per type and shared between constructors
// and switch cases.
type adtTypeInfo struct {
	tagOrdinal map[string]int // tag name → ordinal
	tagFields  map[string]int // tag name → field arity
	ambiguous  bool           // true when multiple modules declare this bare name
	typ        *bytecode.ADTType
}

// --- ListLit / TupleLit / Cons ----------------------------------------------

func (fc *funcCompiler) compileListLit(e stmt.ListLit) (uint8, error) {
	n := len(e.Elems)
	if n == 0 {
		// Empty list — allocate a fresh register and emit MAKE_LIST with count=0.
		// MAKE_LIST reads from registers [B, B+C); for C=0 we don't need any
		// source registers, so B can be 0.
		dst, err := fc.regs.allocTemp()
		if err != nil {
			return 0, err
		}
		fc.emit(bytecode.EncodeABC(bytecode.OpMakeList, dst, 0, 0))
		return dst, nil
	}
	if n > listLitChunk {
		if fc.allPureListElems(e.Elems) {
			return fc.compileConsListLit(e)
		}
		return fc.compileChunkedListLit(e)
	}
	base, err := fc.regs.allocContig(n)
	if err != nil {
		return 0, err
	}
	for i, el := range e.Elems {
		if err := fc.compileExprIntoSlot(el, base+uint8(i)); err != nil {
			return 0, err
		}
	}
	// Free elem regs first so the dest can reuse one.
	fc.regs.freeContig(base, n)
	dst, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpMakeList, dst, base, uint8(n)))
	return dst, nil
}

// listLitChunk bounds the contiguous register block one MAKE_LIST needs. A
// literal of n elements used to need n contiguous registers, so anything near
// 256 (or smaller, with live registers or fragmented call temps around it)
// made its whole function evaluator-only, which --strict-bytecode reports
// only at run time (#1736, #2310, M-BYTECODE-STRICT-256-REG-CEILING Phase B1).
const listLitChunk = 16

// allPureListElems reports whether every element in elems is a side-effect-free
// constant or local variable reference whose evaluation order is unobservable.
func (fc *funcCompiler) allPureListElems(elems []stmt.Expr) bool {
	for _, el := range elems {
		switch x := el.(type) {
		case stmt.LitInt, stmt.LitFloat, stmt.LitBool, stmt.LitString, stmt.LitUnit:
			continue
		case stmt.VarRef:
			if _, ok := fc.locals.lookup(x.Name); ok {
				continue
			}
			return false
		default:
			return false
		}
	}
	return true
}

// compileConsListLit builds a list literal of pure/atomic elements from right
// to left using O(1) persistent OpCons. It needs only O(1) registers (no
// contiguous block) and O(N) time (#2310).
func (fc *funcCompiler) compileConsListLit(e stmt.ListLit) (uint8, error) {
	acc, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpMakeList, acc, 0, 0))
	for i := len(e.Elems) - 1; i >= 0; i-- {
		el, err := fc.compileExpr(e.Elems[i])
		if err != nil {
			return 0, err
		}
		fc.emit(bytecode.EncodeABC(bytecode.OpCons, acc, el, acc))
		if !fc.isPinned(el) {
			fc.regs.freeTemp(el)
		}
	}
	return acc, nil
}

// compileChunkedListLit builds a long list literal as listLitChunk-element
// MAKE_LISTs joined left to right with _concat_List. Element evaluation order
// is unchanged (left to right), so effects in elements still run in order.
func (fc *funcCompiler) compileChunkedListLit(e stmt.ListLit) (uint8, error) {
	concatIdx, ok := builtinIndex["_concat_List"]
	if !ok {
		return 0, fmt.Errorf("compiler: _concat_List builtin missing from BuiltinTable")
	}
	chunk := func(lo int) stmt.ListLit {
		hi := lo + listLitChunk
		if hi > len(e.Elems) {
			hi = len(e.Elems)
		}
		return stmt.ListLit{ElemType: e.ElemType, Elems: e.Elems[lo:hi]}
	}
	acc, err := fc.compileListLit(chunk(0))
	if err != nil {
		return 0, err
	}
	for lo := listLitChunk; lo < len(e.Elems); lo += listLitChunk {
		part, err := fc.compileListLit(chunk(lo))
		if err != nil {
			return 0, err
		}
		// BUILTIN_CALL reads args from R[block+1..block+2].
		block, err := fc.regs.allocContig(3)
		if err != nil {
			return 0, err
		}
		fc.emit(bytecode.EncodeABC(bytecode.OpMove, block+1, acc, 0))
		fc.emit(bytecode.EncodeABC(bytecode.OpMove, block+2, part, 0))
		fc.regs.freeTemp(acc)
		fc.regs.freeTemp(part)
		fc.emit(bytecode.EncodeABC(bytecode.OpBuiltinCall, block, uint8(concatIdx), 2))
		fc.regs.freeContig(block+1, 2)
		acc = block
	}
	return acc, nil
}

func (fc *funcCompiler) compileTupleLit(e stmt.TupleLit) (uint8, error) {
	n := len(e.Elems)
	if n == 0 {
		return 0, fmt.Errorf("compiler: empty tuple literal")
	}
	base, err := fc.regs.allocContig(n)
	if err != nil {
		return 0, err
	}
	for i, el := range e.Elems {
		if err := fc.compileExprIntoSlot(el, base+uint8(i)); err != nil {
			return 0, err
		}
	}
	fc.regs.freeContig(base, n)
	dst, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpMakeTuple, dst, base, uint8(n)))
	return dst, nil
}

func (fc *funcCompiler) compileCons(e stmt.Cons) (uint8, error) {
	head, err := fc.compileExpr(e.Head)
	if err != nil {
		return 0, err
	}
	tail, err := fc.compileExpr(e.Tail)
	if err != nil {
		return 0, err
	}
	if !fc.isPinned(tail) {
		fc.regs.freeTemp(tail)
	}
	if !fc.isPinned(head) {
		fc.regs.freeTemp(head)
	}
	dst, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpCons, dst, head, tail))
	return dst, nil
}

// --- RecordLit / FieldAccess / RecordUpdate ---------------------------------

func (fc *funcCompiler) compileRecordLit(e stmt.RecordLit) (uint8, error) {
	n := len(e.Fields)
	if n == 0 {
		return 0, fmt.Errorf("compiler: empty record literal")
	}

	sf := sortedFields(e.Fields)

	// Allocate contiguous register block for the values, then compile each
	// value into its target slot.
	base, err := fc.regs.allocContig(n)
	if err != nil {
		return 0, err
	}
	for i, f := range sf {
		if err := fc.compileExprIntoSlot(f.Value, base+uint8(i)); err != nil {
			return 0, err
		}
	}

	// Pre-register the field-name string constants.
	nameConstIdx := make([]uint16, n)
	for i, f := range sf {
		idx, err := fc.addLocalConst(bytecode.NewString(f.Name))
		if err != nil {
			return 0, err
		}
		nameConstIdx[i] = idx
	}

	fc.regs.freeContig(base, n)
	dst, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpMakeRecord, dst, base, uint8(n)))
	// Pseudo-LOAD_CONST instructions for each field name.
	for _, ci := range nameConstIdx {
		fc.emit(bytecode.EncodeABx(bytecode.OpLoadConst, 0, ci))
	}
	return dst, nil
}

// sortedFields returns fields in the order a record value keeps them: by name.
func sortedFields(fields []stmt.FieldInit) []stmt.FieldInit {
	sorted := slices.Clone(fields)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	return sorted
}

// fieldIndex returns the position of the field e reads, or -1 when only the
// running program knows it.
func (fc *funcCompiler) fieldIndex(e stmt.FieldAccess) int {
	// Tuple field access: lower pass emits FieldAccess with names "_0", "_1",
	// etc. when destructuring tuples. The index is read literally from the
	// suffix — no sorting because tuples are positional.
	if suffix, ok := strings.CutPrefix(e.Field, "_"); ok {
		if n, err := strconv.Atoi(suffix); err == nil {
			return n
		}
	}
	return fc.lookupFieldIndex(e.Field, e.KnownFields, e.RecordType)
}

func (fc *funcCompiler) compileFieldAccess(e stmt.FieldAccess) (uint8, error) {
	rec, err := fc.compileExpr(e.Record)
	if err != nil {
		return 0, err
	}

	idx := fc.fieldIndex(e)
	if idx < 0 {
		// Static field index resolution failed — fall back to runtime name
		// lookup via the _record_get builtin. This handles row-polymorphic
		// records and anonymous records whose full field set wasn't known
		// at lower time (M-BYTECODE-MULTIMODULE M3).
		return fc.compileFieldAccessByName(rec, e.Field)
	}
	if idx > 255 {
		return 0, limitErrorf("field index %d exceeds 255", idx)
	}

	if !fc.isPinned(rec) {
		fc.regs.freeTemp(rec)
	}
	dst, err := fc.regs.allocTemp()
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpGetField, dst, rec, uint8(idx)))
	return dst, nil
}

// compileFieldAccessByName emits an OpBuiltinCall to _record_get with the
// record (already materialized in recReg) and the field name as a string
// constant. Used when static field index resolution fails.
func (fc *funcCompiler) compileFieldAccessByName(recReg uint8, field string) (uint8, error) {
	builtinIdx, ok := builtinIndex["_record_get"]
	if !ok {
		return 0, fmt.Errorf("compiler: _record_get builtin missing from BuiltinTable")
	}
	// Allocate a contiguous [dst, rec, name] block. We can't reuse recReg
	// directly because it may not be adjacent to the name register.
	block, err := fc.regs.allocContig(3)
	if err != nil {
		return 0, err
	}
	// Copy rec into block+1.
	fc.emit(bytecode.EncodeABC(bytecode.OpMove, block+1, recReg, 0))
	if !fc.isPinned(recReg) {
		fc.regs.freeTemp(recReg)
	}
	// Load field name constant into block+2.
	nameIdx, err := fc.addLocalConst(bytecode.NewString(field))
	if err != nil {
		return 0, err
	}
	fc.emit(bytecode.EncodeABx(bytecode.OpLoadConst, block+2, nameIdx))
	// BUILTIN_CALL dst=block, idx=_record_get, argc=2.
	fc.emit(bytecode.EncodeABC(bytecode.OpBuiltinCall, block, uint8(builtinIdx), 2))
	// Free the two arg slots; result lives in `block`.
	fc.regs.freeContig(block+1, 2)
	return block, nil
}

// compileRecordUpdateByName compiles `{base | f1: v1, ...}` whose base type
// is not statically known to OpUpdateRecord. The opcode copies the runtime
// base shape and applies every override by name, matching evalCoreRecordUpdate
// without guessing a registered record type (ailang#1354, #1355).
func (fc *funcCompiler) compileRecordUpdateByName(e stmt.RecordUpdate) (uint8, error) {
	baseReg, err := fc.compileExpr(e.Base)
	if err != nil {
		return 0, err
	}
	if len(e.Fields) > 255 {
		return 0, limitErrorf("record update with %d fields exceeds 255", len(e.Fields))
	}
	block, err := fc.regs.allocContig(len(e.Fields) + 1)
	if err != nil {
		return 0, err
	}
	nameConstIdx := make([]uint16, len(e.Fields))
	for i, f := range e.Fields {
		if err := fc.compileExprIntoSlot(f.Value, block+uint8(i+1)); err != nil {
			return 0, err
		}
		nameConstIdx[i], err = fc.addLocalConst(bytecode.NewString(f.Name))
		if err != nil {
			return 0, err
		}
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpUpdateRecord, block, baseReg, uint8(len(e.Fields))))
	for _, nameIdx := range nameConstIdx {
		fc.emit(bytecode.EncodeABx(bytecode.OpLoadConst, 0, nameIdx))
	}
	if !fc.isPinned(baseReg) {
		fc.regs.freeTemp(baseReg)
	}
	fc.regs.freeContig(block+1, len(e.Fields))
	return block, nil
}

// resolveRecordFields returns the sorted field list of a receiver's record
// type, or nil when the type is not statically known. Sources, in order:
//  1. knownFields — the receiver's inferred field set from the lower pass
//     (anonymous / row-polymorphic records, M-BYTECODE-MULTIMODULE M3).
//  2. recordType — the receiver's declared type name, looked up exactly in
//     the TypeDecl table (named records such as `v: V`).
//
// There is deliberately no third source. Guessing the type from any
// registered record that merely contains the field name picked another
// type's slot whenever two records shared a field name, and did so in Go
// map order, so codegen changed from run to run (ailang#1354, #1355).
func (fc *funcCompiler) resolveRecordFields(knownFields []string, recordType string) []string {
	if len(knownFields) > 0 {
		return knownFields
	}
	if recordType != "" {
		if info, ok := fc.in.recordTypes[recordType]; ok && !info.ambiguous {
			return info.sortedFields
		}
	}
	return nil
}

// lookupFieldIndex resolves a field access to its alphabetical index in the
// receiver's sorted field list, or -1 when the receiver's type is not
// statically known — the caller then reads the field by name at runtime.
func (fc *funcCompiler) lookupFieldIndex(name string, knownFields []string, recordType string) int {
	for i, f := range fc.resolveRecordFields(knownFields, recordType) {
		if f == name {
			return i
		}
	}
	return -1
}

func (fc *funcCompiler) compileRecordUpdate(e stmt.RecordUpdate) (uint8, error) {
	// Always lower record updates to OpUpdateRecord, which clones the base
	// record at runtime and patches only the updated fields. This allocates
	// len(e.Fields)+1 contiguous registers instead of len(recordType), so
	// updating 1–2 fields of a wide (e.g. 38-field) record no longer needs a
	// 38-register contiguous block and preserves immutability of the base.
	return fc.compileRecordUpdateByName(e)
}

// --- ADT constructor --------------------------------------------------------

// constructorOf returns the number of the constructor e uses and the image's
// index of its data type. The type names the constructor for show (#1453) and
// the type for the evaluator bridge.
func (fc *funcCompiler) constructorOf(e stmt.ADTConstructor) (tag, typeIdx int, err error) {
	info, err := fc.adtInfo(e.TypeModule, e.TypeName, "constructor "+e.Tag)
	if err != nil {
		return 0, 0, err
	}
	tag, ok := info.tagOrdinal[e.Tag]
	if !ok {
		return 0, 0, fmt.Errorf("compiler: unknown ADT tag %s.%s", adtKey(e.TypeModule, e.TypeName), e.Tag)
	}
	typ := info.typ
	if typ.Module == "" && e.TypeModule != "" {
		// Single-file mode: the declaration has no module, the constructor does.
		typ = bytecode.NewADTType(e.TypeModule, typ.Name, typ.Ctors...)
	}
	return tag, fc.img.AddADTType(typ), nil
}

func (fc *funcCompiler) compileADTConstructor(e stmt.ADTConstructor) (uint8, error) {
	tag, typeIdx, err := fc.constructorOf(e)
	if err != nil {
		return 0, err
	}
	if tag > 255 {
		return 0, limitErrorf("ADT tag ordinal %d exceeds 255", tag)
	}
	n := len(e.Args)
	if n > 255 {
		return 0, limitErrorf("ADT constructor with %d fields exceeds 255", n)
	}

	// MAKE_ADT layout: A=dst, B=tag, C=count, fields read from R[A+1..A+C].
	// So we need to allocate dst followed by n contiguous regs for fields.
	block, err := fc.regs.allocContig(n + 1)
	if err != nil {
		return 0, err
	}
	dst := block
	for i, arg := range e.Args {
		if err := fc.compileExprIntoSlot(arg, dst+uint8(i+1)); err != nil {
			return 0, err
		}
	}
	// The type rides in the ADT_TYPE word after MAKE_ADT.
	if typeIdx > 0xFFFF {
		return 0, limitErrorf("more than %d data types", 0xFFFF)
	}
	fc.emit(bytecode.EncodeABC(bytecode.OpMakeADT, dst, uint8(tag), uint8(n)))
	fc.emit(bytecode.EncodeABx(bytecode.OpADTType, 0, uint16(typeIdx)))
	// Free the field regs but keep dst alive.
	if n > 0 {
		fc.regs.freeContig(dst+1, n)
	}
	return dst, nil
}
