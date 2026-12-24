package bytecode

import (
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/sunholo-data/ailang/internal/pcoll"
)

// MapEntry is a key and its value in a tree. It is never changed there, so the
// versions of a map share it (M-VM-MAP-COST).
type MapEntry struct{ Key, Value Value }

// MapObj is one version of a map, and never changes for its readers. It is
// answered from a table that it shares with other versions, or from a tree of
// its own. The rules are in map_table.go.
type MapObj struct {
	tree atomic.Pointer[pcoll.Map[*MapEntry]]
	t    atomic.Pointer[table] // cleared when m gets a tree, and only after that

	// Set for good when the version is made. A tree knows its own size.
	n     int32  // entries
	ents  int32  // slots of t that this version can see
	undos uint32 // t.undos when this was the newest version

	// The version made from this one in t, and what that replaced here. The
	// lock of t guards them.
	undoSlot int32 // -1 when it added a key
	undoDead bool  // the key was not in this version
	undoVal  Value
	next     *MapObj
}

// NewMap builds a map from entries by canonical key.
func NewMap(entries map[string]*MapEntry) Value {
	b := NewMapBuilder(len(entries))
	for _, e := range entries {
		if err := b.Put(&e.Key, &e.Value); err != nil {
			panic("bytecode: NewMap: " + err.Error())
		}
	}
	return b.Done()
}

// MapBuilder fills a table that no program has seen yet.
type MapBuilder struct{ t *table }

// NewMapBuilder makes room for n different keys. More are fine but cost a copy.
func NewMapBuilder(n int) *MapBuilder { return &MapBuilder{newTable(n)} }

// Put sets k to v. The last key and value win.
func (b *MapBuilder) Put(k, v *Value) error {
	i, h, err := b.find(k)
	if err != nil {
		return err
	}
	if i < 0 {
		b.t.add(k, v, h)
		return nil
	}
	b.t.slots[i].key, b.t.slots[i].val = *k, *v
	return nil
}

// PutNew sets k to v if there is no k yet, and returns nil. Otherwise it changes
// nothing and returns where the value of k is kept, good until the next call.
func (b *MapBuilder) PutNew(k, v *Value) (*Value, error) {
	i, h, err := b.find(k)
	if err != nil {
		return nil, err
	}
	if i < 0 {
		b.t.add(k, v, h)
		return nil, nil
	}
	return &b.t.slots[i].val, nil
}

// find returns the slot of k, or -1 after it made room for one.
func (b *MapBuilder) find(k *Value) (i int, hash uint32, err error) {
	h, ok := hashKey(k)
	if !ok {
		_, err := MapKey(*k)
		return 0, 0, err
	}
	i = b.t.find(k, uint32(h))
	if i < 0 && b.t.full() {
		b.resize(roomFor(len(b.t.slots) + 1))
	}
	return i, uint32(h), nil
}

func (b *MapBuilder) resize(room int) {
	old := b.t.slots
	b.t = newTable(room)
	for i := range old {
		b.t.add(&old[i].key, &old[i].val, old[i].hash)
	}
}

// Done returns the map. The builder must not be used after it.
func (b *MapBuilder) Done() Value {
	if n := len(b.t.slots); 4*n < cap(b.t.slots) { // most keys were repeated
		b.resize(n)
	}
	return Value{Tag: TagMap, Obj: b.t.publish()}
}

func (v Value) AsMap() *MapObj {
	if v.Tag != TagMap {
		panic(fmt.Sprintf("bytecode: AsMap called on %s", v.Tag))
	}
	return v.Obj.(*MapObj)
}

// MapKey returns the canonical key of v: the VM's walker over internal/pcoll's
// key grammar, twin of eval.MapKey. The cross-engine golden test in
// internal/vm asserts the two produce byte-identical keys, which matters
// because maps cross the engine bridge with their canonical keys intact.
func MapKey(v Value) (string, error) {
	var w pcoll.KeyWriter
	writeMapKey(&w, v)
	return w.Key()
}

