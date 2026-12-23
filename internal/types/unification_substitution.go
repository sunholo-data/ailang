package types

// ApplySubstitution applies a substitution to a type with cycle detection
func ApplySubstitution(sub Substitution, t Type) Type {
	if len(sub) == 0 {
		return t
	}
	// M-PERF-DOCPARSE: Fast path for leaf types — avoid pooled visited map allocation.
	// TCon never changes. TVar/TVar2 that resolve to a non-variable type can skip
	// the visited map. These are the most common types in CoreTI.
	switch typ := t.(type) {
	case *TCon:
		return t
	case *TVar:
		if newType, ok := sub[typ.Name]; ok {
			// Follow substitution chains (α→β→int) until we hit a non-variable or dead end
			result := followVarChain(newType, sub)
			// If result is a complex type, fall through to full path for recursive substitution
			if isLeafType(result) {
				return result
			}
		} else {
			return t
		}
	case *TVar2:
		if newType, ok := sub[typ.Name]; ok {
			result := followVarChain(newType, sub)
			if isLeafType(result) {
				return result
			}
		} else {
			return t
		}
	case *RowVar:
		if _, ok := sub[typ.Name]; !ok {
			return t
		}
	}
	visited := getTypeTypeMap()
	defer putTypeTypeMap(visited)
	return safeSubstitute(t, sub, visited)
}

