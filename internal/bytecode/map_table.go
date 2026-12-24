package bytecode

import (
	"cmp"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/sunholo-data/ailang/internal/pcoll"
)

// table is a hash table that a run of map versions shares (M-VM-FAST-MAPS).
// The newest version may change it in place. Each version before it keeps what
// the next one replaced, and so can still give its own answers. A program that
// carries one map forward never copies it, and one that goes back to an old
// version still gets the right result.
//
// A table never grows. When it is full or worn, the newest version is copied to
// a new one and this one is closed. A key keeps its slot, so a version sees the
// first ents slots. A version that a table cannot serve cheaply gets a tree of
// its own instead, the one the evaluator uses, and leaves the table.
//
// A table is copied at most once and builds at most two trees. That is what
// bounds the time: see "Why time is bounded" in the design document.
type table struct {
	mu       sync.Mutex // guards everything here, and the undo of its versions
	slots    []slot
	index    []uint32 // open addressing, slot number + 1; nil for few slots
	last     *MapObj  // the newest version
	open     bool     // last may change the table
	detached bool     // one old version left and took nobody with it
	family   *family
	undos    uint32   // values replaced or removed so far
	weight   int      // bytes of text and arrays among them
	order    []ranked // slots [0, len(order)) in key order, made when walked
}

type slot struct {
	key, val Value
	hash     uint32
	dead     bool // removed in the newest version
}

// ranked is a slot with the start of its key's order. Most comparisons in a
// sort are decided by it and touch neither the slot nor the key.
type ranked struct {
	rank uint64
	slot uint32
}

// family is shared by the tables that were copied one from the other. It counts
// the old versions that needed a tree. After two of them, the program does keep
// going back, so the newest version gets a tree too, and whatever is made from
// a tree stays one. A family that gave up causes no more long steps.
type family struct{ wentBack atomic.Int32 }

func (f *family) gaveUp() bool { return f.wentBack.Load() >= 2 }

const (
	linearMax = 8       // up to here a scan beats an index
	smallMap  = 8       // up to here an old version is copied, not given a tree
	lookAhead = 8       // newer versions an old one looks through for its value
	minWear   = 32      // replacements a table always allows
	maxWeight = 8 << 20 // replaced text and arrays it allows, or its own size
	slotBytes = 72
)

// mapWork counts what the versions of all maps cost, for the tests of the
// bounds: entries copied or converted, trees built, changes replayed.
var mapWork struct{ moved, trees, replayed atomic.Int64 }

func newTable(room int) *table {
	t := &table{slots: make([]slot, 0, room), family: &family{}}
	if room > linearMax {
		size := 16
		for size*2 < room*3 {
			size *= 2
		}
		t.index = make([]uint32, size)
	}
	return t
}

// roomFor is the size of the next table for a map of n entries.
func roomFor(n int) int {
	if n < 512 {
		return max(4, 2*n)
	}
	return n + n/2
}

// find returns the slot of k, or -1. A dead slot is found too.
func (t *table) find(k *Value, h uint32) int {
	if t.index == nil {
		for i := range t.slots {
			if s := &t.slots[i]; s.hash == h && equalKeys(&s.key, k) {
				return i
			}
		}
		return -1
	}
	mask := uint32(len(t.index) - 1)
	for p := h & mask; ; p = (p + 1) & mask {
		n := t.index[p]
		if n == 0 {
			return -1
		}
		if s := &t.slots[n-1]; s.hash == h && equalKeys(&s.key, k) {
			return int(n - 1)
		}
	}
}

func (t *table) full() bool { return len(t.slots) == cap(t.slots) }

// add appends a slot for a new key. The table must not be full.
func (t *table) add(k, v *Value, h uint32) {
	t.slots = append(t.slots, slot{key: *k, val: *v, hash: h})
	if t.index == nil {
		return
	}
	mask := uint32(len(t.index) - 1)
	p := h & mask
	for t.index[p] != 0 {
		p = (p + 1) & mask
	}
	t.index[p] = uint32(len(t.slots))
}

// publish makes the first version of a table that has no dead slots.
func (t *table) publish() *MapObj {
	m := &MapObj{n: int32(len(t.slots)), ents: int32(len(t.slots))}
	m.t.Store(t)
	t.last, t.open = m, true
	return m
}

