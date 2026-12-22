package eval

import "sync"

const envInlineCap = 4

type envEntry struct {
	name  string
	value Value
}

// Environment represents a variable environment.
// Thread-safe: concurrent reads are protected by RWMutex to support
// serve-api's per-request evaluator forking, where module-level
// environments are shared (read) across goroutines while per-request
// environments are written to by individual goroutines.
//
// Invariant: either values == nil and 0 <= inlineLen <= envInlineCap (all
// distinct bindings live in inline[:inlineLen]), or values != nil and
// inlineLen == 0 (inline entries have been moved to values and zeroed).
type Environment struct {
	mu        sync.RWMutex
	inline    [envInlineCap]envEntry
	values    map[string]Value
	parent    *Environment
	inlineLen uint8
}

// NewEnvironment creates a new environment
func NewEnvironment() *Environment {
	return &Environment{}
}

// NewChildEnvironment creates a child environment
func (e *Environment) NewChildEnvironment() *Environment {
	return &Environment{
		parent: e,
	}
}

// newChildWithParams creates an unshared child environment populated with
// params[i] -> args[i] without locking or spilling through the inline array.
func (e *Environment) newChildWithParams(params []string, args []Value) *Environment {
	n := len(params)
	if n == 0 {
		return &Environment{parent: e}
	}
	if n == 1 {
		return &Environment{
			parent:    e,
			inline:    [envInlineCap]envEntry{{name: params[0], value: args[0]}},
			inlineLen: 1,
		}
	}
	if n <= envInlineCap {
		child := &Environment{parent: e}
		count := 0
		for i := 0; i < n; i++ {
			name := params[i]
			val := args[i]
			updated := false
			for j := 0; j < count; j++ {
				if child.inline[j].name == name {
					child.inline[j].value = val
					updated = true
					break
				}
			}
			if !updated {
				child.inline[count] = envEntry{name: name, value: val}
				count++
			}
		}
		child.inlineLen = uint8(count)
		return child
	}
	m := make(map[string]Value, n)
	for i := 0; i < n; i++ {
		m[params[i]] = args[i]
	}
	return &Environment{
		parent: e,
		values: m,
	}
}

// newChildFromEntries creates an unshared child environment populated with
// entries (later entry wins on duplicate names) without locking.
func (e *Environment) newChildFromEntries(entries []envEntry) *Environment {
	n := len(entries)
	if n == 0 {
		return &Environment{parent: e}
	}
	if n == 1 {
		return &Environment{
			parent:    e,
			inline:    [envInlineCap]envEntry{entries[0]},
			inlineLen: 1,
		}
	}
	if n <= envInlineCap {
		child := &Environment{parent: e}
		count := 0
		for i := 0; i < n; i++ {
			ent := entries[i]
			updated := false
			for j := 0; j < count; j++ {
				if child.inline[j].name == ent.name {
					child.inline[j].value = ent.value
					updated = true
					break
				}
			}
			if !updated {
				child.inline[count] = ent
				count++
			}
		}
		child.inlineLen = uint8(count)
		return child
	}
	m := make(map[string]Value, n)
	for i := 0; i < n; i++ {
		m[entries[i].name] = entries[i].value
	}
	return &Environment{
		parent: e,
		values: m,
	}
}

// Set sets a value in the environment
func (e *Environment) Set(name string, value Value) {
	e.mu.Lock()
	if e.values != nil {
		e.values[name] = value
		e.mu.Unlock()
		return
	}
	n := int(e.inlineLen)
	for i := 0; i < n; i++ {
		if e.inline[i].name == name {
			e.inline[i].value = value
			e.mu.Unlock()
			return
		}
	}
	if n < envInlineCap {
		e.inline[n] = envEntry{name: name, value: value}
		e.inlineLen = uint8(n + 1)
		e.mu.Unlock()
		return
	}
	// Spill inline entries into a lazily allocated map.
	m := make(map[string]Value, envInlineCap+4)
	for i := 0; i < envInlineCap; i++ {
		m[e.inline[i].name] = e.inline[i].value
		e.inline[i] = envEntry{}
	}
	m[name] = value
	e.inlineLen = 0
	e.values = m
	e.mu.Unlock()
}

// Get gets a value from the environment
func (e *Environment) Get(name string) (Value, bool) {
	for cur := e; cur != nil; cur = cur.parent {
		cur.mu.RLock()
		if cur.values != nil {
			value, ok := cur.values[name]
			cur.mu.RUnlock()
			if ok {
				return value, true
			}
		} else {
			n := int(cur.inlineLen)
			for i := 0; i < n; i++ {
				if cur.inline[i].name == name {
					value := cur.inline[i].value
					cur.mu.RUnlock()
					return value, true
				}
			}
			cur.mu.RUnlock()
		}
	}
	return nil, false
}

// Clone creates a shallow copy of the environment (copies bindings, shares parent)
func (e *Environment) Clone() *Environment {
	e.mu.RLock()
	newEnv := &Environment{
		parent: e.parent,
	}
	if e.values != nil {
		newEnv.values = make(map[string]Value, len(e.values))
		for k, v := range e.values {
			newEnv.values[k] = v
		}
	} else {
		newEnv.inlineLen = e.inlineLen
		newEnv.inline = e.inline
	}
	e.mu.RUnlock()
	return newEnv
}

// Extend creates a new child environment with a binding
func (e *Environment) Extend(name string, value Value) *Environment {
	return &Environment{
		parent:    e,
		inline:    [envInlineCap]envEntry{{name: name, value: value}},
		inlineLen: 1,
	}
}

// GetAllBindings returns all bindings in this environment and its parents
func (e *Environment) GetAllBindings() map[string]Value {
	result := make(map[string]Value)

	// Collect from parent first (so current env can override)
	if e.parent != nil {
		for k, v := range e.parent.GetAllBindings() {
			result[k] = v
		}
	}

	// Add current env bindings (overriding parent if needed)
	e.mu.RLock()
	if e.values != nil {
		for k, v := range e.values {
			result[k] = v
		}
	} else {
		n := int(e.inlineLen)
		for i := 0; i < n; i++ {
			result[e.inline[i].name] = e.inline[i].value
		}
	}
	e.mu.RUnlock()

	return result
}

// New creates a new evaluator with built-in functions (for compatibility)
func New() *SimpleEvaluator {
	return NewSimple()
}