// safeSubstitute applies substitution with cycle detection to prevent infinite loops
// on cyclic type graphs (e.g., recursive types like List[NPCState] where NPCState contains List[NPCState])
func safeSubstitute(t Type, sub Substitution, visited map[Type]Type) Type {
	// Check if we've already visited this exact type pointer
	if result, ok := visited[t]; ok {
		return result // Return the already-computed result to break the cycle
	}

	// Mark as visited with the original type first (to handle cycles)
	// We'll update this if we actually transform the type
	visited[t] = t

	switch typ := t.(type) {
	case *TVar:
		if newType, ok := sub[typ.Name]; ok {
			// M-FIX-FLOAT-OP: Follow substitution chains recursively
			// If α3 -> α7 and α7 -> float, then α3 should resolve to float
			result := safeSubstitute(newType, sub, visited)
			visited[t] = result
			return result
		}
		return t

	case *TVar2:
		if newType, ok := sub[typ.Name]; ok {
			// M-FIX-FLOAT-OP: Follow substitution chains recursively
			// If α3 -> α7 and α7 -> float, then α3 should resolve to float
			result := safeSubstitute(newType, sub, visited)
			visited[t] = result
			return result
		}
		return t

	case *RowVar:
		if newType, ok := sub[typ.Name]; ok {
			// M-FIX-FLOAT-OP: Follow substitution chains recursively
			result := safeSubstitute(newType, sub, visited)
			visited[t] = result
			return result
		}
		return t

	case *TCon:
		return t // Type constructors don't change

	case *TList:
		elem := safeSubstitute(typ.Element, sub, visited)
		if elem == typ.Element {
			return t
		}
		result := &TList{Element: elem}
		visited[t] = result
		return result

	case *TArray:
		elem := safeSubstitute(typ.Element, sub, visited)
		if elem == typ.Element {
			return t
		}
		result := &TArray{Element: elem}
		visited[t] = result
		return result

	case *TMap:
		key := safeSubstitute(typ.Key, sub, visited)
		val := safeSubstitute(typ.Value, sub, visited)
		if key == typ.Key && val == typ.Value {
			return t
		}
		result := &TMap{Key: key, Value: val}
		visited[t] = result
		return result

	case *TTuple:
		changed := false
		elems := make([]Type, len(typ.Elements))
		for i, e := range typ.Elements {
			elems[i] = safeSubstitute(e, sub, visited)
			if elems[i] != e {
				changed = true
			}
		}
		if !changed {
			return t
		}
		result := &TTuple{Elements: elems}
		visited[t] = result
		return result

	case *TFunc2:
		changed := false
		params := make([]Type, len(typ.Params))
		for i, p := range typ.Params {
			params[i] = safeSubstitute(p, sub, visited)
			if params[i] != p {
				changed = true
			}
		}
		ret := safeSubstitute(typ.Return, sub, visited)
		if ret != typ.Return {
			changed = true
		}
		var effectRow *Row
		if typ.EffectRow != nil {
			effSub := safeSubstitute(typ.EffectRow, sub, visited)
			if effSub != typ.EffectRow {
				changed = true
			}
			if row, ok := effSub.(*Row); ok {
				effectRow = row
			}
		}
		if !changed {
			return t
		}
		result := &TFunc2{Params: params, Return: ret, EffectRow: effectRow, ImplicitEffectContract: typ.ImplicitEffectContract, ConcreteEffectContract: typ.ConcreteEffectContract, ContractLabels: typ.ContractLabels}
		visited[t] = result
		return result

	case *TRecord:
		// #1787: expanded alias bodies are ground; substitution cannot change them.
		if isGroundType(typ) {
			return t
		}
		var fields map[string]Type // allocated on the first changed field
		for name, fieldType := range typ.Fields {
			newField := safeSubstitute(fieldType, sub, visited)
			if newField != fieldType && fields == nil {
				fields = make(map[string]Type, len(typ.Fields))
				for n, f := range typ.Fields {
					fields[n] = f
				}
			}
			if fields != nil {
				fields[name] = newField
			}
		}
		changed := fields != nil
		var row Type
		if typ.Row != nil {
			row = safeSubstitute(typ.Row, sub, visited)
			if row != typ.Row {
				changed = true
			}
		}
		if !changed {
			return t
		}
		if fields == nil {
			fields = make(map[string]Type, len(typ.Fields))
			for n, f := range typ.Fields {
				fields[n] = f
			}
		}
		// An open record whose row was bound to fields carries them in Fields
		// too: back ends and the field-count checks read Fields (#2210).
		if r, ok := row.(*Row); ok {
			for n, f := range r.Labels {
				if _, exists := fields[n]; !exists {
					fields[n] = f
				}
			}
		}
		// M-CODEGEN-RECORD-TYPENAME-PRESERVATION: Preserve TypeName through substitution
		// TypeName is set during unification with nominal types (e.g., `Planet` from return annotation)
		// If lost, codegen falls back to map[string]interface{} instead of &Planet{}
		result := &TRecord{Fields: fields, Row: row, TypeName: typ.TypeName, TypeModule: typ.TypeModule}
		visited[t] = result
		return result

	case *TRecordOpen:
		// M-GAP4: Handle substitution for open records
		changed := false
		fields := make(map[string]Type)
		for name, fieldType := range typ.Fields {
			fields[name] = safeSubstitute(fieldType, sub, visited)
			if fields[name] != fieldType {
				changed = true
			}
		}
		var row Type
		if typ.Row != nil {
			row = safeSubstitute(typ.Row, sub, visited)
			if row != typ.Row {
				changed = true
			}
		}
		if !changed {
			return t
		}
		// A row bound to fields folds into them (recordWithRow).
		result := recordWithRow(fields, row)
		visited[t] = result
		return result

	case *TRecord2:
		if typ.Row == nil {
			return t
		}
		rowSub := safeSubstitute(typ.Row, sub, visited)
		if rowSub == typ.Row {
			return t
		}
		result := &TRecord2{Row: rowSub.(*Row)}
		visited[t] = result
		return result

	case *Row:
		changed := false
		labels := make(map[string]Type)
		for name, labelType := range typ.Labels {
			labels[name] = safeSubstitute(labelType, sub, visited)
			if labels[name] != labelType {
				changed = true
			}
		}
		var tail *RowVar
		if typ.Kind.Equals(RecordRow) {
			tail, changed = resolveRecordRowTail(typ.Tail, labels, sub, visited, changed)
		} else if typ.Tail != nil {
			// Effect rows keep their one-hop resolution: resolving the whole
			// chain here changed which callback rows close (std/list zipWith
			// with an IO callback was rejected), and effect rows are out of the
			// #2210/#2221 scope.
			if tailSub, ok := sub[typ.Tail.Name]; ok {
				changed = true
				if subRow, ok := tailSub.(*Row); ok {
					// Merge labels from substituted row
					for k, v := range subRow.Labels {
						labels[k] = v
					}
					tail = subRow.Tail
				} else if subVar, ok := tailSub.(*RowVar); ok {
					tail = subVar
				}
			} else {
				tail = typ.Tail
			}
		}
		if !changed {
			return t
		}
		result := &Row{Kind: typ.Kind, Labels: labels, Tail: tail}
		visited[t] = result
		return result

	case *TApp:
		constr := safeSubstitute(typ.Constructor, sub, visited)
		changed := constr != typ.Constructor
		args := make([]Type, len(typ.Args))
		for i, arg := range typ.Args {
			args[i] = safeSubstitute(arg, sub, visited)
			if args[i] != arg {
				changed = true
			}
		}
		if !changed {
			return t
		}
		result := &TApp{Constructor: constr, Args: args}
		visited[t] = result
		return result

	default:
		// Fall back to the interface method for other types
		// but with the visited guard already in place
		return t.Substitute(sub)
	}
}

// resolveRecordRowTail resolves a record row's tail through the WHOLE chain
// (ρ1 := {a | ρ2}, ρ2 := {b | ρ3} …), adding to labels the substituted labels
// each link contributes, and returns the final tail. One hop was enough while
// record rows were never bound in chains; now that a field access binds a
// shim's row to the record's remaining fields (unification_record_rows.go), a
// one-hop result lost the later links' fields and left their field types
// unsubstituted (#2210). Cycle-safe: stops at a tail already seen.
func resolveRecordRowTail(tail *RowVar, labels map[string]Type, sub Substitution, visited map[Type]Type, changed bool) (*RowVar, bool) {
	seen := map[string]bool{}
	for tail != nil && !seen[tail.Name] {
		seen[tail.Name] = true
		next, ok := sub[tail.Name]
		if !ok {
			break
		}
		changed = true
		switch n := next.(type) {
		case *Row:
			// The record's own labels (and earlier links) win, as in
			// recordShape.extend; unification makes a duplicate one field
			// (TC_REC_004), so the choice only matters for an ill-typed record.
			for k, v := range n.Labels {
				if _, has := labels[k]; !has {
					labels[k] = safeSubstitute(v, sub, visited)
				}
			}
			tail = n.Tail
		case *RowVar:
			tail = n
		case *TVar2:
			tail = &RowVar{Name: n.Name, Kind: RecordRow}
		default:
			return tail, changed
		}
	}
	return tail, changed
}