// lockTable locks and returns the table of m, or returns nil when m has a tree.
func (m *MapObj) lockTable() *table {
	for {
		t := m.t.Load()
		if t == nil {
			return nil
		}
		t.mu.Lock()
		if m.t.Load() == t {
			return t
		}
		t.mu.Unlock() // m left while we waited
	}
}

// near reports whether the table can answer for m by looking through at most
// lookAhead newer versions.
func (t *table) near(m *MapObj) bool {
	if int(t.last.ents-m.ents)+int(t.undos-m.undos) > lookAhead {
		return false
	}
	for c := m; ; c = c.next {
		if c.t.Load() == nil {
			return false // c left, and took its undo with it
		}
		if c == t.last {
			return true
		}
	}
}

// at returns the value m has in slot i, or nil when m does not have the key.
// m is near.
func (t *table) at(m *MapObj, i int32) *Value {
	if m.undos != t.undos {
		for c := m; c != t.last; c = c.next {
			if c.undoSlot == i {
				return c.undone()
			}
		}
	}
	if s := &t.slots[i]; !s.dead {
		return &s.val
	}
	return nil
}

// undone is the value m had where the next version changed it, nil for none.
func (m *MapObj) undone() *Value {
	if m.undoDead {
		return nil
	}
	return &m.undoVal
}

// lookup finds k in any version.
func (m *MapObj) lookup(k *Value, h uint32) (Value, bool) {
	if t := m.lockTable(); t != nil {
		i := t.find(k, h)
		if i < 0 || i >= int(m.ents) {
			t.mu.Unlock()
			return Value{}, false
		}
		if m.undos == t.undos || t.near(m) {
			var out Value
			v := t.at(m, int32(i))
			if v != nil {
				out = *v
			}
			t.mu.Unlock()
			return out, v != nil
		}
		t.giveTree(m)
		t.mu.Unlock()
	}
	if e, ok := m.tree.Load().Get(canonicalKey(k)); ok {
		return e.Value, true
	}
	return Value{}, false
}

// Walk visits every entry in the order of the keys. fn runs under a lock, so it
// must not use any map: use ForEachPair for that.
func (m *MapObj) Walk(fn func(k, v *Value)) {
	if t := m.lockTable(); t != nil {
		if m.undos == t.undos || t.near(m) {
			defer t.mu.Unlock()
			t.sortTo(int(m.ents))
			for _, r := range t.order {
				if int32(r.slot) >= m.ents {
					continue
				}
				if v := t.at(m, int32(r.slot)); v != nil {
					fn(&t.slots[r.slot].key, v)
				}
			}
			return
		}
		t.giveTree(m)
		t.mu.Unlock()
	}
	m.tree.Load().ForEach(func(_ string, e *MapEntry) bool { fn(&e.Key, &e.Value); return true })
}

// sortTo makes order cover the first n slots. The slots sorted before are only
// merged, so a map that gets a few keys between two walks sorts only those.
func (t *table) sortTo(n int) {
	if n <= len(t.order) {
		return
	}
	byKey := func(a, b ranked) int {
		if c := cmp.Compare(a.rank, b.rank); c != 0 {
			return c
		}
		return compareKeys(&t.slots[a.slot].key, &t.slots[b.slot].key)
	}
	added := make([]ranked, 0, n-len(t.order))
	for i := len(t.order); i < n; i++ {
		added = append(added, ranked{rankKey(&t.slots[i].key), uint32(i)})
	}
	if !slices.IsSortedFunc(added, byKey) {
		slices.SortFunc(added, byKey)
	}
	if len(t.order) == 0 {
		t.order = added
		return
	}
	merged := make([]ranked, 0, n)
	a, b := t.order, added
	for len(a) > 0 && len(b) > 0 {
		if byKey(a[0], b[0]) < 0 {
			merged, a = append(merged, a[0]), a[1:]
		} else {
			merged, b = append(merged, b[0]), b[1:]
		}
	}
	t.order = append(append(merged, a...), b...)
}

// insert returns the version after m that has v at k.
func (m *MapObj) insert(k, v *Value, h uint32) *MapObj {
	if t := m.lockTable(); t != nil {
		defer t.mu.Unlock()
		if next := t.insert(m, k, v, h); next != nil {
			return next
		}
		t.giveTree(m)
	}
	return newTreeMap(m.tree.Load().Set(canonicalKey(k), &MapEntry{*k, *v}))
}

