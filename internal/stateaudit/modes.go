package stateaudit

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/sunholo-data/ailang/internal/core"
)

// String modes (design Component 2). A string field of a state record is a
// mode when every attributed access compares it (==, !=, a literal match)
// only with string literals and every write assigns it a literal, a copy of
// the same field, or a parameter of a function every in-module call of which
// passes a literal for it (one level). Any other comparison or write makes
// the field data (not reported). Any other use leaves it unresolved. There
// is no upper size limit; fewer than two values is a constant, not a mode.

// modeScan is what the module says about one string field.
type modeScan struct {
	values  map[string]bool
	lines   []int
	open    bool  // compared or assigned with a non-literal: data
	litSeen bool  // at least one literal written (directly or via a helper)
	unrecog []int // unrecognised uses
	within  bool  // a followed helper is exported
}

func (w *walker) modeFindings(s *stateRecord) []Finding {
	var out []Finding
	for _, f := range w.fieldsOfKind(s.key, "string") {
		m := w.scanMode(s.key, f)
		if m.open || !m.litSeen || len(m.values) < 2 {
			continue
		}
		vals := make([]string, 0, len(m.values))
		for v := range m.values {
			vals = append(vals, v)
		}
		sort.Strings(vals)
		fd := Finding{
			Record:       s.name,
			Through:      s.through,
			Field:        f,
			Values:       vals,
			WithinModule: s.exported || m.within,
		}
		if len(m.unrecog) > 0 {
			fd.Kind = KindUnresolved
			fd.Reason = fmt.Sprintf("%s.%s is used in a shape the matcher does not recognise", s.name, f)
			fd.Lines = sortedLines(m.unrecog)
		} else {
			fd.Kind = KindMode
			fd.Suggestion = suggestSumType(f, vals)
			fd.Lines = sortedLines(m.lines)
		}
		out = append(out, fd)
	}
	return out
}

// scanMode gathers the comparisons and writes of rec.field.
func (w *walker) scanMode(rec, field string) modeScan {
	m := modeScan{values: map[string]bool{}}
	for _, a := range w.accesses {
		if a.rec != rec || a.field != field {
			continue
		}
		for v, ls := range a.cmpLits {
			m.values[v] = true
			m.lines = append(m.lines, ls...)
		}
		if len(a.cmpOpen) > 0 {
			m.open = true
		}
		m.unrecog = append(m.unrecog, a.unrecog...)
	}
	for _, wr := range w.writes {
		if wr.rec != rec {
			continue
		}
		v, ok := wr.fields[field]
		if !ok {
			continue
		}
		switch v.kind {
		case valLit:
			s, isStr := v.lit.(string)
			if !isStr {
				m.open = true
				continue
			}
			m.values[s] = true
			m.litSeen = true
			m.lines = append(m.lines, wr.line)
		case valCopy:
		case valParam:
			w.followParam(v, &m)
			m.lines = append(m.lines, wr.line)
		default:
			m.open = true
		}
	}
	return m
}

// followParam adds the literals every in-module call of v.fn passes for
// parameter v.idx; a function used as a value, never called, or called
// with a non-literal there makes the field data.
func (w *walker) followParam(v value, m *modeScan) {
	calls := w.calls[v.fn]
	if w.escaped[v.fn] || len(calls) == 0 {
		m.open = true
		return
	}
	for _, c := range calls {
		if v.idx >= len(c.args) {
			m.open = true
			return
		}
		lit, ok := c.args[v.idx].(*core.Lit)
		s, isStr := "", false
		if ok && lit.Kind == core.StringLit {
			s, isStr = lit.Value.(string)
		}
		if !isStr {
			m.open = true
			return
		}
		m.values[s] = true
		m.litSeen = true
		m.lines = append(m.lines, c.line)
	}
	if meta := w.in.Core.Meta[v.fn]; meta != nil && meta.IsExport {
		m.within = true
	}
}

// suggestSumType renders `type Mode = A | B` for a mode field's values.
func suggestSumType(field string, vals []string) string {
	used := map[string]int{}
	ctors := make([]string, 0, len(vals))
	for _, v := range vals {
		c := ctorName(v)
		used[c]++
		if n := used[c]; n > 1 {
			c = fmt.Sprintf("%s%d", c, n)
		}
		ctors = append(ctors, c)
	}
	return fmt.Sprintf("type %s = %s", ctorName(field), strings.Join(ctors, " | "))
}

// ctorName turns a literal into a constructor name: "afterBackslash" →
// "AfterBackslash", "hex-1" → "Hex1", "" → "Empty", "2col" → "V2col".
func ctorName(s string) string {
	var b strings.Builder
	upper := true
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			upper = true
			continue
		}
		if upper {
			r = unicode.ToUpper(r)
			upper = false
		}
		b.WriteRune(r)
	}
	out := b.String()
	if out == "" {
		return "Empty"
	}
	if unicode.IsDigit([]rune(out)[0]) {
		return "V" + out
	}
	return out
}