func writeMapKey(w *pcoll.KeyWriter, v Value) {
	switch v.Tag {
	case TagInt:
		w.Int(v.Int)
	case TagString:
		w.Str(v.AsString())
	case TagBool:
		w.Bool(v.Bool)
	case TagFloat:
		w.Float(v.Float())
	case TagUnit:
		w.Unit()
	case TagTuple:
		w.BeginTuple()
		for _, e := range v.AsTuple() {
			writeMapKey(w, e)
		}
		w.End()
	case TagRecord:
		// RecordObj keeps fields sorted by name (NewRecord's invariant), the
		// order the grammar requires; Field rejects any other order loudly.
		w.BeginRecord()
		for _, f := range v.AsRecord() {
			w.Field(f.Name)
			writeMapKey(w, f.Value)
		}
		w.End()
	case TagADT:
		a := v.AsADT()
		w.BeginCtor(a.Ctor())
		for _, f := range a.Fields {
			writeMapKey(w, f)
		}
		w.End()
	case TagClosure:
		w.Unsupported("function")
	default:
		w.Unsupported(strings.ToLower(v.Tag.String()))
	}
}

// Len returns the number of entries in O(1) time.
func (m *MapObj) Len() int {
	if tree := m.tree.Load(); tree != nil {
		return tree.Len()
	}
	return int(m.n)
}

// ForEachPair visits every entry in the order of the keys, until fn returns
// false. fn may use any map, also this one: it is not called under a lock.
func (m *MapObj) ForEachPair(fn func(k, v *Value) bool) {
	if tree := m.tree.Load(); tree != nil {
		tree.ForEach(func(_ string, e *MapEntry) bool { return fn(&e.Key, &e.Value) })
		return
	}
	entries := make([]MapEntry, 0, m.Len())
	m.Walk(func(k, v *Value) { entries = append(entries, MapEntry{*k, *v}) })
	for i := range entries {
		if !fn(&entries[i].Key, &entries[i].Value) {
			return
		}
	}
}

// ForEach is ForEachPair with the canonical key, for the bridge to the evaluator.
func (m *MapObj) ForEach(fn func(canonKey string, entry *MapEntry) bool) {
	if tree := m.tree.Load(); tree != nil {
		tree.ForEach(fn)
		return
	}
	m.ForEachPair(func(k, v *Value) bool { return fn(canonicalKey(k), &MapEntry{*k, *v}) })
}

// Lookup returns the value for key. An unencodable key is an error, never a
// silent miss (CLAUDE.md §2).
func (m *MapObj) Lookup(key Value) (Value, bool, error) {
	h, ok := hashKey(&key)
	if !ok {
		_, err := MapKey(key)
		return Value{}, false, err
	}
	v, found := m.lookup(&key, uint32(h))
	return v, found, nil
}

func (m *MapObj) Insert(key, val Value) (Value, error) {
	h, ok := hashKey(&key)
	if !ok {
		_, err := MapKey(key)
		return Value{}, err
	}
	return Value{Tag: TagMap, Obj: m.insert(&key, &val, uint32(h))}, nil
}

func (m *MapObj) Remove(key Value) (Value, error) {
	h, ok := hashKey(&key)
	if !ok {
		_, err := MapKey(key)
		return Value{}, err
	}
	return Value{Tag: TagMap, Obj: m.remove(&key, uint32(h))}, nil
}

func (m *MapObj) Equal(other *MapObj, equal func(Value, Value) bool) bool {
	if m.Len() != other.Len() {
		return false
	}
	same := true
	m.ForEachPair(func(k, v *Value) bool {
		o, ok, _ := other.Lookup(*k) // k is in a map, so it cannot be an error
		same = ok && equal(*v, o)
		return same
	})
	return same
}

func (m *MapObj) String() string {
	parts := make([]string, 0, m.Len())
	m.ForEachPair(func(k, v *Value) bool {
		parts = append(parts, k.String()+": "+v.String())
		return true
	})
	return "Map{" + strings.Join(parts, ", ") + "}"
}