// insert returns nil when m must have a tree.
func (t *table) insert(m *MapObj, k, v *Value, h uint32) *MapObj {
	if !t.mayChange(m) {
		if m.n > smallMap || !t.near(m) {
			return nil
		}
		return t.copyWith(m, int(m.n)+4, k, v, h)
	}
	i := t.find(k, h)
	if i < 0 {
		if t.full() {
			return t.copyWith(m, roomFor(int(m.n)+1), k, v, h)
		}
		t.add(k, v, h)
		m.undoSlot = -1
		return t.advance(m, 1)
	}
	s := &t.slots[i]
	if !printAlike(k, &s.key) {
		return nil // the slot has one key, but older versions show the other zero
	}
	if t.worn(m) {
		if !t.copyIsPaid() {
			return nil
		}
		return t.copyWith(m, int(m.n)+1, k, v, h)
	}
	grown := 0
	if s.dead {
		grown = 1
	}
	t.saveUndo(m, i)
	s.val, s.dead = *v, false
	return t.advance(m, grown)
}

// remove returns the version after m without k, or m when it has no k.
func (m *MapObj) remove(k *Value, h uint32) *MapObj {
	if _, ok := m.lookup(k, h); !ok {
		return m
	}
	if t := m.lockTable(); t != nil {
		defer t.mu.Unlock()
		if next := t.remove(m, k, h); next != nil {
			return next
		}
		t.giveTree(m)
	}
	tree, _ := m.tree.Load().Delete(canonicalKey(k))
	return newTreeMap(tree)
}

// remove returns nil when m must have a tree. m has k.
func (t *table) remove(m *MapObj, k *Value, h uint32) *MapObj {
	if !t.mayChange(m) {
		if m.n > smallMap || !t.near(m) {
			return nil
		}
		return t.copyWith(m, int(m.n), k, nil, h)
	}
	if t.worn(m) {
		if !t.copyIsPaid() {
			return nil
		}
		return t.copyWith(m, int(m.n), k, nil, h)
	}
	i := t.find(k, h)
	t.saveUndo(m, i)
	t.slots[i].val, t.slots[i].dead = Value{}, true
	return t.advance(m, -1)
}

// mayChange reports whether m may change the table in place.
func (t *table) mayChange(m *MapObj) bool {
	return t.last == m && t.open && !t.family.gaveUp()
}

// worn reports whether so much was replaced that m, the newest version, must
// leave: an old version that is still held keeps all of it alive.
func (t *table) worn(m *MapObj) bool {
	return t.undos >= uint32(max(minWear, int(m.n)/2)) ||
		t.weight > max(maxWeight, slotBytes*len(t.slots))
}

// copyIsPaid reports whether enough updates were made to pay for a copy. A few
// very large strings wear a table out before that.
func (t *table) copyIsPaid() bool { return int(t.undos)*4 >= len(t.slots) }

// saveUndo keeps in m what the next version is about to change in slot i.
func (t *table) saveUndo(m *MapObj, i int) {
	s := &t.slots[i]
	m.undoSlot, m.undoVal, m.undoDead = int32(i), s.val, s.dead
	t.weight += weigh(&s.val)
	t.undos++
}

// advance makes the version after m, which has grown entries more.
func (t *table) advance(m *MapObj, grown int) *MapObj {
	next := &MapObj{n: m.n + int32(grown), ents: int32(len(t.slots)), undos: t.undos}
	next.t.Store(t)
	m.next, t.last = next, next
	return next
}

// weigh is the size of a value, as far as one look can tell.
func weigh(v *Value) int {
	switch v.Tag {
	case TagString:
		return len(v.Obj.(*StringObj).S)
	case TagBytes:
		return len(v.Obj.(*BytesObj).B)
	case TagArray:
		a := v.Obj.(*ArrayObj)
		return 32*len(a.Elems) + 8*len(a.Floats) + 8*len(a.Ints)
	}
	return 0
}

