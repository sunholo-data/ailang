package builtins

import (
	"encoding/xml"
	"sync"

	"github.com/sunholo-data/ailang/internal/eval"
)

const (
	xmlElemSlabSize = 64
	xmlTextSlabSize = 64
	xmlAttrSlabSize = 64
	xmlListSlabSize = 64
	xmlValChunkSize = 512

	xmlStrCacheBuckets  = 256
	xmlAttrCacheBuckets = 512
	xmlTextCacheBuckets = 256
	xmlElemCacheBuckets = 512
	xmlQNameCacheSlots  = 256
	xmlMaxCacheStrLen   = 128
)

// xmlEmptyList is a shared immutable empty ListValue.
// Safe to share because AILANG lists are immutable and eval.ListValue.Cons
// always allocates a new buffer when prep is nil.
var xmlEmptyList = &eval.ListValue{Elements: nil}

type xmlElemNode struct {
	tv     eval.TaggedValue
	fields [3]eval.Value
}

type xmlTextNode struct {
	tv     eval.TaggedValue
	fields [1]eval.Value
}

type xmlStrCacheSlot struct {
	key string
	val *eval.StringValue
}

type xmlAttrCacheSlot struct {
	name  string
	value string
	rec   eval.Value
}

type xmlQNameCacheSlot struct {
	pm    *prefixMap
	space string
	local string
	val   string
}

type xmlTextCacheSlot struct {
	key string
	val *eval.TaggedValue
}

type xmlElemCacheSlot struct {
	hash uint64
	node *eval.TaggedValue
}

type xmlRawAttr struct {
	name  string
	value string
}

type xmlScratch struct {
	childStack     []eval.Value
	childHashStack []uint64
	attrStack      []eval.Value
	attrHashStack  []uint64
	rawAttrs       []xmlRawAttr
	tagStack       []string
	preserveStack  []bool
	unescapeBuf    []byte
	nsURIs         map[string]string // prefix -> URI for duplicate-prefix detection
	uriToPrefix    map[string]string // URI -> first non-empty prefix seen

	strCache   [xmlStrCacheBuckets][2]xmlStrCacheSlot
	strToggle  [xmlStrCacheBuckets]uint8
	attrCache  [xmlAttrCacheBuckets][2]xmlAttrCacheSlot
	attrToggle [xmlAttrCacheBuckets]uint8
	textCache  [xmlTextCacheBuckets][2]xmlTextCacheSlot
	textToggle [xmlTextCacheBuckets]uint8
	elemCache  [xmlElemCacheBuckets][2]xmlElemCacheSlot
	elemToggle [xmlElemCacheBuckets]uint8
	qnameCache [xmlQNameCacheSlots]xmlQNameCacheSlot
}

var xmlScratchPool = sync.Pool{
	New: func() any {
		return &xmlScratch{
			childStack:     make([]eval.Value, 0, 64),
			childHashStack: make([]uint64, 0, 64),
			attrStack:      make([]eval.Value, 0, 32),
			attrHashStack:  make([]uint64, 0, 32),
			rawAttrs:       make([]xmlRawAttr, 0, 8),
			tagStack:       make([]string, 0, 32),
			preserveStack:  make([]bool, 0, 32),
		}
	},
}

func acquireXmlScratch() *xmlScratch {
	s := xmlScratchPool.Get().(*xmlScratch)
	s.childStack = s.childStack[:0]
	s.childHashStack = s.childHashStack[:0]
	s.attrStack = s.attrStack[:0]
	s.attrHashStack = s.attrHashStack[:0]
	s.rawAttrs = s.rawAttrs[:0]
	s.tagStack = s.tagStack[:0]
	s.preserveStack = s.preserveStack[:0]
	s.unescapeBuf = s.unescapeBuf[:0]
	if len(s.nsURIs) > 0 {
		clear(s.nsURIs)
	}
	if len(s.uriToPrefix) > 0 {
		clear(s.uriToPrefix)
	}
	return s
}

func releaseXmlScratch(s *xmlScratch) {
	// Clear references so pooled scratch never retains AST nodes or input strings.
	clear(s.childStack)
	clear(s.attrStack)
	clear(s.rawAttrs)
	clear(s.tagStack)
	clear(s.strCache[:])
	clear(s.strToggle[:])
	clear(s.attrCache[:])
	clear(s.attrToggle[:])
	clear(s.textCache[:])
	clear(s.textToggle[:])
	clear(s.elemCache[:])
	clear(s.elemToggle[:])
	clear(s.qnameCache[:])
	s.childStack = s.childStack[:0]
	s.childHashStack = s.childHashStack[:0]
	s.attrStack = s.attrStack[:0]
	s.attrHashStack = s.attrHashStack[:0]
	s.rawAttrs = s.rawAttrs[:0]
	s.tagStack = s.tagStack[:0]
	s.preserveStack = s.preserveStack[:0]
	s.unescapeBuf = s.unescapeBuf[:0]
	if len(s.nsURIs) > 0 {
		clear(s.nsURIs)
	}
	if len(s.uriToPrefix) > 0 {
		clear(s.uriToPrefix)
	}
	xmlScratchPool.Put(s)
}

