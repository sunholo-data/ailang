package bytecode

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/pcoll"
)

// MapEntry retains the original key alongside its canonical index. It is never
// changed once in a map, so versions of a map share it: an insert copies the
// path from the root, and holding 64 bytes of entry by value in each node was
// most of that copy (M-VM-MAP-COST).
type MapEntry struct{ Key, Value Value }

// MapObj is an immutable persistent ordered map backed by pcoll.Map.
type MapObj struct{ tree pcoll.Map[*MapEntry] }

// NewMap builds a balanced persistent MapObj from a Go map keyed by canonical keys.
func NewMap(entries map[string]*MapEntry) Value {
	return Value{Tag: TagMap, Obj: &MapObj{tree: pcoll.FromGoMap(entries)}}
}

// NewMapFromEntries builds a map from entries by canonical key, the last of
// each key winning. It reorders entries.
func NewMapFromEntries(entries []pcoll.Entry[*MapEntry]) Value {
	return Value{Tag: TagMap, Obj: &MapObj{tree: pcoll.FromEntries(entries)}}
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
	return m.tree.Len()
}

// SortedKeys returns all canonical keys in ascending order in O(n) time.
func (m *MapObj) SortedKeys() []string {
	return m.tree.Keys()
}

// ForEach visits every entry in ascending canonical key order.
// Iteration stops early if fn returns false.
func (m *MapObj) ForEach(fn func(canonKey string, entry *MapEntry) bool) {
	m.tree.ForEach(fn)
}

// GetCanonical looks up an entry by its canonical key string. O(log n).
func (m *MapObj) GetCanonical(canonKey string) (*MapEntry, bool) {
	return m.tree.Get(canonKey)
}

// Lookup returns the value for key. An unencodable key is an error, never a
// silent miss (CLAUDE.md §2).
func (m *MapObj) Lookup(key Value) (Value, bool, error) {
	k, err := MapKey(key)
	if err != nil {
		return Value{}, false, err
	}
	entry, ok := m.tree.Get(k)
	if !ok {
		return Value{}, false, nil
	}
	return entry.Value, true, nil
}

func (m *MapObj) Insert(key, val Value) (Value, error) {
	k, err := MapKey(key)
	if err != nil {
		return Value{}, err
	}
	return Value{Tag: TagMap, Obj: &MapObj{tree: m.tree.Set(k, &MapEntry{Key: key, Value: val})}}, nil
}

func (m *MapObj) Remove(key Value) (Value, error) {
	k, err := MapKey(key)
	if err != nil {
		return Value{}, err
	}
	next, removed := m.tree.Delete(k)
	if !removed {
		return Value{Tag: TagMap, Obj: m}, nil
	}
	return Value{Tag: TagMap, Obj: &MapObj{tree: next}}, nil
}

func (m *MapObj) Equal(other *MapObj, equal func(Value, Value) bool) bool {
	return m.tree.Equal(other.tree, func(a, b *MapEntry) bool {
		return equal(a.Value, b.Value)
	})
}

func (m *MapObj) String() string {
	parts := make([]string, 0, m.tree.Len())
	m.tree.ForEach(func(_ string, e *MapEntry) bool {
		parts = append(parts, e.Key.String()+": "+e.Value.String())
		return true
	})
	return "Map{" + strings.Join(parts, ", ") + "}"
}