// copyWith makes the version after m in a table of its own, with v at k, or
// without k when v is nil. m is near. If m is the newest version its table is
// closed: a later change of m finds it closed and gives m a tree, so that no
// table is copied twice.
func (t *table) copyWith(m *MapObj, room int, k, v *Value, h uint32) *MapObj {
	own := newTable(room)
	if t.mayChange(m) {
		own.family = t.family
	}
	if t.last == m {
		t.open = false
	}
	mapWork.moved.Add(int64(m.ents))
	at := int32(t.find(k, h))
	for i := int32(0); i < m.ents; i++ {
		if i == at {
			continue
		}
		if old := t.at(m, i); old != nil {
			own.add(&t.slots[i].key, old, t.slots[i].hash)
		}
	}
	if v != nil {
		own.add(k, v, h)
	}
	return own.publish()
}

// newTreeMap is a map made from one that has a tree. It has a tree for good.
func newTreeMap(tree pcoll.Map[*MapEntry]) *MapObj {
	m := &MapObj{}
	m.tree.Store(&tree)
	return m
}

// giveTree gives m a tree. The first old version of a table leaves alone, and
// the newest keeps its speed. After that all versions from m to the next one
// that left get trees, which share their nodes. So each change is replayed at
// most once, however many versions a program goes back to.
func (t *table) giveTree(m *MapObj) {
	if m != t.last || !t.open {
		t.family.wentBack.Add(1)
	}
	var between []*MapObj // from m up to end, oldest first
	end := m
	for end != t.last && end.t.Load() != nil {
		between = append(between, end)
		end = end.next
	}
	var text []string // canonical keys by slot, so that each is made once
	if end.t.Load() != nil {
		if len(between) > 0 && !t.detached {
			t.detached = true
			m.leave(t.buildTree(m, between, nil))
			return
		}
		if len(between) > 0 {
			text = make([]string, len(t.slots))
		}
		end.leave(t.buildTree(end, nil, text))
	}
	keyOf := func(i int32) string {
		if text == nil {
			return canonicalKey(&t.slots[i].key)
		}
		if text[i] == "" {
			text[i] = canonicalKey(&t.slots[i].key)
		}
		return text[i]
	}
	mapWork.moved.Add(int64(len(between)))
	mapWork.replayed.Add(int64(len(between)))
	tree := *end.tree.Load()
	for _, c := range slices.Backward(between) {
		if c.undoSlot < 0 {
			tree, _ = tree.Delete(keyOf(c.ents)) // the next version added this slot
		} else if v := c.undone(); v == nil {
			tree, _ = tree.Delete(keyOf(c.undoSlot))
		} else {
			tree = tree.Set(keyOf(c.undoSlot), &MapEntry{t.slots[c.undoSlot].key, *v})
		}
		c.leave(tree)
	}
}

// leave stores the tree before it clears the table, so that a reader without
// the lock always finds one of the two.
func (m *MapObj) leave(tree pcoll.Map[*MapEntry]) {
	m.tree.Store(&tree)
	m.t.Store(nil)
	m.next, m.undoVal = nil, Value{}
}

// buildTree builds the tree of m. since is m and the versions after it up to the
// newest, whose undo leads back to m. A text that is not nil gets the keys.
func (t *table) buildTree(m *MapObj, since []*MapObj, text []string) pcoll.Map[*MapEntry] {
	mapWork.moved.Add(int64(m.ents) + int64(len(since)))
	mapWork.trees.Add(1)
	old := map[int32]*Value{}
	for _, c := range slices.Backward(since) { // the change next to m wins
		if c.undoSlot >= 0 && c.undoSlot < m.ents {
			old[c.undoSlot] = c.undone()
		}
	}
	t.sortTo(int(m.ents))
	entries := make([]pcoll.Entry[*MapEntry], 0, m.n)
	for _, r := range t.order {
		i := int32(r.slot)
		if i >= m.ents {
			continue
		}
		s := &t.slots[i]
		v, changed := old[i]
		if !changed && !s.dead {
			v = &s.val
		}
		if v == nil {
			continue
		}
		key := canonicalKey(&s.key)
		if text != nil {
			text[i] = key
		}
		entries = append(entries, pcoll.Entry[*MapEntry]{Key: key, Val: &MapEntry{s.key, *v}})
	}
	return pcoll.FromEntries(entries)
}

// canonicalKey is MapKey for a key that was hashed, and so is known to be good.
func canonicalKey(k *Value) string {
	s, err := MapKey(*k)
	if err != nil {
		panic("bytecode: a map holds a bad key: " + err.Error())
	}
	return s
}