func xmlHashString(s string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

func xmlHashPair(a, b string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(a); i++ {
		h ^= uint64(a[i])
		h *= 1099511628211
	}
	h ^= 0xff
	h *= 1099511628211
	for i := 0; i < len(b); i++ {
		h ^= uint64(b[i])
		h *= 1099511628211
	}
	return h
}

// xmlParseArena reduces per-node and per-attribute heap allocations during a
// single XML parse while producing 100% identical eval.Value trees.
type xmlParseArena struct {
	elemSlabs []xmlElemNode
	elemIdx   int

	textSlabs []xmlTextNode
	textIdx   int

	listSlabs []eval.ListValue
	listIdx   int

	attrRecSlabs []eval.RecordValue
	attrRecIdx   int

	strSlabs []eval.StringValue
	strIdx   int

	valChunk []eval.Value
	valIdx   int

	scratch *xmlScratch
}

func newXmlParseArena() *xmlParseArena {
	return &xmlParseArena{
		scratch: acquireXmlScratch(),
	}
}

func (a *xmlParseArena) release() {
	if a.scratch != nil {
		releaseXmlScratch(a.scratch)
		a.scratch = nil
	}
}

// xmlScanArena is the one arena that a scan shares between all its matches,
// made at the first match. An arena per match cost 28 KB and a clear of the
// scratch caches each time, which made parseElements on many small elements 4x
// slower.
type xmlScanArena struct{ arena *xmlParseArena }

func (s *xmlScanArena) get() *xmlParseArena {
	if s.arena == nil {
		s.arena = newXmlParseArena()
	}
	return s.arena
}

func (s *xmlScanArena) release() {
	if s.arena != nil {
		s.arena.release()
	}
}

func (a *xmlParseArena) nextElemNode() *xmlElemNode {
	if a.elemIdx >= len(a.elemSlabs) {
		a.elemSlabs = make([]xmlElemNode, xmlElemSlabSize)
		a.elemIdx = 0
	}
	s := &a.elemSlabs[a.elemIdx]
	a.elemIdx++
	return s
}

func (a *xmlParseArena) nextTextNode() *xmlTextNode {
	if a.textIdx >= len(a.textSlabs) {
		a.textSlabs = make([]xmlTextNode, xmlTextSlabSize)
		a.textIdx = 0
	}
	s := &a.textSlabs[a.textIdx]
	a.textIdx++
	return s
}

func (a *xmlParseArena) nextListValue(elems []eval.Value) *eval.ListValue {
	if len(elems) == 0 {
		return xmlEmptyList
	}
	if a.listIdx >= len(a.listSlabs) {
		a.listSlabs = make([]eval.ListValue, xmlListSlabSize)
		a.listIdx = 0
	}
	lv := &a.listSlabs[a.listIdx]
	a.listIdx++
	lv.Elements = elems
	return lv
}

func (a *xmlParseArena) nextAttrRecord() *eval.RecordValue {
	if a.attrRecIdx >= len(a.attrRecSlabs) {
		a.attrRecSlabs = make([]eval.RecordValue, xmlAttrSlabSize)
		a.attrRecIdx = 0
	}
	rv := &a.attrRecSlabs[a.attrRecIdx]
	a.attrRecIdx++
	return rv
}

func (a *xmlParseArena) nextStringValue(s string) *eval.StringValue {
	if a.strIdx >= len(a.strSlabs) {
		a.strSlabs = make([]eval.StringValue, xmlTextSlabSize)
		a.strIdx = 0
	}
	sv := &a.strSlabs[a.strIdx]
	a.strIdx++
	sv.Value = s
	return sv
}

func (a *xmlParseArena) allocValues(n int) []eval.Value {
	if n == 0 {
		return nil
	}
	if n > xmlValChunkSize/2 {
		return make([]eval.Value, n)
	}
	if a.valIdx+n > len(a.valChunk) {
		a.valChunk = make([]eval.Value, xmlValChunkSize)
		a.valIdx = 0
	}
	start := a.valIdx
	end := start + n
	a.valIdx = end
	return a.valChunk[start:end:end]
}

func (a *xmlParseArena) copyValues(src []eval.Value) []eval.Value {
	if len(src) == 0 {
		return nil
	}
	dst := a.allocValues(len(src))
	copy(dst, src)
	return dst
}

func (a *xmlParseArena) internString(s string) *eval.StringValue {
	if len(s) > xmlMaxCacheStrLen {
		return a.nextStringValue(s)
	}
	sc := a.scratch
	b := xmlHashString(s) & (xmlStrCacheBuckets - 1)
	if sc.strCache[b][0].val != nil && sc.strCache[b][0].key == s {
		return sc.strCache[b][0].val
	}
	if sc.strCache[b][1].val != nil && sc.strCache[b][1].key == s {
		return sc.strCache[b][1].val
	}
	sv := a.nextStringValue(s)
	way := sc.strToggle[b] & 1
	sc.strCache[b][way] = xmlStrCacheSlot{key: s, val: sv}
	sc.strToggle[b] = way ^ 1
	return sv
}

func (a *xmlParseArena) makeElement(tag string, attrs []eval.Value, children []eval.Value) eval.Value {
	s := a.nextElemNode()
	s.fields[0] = a.internString(tag)
	s.fields[1] = a.nextListValue(attrs)
	s.fields[2] = a.nextListValue(children)
	s.tv.ModulePath = "std/xml"
	s.tv.TypeName = "XmlNode"
	s.tv.CtorName = "Element"
	s.tv.Fields = s.fields[:]
	return &s.tv
}

// xmlElemHashPrecomp combines precomputed tag, attribute, and child hashes
// without doing any Go map lookups or re-hashing strings.
func xmlElemHashPrecomp(tag string, attrHashes []uint64, childHashes []uint64) uint64 {
	h := xmlHashString(tag)
	h ^= uint64(len(attrHashes)) * 0x9e3779b97f4a7c15
	h *= 1099511628211
	for _, ah := range attrHashes {
		h ^= ah
		h *= 1099511628211
	}
	h ^= uint64(len(childHashes)) * 0xbf58476d1ce4e5b9
	h *= 1099511628211
	for _, ch := range childHashes {
		h ^= ch
		h *= 1099511628211
	}
	return h
}

func xmlElemMatches(node *eval.TaggedValue, tag string, attrs []eval.Value, children []eval.Value) bool {
	if sv, ok := node.Fields[0].(*eval.StringValue); !ok || sv.Value != tag {
		return false
	}
	ea, ok := node.Fields[1].(*eval.ListValue)
	if !ok || len(ea.Elements) != len(attrs) {
		return false
	}
	for i := range attrs {
		if ea.Elements[i] != attrs[i] {
			return false
		}
	}
	ec, ok := node.Fields[2].(*eval.ListValue)
	if !ok || len(ec.Elements) != len(children) {
		return false
	}
	for i := range children {
		if ec.Elements[i] != children[i] {
			return false
		}
	}
	return true
}

// makeElementFromScratch hash-conses identical immutable Element subtrees before
// copying attrs/children slices out of the reusable scratch stacks.
func (a *xmlParseArena) makeElementFromScratch(tag string, attrs []eval.Value, attrHashes []uint64, children []eval.Value, childHashes []uint64) (eval.Value, uint64) {
	h := xmlElemHashPrecomp(tag, attrHashes, childHashes)
	if len(attrs) <= 8 && len(children) <= 8 {
		sc := a.scratch
		b := h & (xmlElemCacheBuckets - 1)
		if sc.elemCache[b][0].node != nil && sc.elemCache[b][0].hash == h && xmlElemMatches(sc.elemCache[b][0].node, tag, attrs, children) {
			return sc.elemCache[b][0].node, h
		}
		if sc.elemCache[b][1].node != nil && sc.elemCache[b][1].hash == h && xmlElemMatches(sc.elemCache[b][1].node, tag, attrs, children) {
			return sc.elemCache[b][1].node, h
		}
		node := a.makeElement(tag, a.copyValues(attrs), a.copyValues(children)).(*eval.TaggedValue)
		way := sc.elemToggle[b] & 1
		sc.elemCache[b][way] = xmlElemCacheSlot{hash: h, node: node}
		sc.elemToggle[b] = way ^ 1
		return node, h
	}
	return a.makeElement(tag, a.copyValues(attrs), a.copyValues(children)), h
}

func (a *xmlParseArena) makeTextHashed(content string) (eval.Value, uint64) {
	h := xmlHashString(content)
	if len(content) <= xmlMaxCacheStrLen {
		sc := a.scratch
		b := h & (xmlTextCacheBuckets - 1)
		if sc.textCache[b][0].val != nil && sc.textCache[b][0].key == content {
			return sc.textCache[b][0].val, h
		}
		if sc.textCache[b][1].val != nil && sc.textCache[b][1].key == content {
			return sc.textCache[b][1].val, h
		}
		s := a.nextTextNode()
		s.fields[0] = a.internString(content)
		s.tv.ModulePath = "std/xml"
		s.tv.TypeName = "XmlNode"
		s.tv.CtorName = "Text"
		s.tv.Fields = s.fields[:]
		way := sc.textToggle[b] & 1
		sc.textCache[b][way] = xmlTextCacheSlot{key: content, val: &s.tv}
		sc.textToggle[b] = way ^ 1
		return &s.tv, h
	}
	s := a.nextTextNode()
	s.fields[0] = a.nextStringValue(content)
	s.tv.ModulePath = "std/xml"
	s.tv.TypeName = "XmlNode"
	s.tv.CtorName = "Text"
	s.tv.Fields = s.fields[:]
	return &s.tv, h
}

func (a *xmlParseArena) makeText(content string) eval.Value {
	v, _ := a.makeTextHashed(content)
	return v
}

func (a *xmlParseArena) makeCommentHashed(content string) (eval.Value, uint64) {
	h := xmlHashString(content) ^ 0x517cc1b727220a95
	s := a.nextTextNode()
	s.fields[0] = a.internString(content)
	s.tv.ModulePath = "std/xml"
	s.tv.TypeName = "XmlNode"
	s.tv.CtorName = "Comment"
	s.tv.Fields = s.fields[:]
	return &s.tv, h
}

func (a *xmlParseArena) makeComment(content string) eval.Value {
	s := a.nextTextNode()
	s.fields[0] = a.internString(content)
	s.tv.ModulePath = "std/xml"
	s.tv.TypeName = "XmlNode"
	s.tv.CtorName = "Comment"
	s.tv.Fields = s.fields[:]
	return &s.tv
}

func (a *xmlParseArena) makeAttrHashed(name, value string) (eval.Value, uint64) {
	h := xmlHashPair(name, value)
	if len(name) <= xmlMaxCacheStrLen && len(value) <= xmlMaxCacheStrLen {
		sc := a.scratch
		b := h & (xmlAttrCacheBuckets - 1)
		if sc.attrCache[b][0].rec != nil && sc.attrCache[b][0].name == name && sc.attrCache[b][0].value == value {
			return sc.attrCache[b][0].rec, h
		}
		if sc.attrCache[b][1].rec != nil && sc.attrCache[b][1].name == name && sc.attrCache[b][1].value == value {
			return sc.attrCache[b][1].rec, h
		}
		rv := a.nextAttrRecord()
		rv.Fields = map[string]eval.Value{
			"name":  a.internString(name),
			"value": a.internString(value),
		}
		way := sc.attrToggle[b] & 1
		sc.attrCache[b][way] = xmlAttrCacheSlot{name: name, value: value, rec: rv}
		sc.attrToggle[b] = way ^ 1
		return rv, h
	}
	rv := a.nextAttrRecord()
	rv.Fields = map[string]eval.Value{
		"name":  a.internString(name),
		"value": a.nextStringValue(value),
	}
	return rv, h
}

func (a *xmlParseArena) makeAttr(name, value string) eval.Value {
	v, _ := a.makeAttrHashed(name, value)
	return v
}

func (a *xmlParseArena) resolveQName(name xml.Name, pm *prefixMap) string {
	if name.Space == "" {
		return name.Local
	}
	sc := a.scratch
	idx := xmlHashPair(name.Space, name.Local) & (xmlQNameCacheSlots - 1)
	slot := &sc.qnameCache[idx]
	if slot.val != "" && slot.pm == pm && slot.space == name.Space && slot.local == name.Local {
		return slot.val
	}
	resolved := resolveTagName(name, pm)
	*slot = xmlQNameCacheSlot{pm: pm, space: name.Space, local: name.Local, val: resolved}
	return resolved
}

func (a *xmlParseArena) resolveAttrName(name xml.Name, pm *prefixMap) string {
	switch {
	case name.Space == "xmlns":
		sc := a.scratch
		idx := xmlHashPair("xmlns", name.Local) & (xmlQNameCacheSlots - 1)
		slot := &sc.qnameCache[idx]
		if slot.val != "" && slot.pm == nil && slot.space == "xmlns" && slot.local == name.Local {
			return slot.val
		}
		resolved := "xmlns:" + name.Local
		*slot = xmlQNameCacheSlot{pm: nil, space: "xmlns", local: name.Local, val: resolved}
		return resolved
	case name.Space == "" && name.Local == "xmlns":
		return "xmlns"
	}
	return a.resolveQName(name, pm)
}

func (a *xmlParseArena) buildAttrs(start xml.StartElement, pm *prefixMap) []eval.Value {
	n := len(start.Attr)
	if n == 0 {
		return nil
	}
	attrs := a.allocValues(n)
	for i, attr := range start.Attr {
		attrs[i] = a.makeAttr(a.resolveAttrName(attr.Name, pm), attr.Value)
	}
	return attrs
}