// ComposeSubstitutions composes two substitutions
func ComposeSubstitutions(s1, s2 Substitution) Substitution {
	result := make(Substitution)

	// Apply s2 to all values in s1
	for k, v := range s1 {
		result[k] = ApplySubstitution(s2, v)
	}

	// Add all mappings from s2 not in s1
	for k, v := range s2 {
		if _, ok := result[k]; !ok {
			result[k] = v
		}
	}

	return result
}

// followVarChain follows substitution chains (α→β→int) until hitting a non-variable or dead end.
// M-PERF-DOCPARSE: Used by the fast path to resolve type variables without allocating a visited map.
func followVarChain(t Type, sub Substitution) Type {
	for {
		switch tv := t.(type) {
		case *TVar:
			if next, ok := sub[tv.Name]; ok {
				t = next
				continue
			}
		case *TVar2:
			if next, ok := sub[tv.Name]; ok {
				t = next
				continue
			}
		}
		return t
	}
}

// compressVarChains flattens TVar/TVar2 indirection chains in sub in place
// (α1 -> α2 -> ... -> αk -> T becomes αi -> T for every i along the chain).
// Effect/record RowVar entries are left untouched because effect-row
// substitution relies on one-hop resolution. Cycle-safe: a var cycle stops
// without rewriting the cycle into a self-loop.
func compressVarChains(sub Substitution) {
	if len(sub) < 2 {
		return
	}
	var chain []string
	var seen map[string]bool
	for k, v := range sub {
		nextName := varNameOf(v)
		if nextName == "" {
			continue
		}
		// Only allocate/walk when the target itself is bound in sub (length >= 2).
		next, ok := sub[nextName]
		if !ok {
			continue
		}
		chain = chain[:0]
		chain = append(chain, k, nextName)
		if seen == nil {
			seen = map[string]bool{}
		} else {
			clear(seen)
		}
		seen[k] = true
		seen[nextName] = true
		final := next
		cyclic := false
		for {
			nn := varNameOf(final)
			if nn == "" {
				break
			}
			t, ok := sub[nn]
			if !ok {
				break
			}
			if seen[nn] {
				cyclic = true
				break
			}
			seen[nn] = true
			chain = append(chain, nn)
			final = t
		}
		if cyclic {
			continue
		}
		// Rewrite every intermediate link except the last (which already points to final).
		for i := 0; i < len(chain)-1; i++ {
			sub[chain[i]] = final
		}
	}
}

// compressVarChainsTracked incrementally compresses only the tracked keys in sub
// whose RHS was previously a TVar/TVar2 (#2903). Any key whose final target has
// resolved to a non-variable (or is absent from sub) is pruned from keys and
// keySet so subsequent SolveConstraints calls run in O(active var-to-var links).
func compressVarChainsTracked(sub Substitution, keys []string, keySet map[string]bool) []string {
	if len(sub) < 2 || len(keys) == 0 {
		return keys
	}
	var chain []string
	var seen map[string]bool
	kept := keys[:0]
	for _, k := range keys {
		v, ok := sub[k]
		if !ok {
			delete(keySet, k)
			continue
		}
		nextName := varNameOf(v)
		if nextName == "" {
			delete(keySet, k)
			continue
		}
		next, ok := sub[nextName]
		if !ok {
			// Target is an unbound TVar; keep k tracked in case nextName is bound later.
			kept = append(kept, k)
			continue
		}
		chain = chain[:0]
		chain = append(chain, k, nextName)
		if seen == nil {
			seen = map[string]bool{}
		} else {
			clear(seen)
		}
		seen[k] = true
		seen[nextName] = true
		final := next
		cyclic := false
		for {
			nn := varNameOf(final)
			if nn == "" {
				break
			}
			t, ok := sub[nn]
			if !ok {
				break
			}
			if seen[nn] {
				cyclic = true
				break
			}
			seen[nn] = true
			chain = append(chain, nn)
			final = t
		}
		if !cyclic {
			for i := 0; i < len(chain)-1; i++ {
				sub[chain[i]] = final
			}
		}
		if cyclic || varNameOf(final) != "" {
			kept = append(kept, k)
		} else {
			delete(keySet, k)
		}
	}
	return kept
}

func varNameOf(t Type) string {
	switch tv := t.(type) {
	case *TVar:
		return tv.Name
	case *TVar2:
		return tv.Name
	}
	return ""
}

// isLeafType returns true for types that don't contain subtypes needing recursive substitution.
func isLeafType(t Type) bool {
	switch t.(type) {
	case *TVar, *TVar2, *RowVar, *TCon:
		return true
	}
	return false
}
