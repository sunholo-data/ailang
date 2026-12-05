package stateaudit

// Implied flags (design Component 3). For bool fields a, b of a state record
// S, `b ⇒ a` is reported only when it is an inductive invariant of every
// write to S in the module: each construction or update setting a or b is
// classified, and a single write that is not shown to preserve it — a
// parameter, a call, another record's field, any computed value, a literal
// that can create (a=false, b=true) — suppresses the pair.
//
// The pair must also be non-vacuous: some write sets b to true and some
// write sets a to false; otherwise one of the flags is a constant and the
// pair is not a hidden state.

// abs is the abstract value a write leaves in a flag.
type abs int

const (
	absUnknown abs = iota
	absTrue
	absFalse
	absSame // unchanged from the base S value, which holds the invariant
)

func (w *walker) flagFindings(s *stateRecord) []Finding {
	bools := w.fieldsOfKind(s.key, "bool")
	var out []Finding
	for _, b := range bools {
		for _, a := range bools {
			if a == b || w.unattrWrites[a] || w.unattrWrites[b] {
				continue
			}
			if lines, ok := w.implies(s.key, b, a); ok {
				out = append(out, Finding{
					Kind:         KindImpliedFlag,
					Record:       s.name,
					Through:      s.through,
					Field:        b,
					Implies:      a,
					Lines:        sortedLines(lines),
					WithinModule: s.exported,
				})
			}
		}
	}
	return out
}

// implies decides whether every write to rec preserves `b ⇒ a`, returning
// the lines of the writes that set either flag.
func (w *walker) implies(rec, b, a string) ([]int, bool) {
	var lines []int
	sawBTrue, sawAFalse := false, false
	for _, wr := range w.writes {
		if wr.rec != rec {
			continue
		}
		av, aSet := wr.fields[a]
		bv, bSet := wr.fields[b]
		if !aSet && !bSet {
			continue
		}
		na := flagAfter(wr, a, av, aSet)
		nb := flagAfter(wr, b, bv, bSet)
		if nb == absTrue {
			sawBTrue = true
		}
		if na == absFalse {
			sawAFalse = true
		}
		if !(nb == absFalse || na == absTrue || (na == absSame && nb == absSame)) {
			return nil, false
		}
		lines = append(lines, wr.line)
	}
	return lines, sawBTrue && sawAFalse
}

// flagAfter is the value a write leaves in one flag. An update that does
// not set it, or copies it from its own base, leaves it unchanged — known
// when an enclosing guard on the same base fixes it.
func flagAfter(wr *write, field string, v value, set bool) abs {
	same := false
	switch {
	case !set:
		same = wr.isUpdate
	case v.kind == valLit:
		if bv, ok := v.lit.(bool); ok {
			if bv {
				return absTrue
			}
			return absFalse
		}
	case v.kind == valCopy:
		same = wr.isUpdate && wr.base != "" && v.src.base == wr.base
	}
	if !same {
		return absUnknown
	}
	if known, ok := wr.facts[field]; ok {
		if known {
			return absTrue
		}
		return absFalse
	}
	return absSame
}
