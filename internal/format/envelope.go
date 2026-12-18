package format

import (
	"fmt"
	"sort"
	"unicode/utf8"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// envelope.go implements the token-anchored envelope: the formatter-owned
// structure that supplies the structural byte boundaries comment attachment
// needs. It derives all ranges from the byte-accurate lossless scan
// (lexer.CollectComments) plus verified rune-walk conversion of AST/token
// (line, column) positions into byte offsets — NEVER from AST Span fields
// (measured unusable at design time; see the design doc V15–V17).
//
// The two load-bearing premises are:
//  1. Column is a 1-based rune index into NFC-normalized source (lexer.readChar).
//  2. Every parser-recorded Pos is copied verbatim from a real token, so its
//     (line, column) converts EXACTLY to the byte offset of that token's text —
//     except for tokens whose positions point inside string-literal interiors
//     (interpolation-queue tokens), which are clamped to the enclosing region.
//
// Premise 1's exactness is enforced permanently by premise_sweep_test.go over
// the whole example corpus; premise 2's exception class is neutralized by
// literal-region clamping. Any residual inconsistency is a fail-closed
// envelope error, never a silent misattachment.

// EnvelopeError is a fail-closed envelope inconsistency. When one is returned the
// CLI leaves the file byte-identical (exit 2) rather than guess-attaching a
// comment. The Kind enables the envelope-error taxonomy (design §"Fail closed").
type EnvelopeError struct {
	Kind string // taxonomy tag: "anchor-out-of-range", "anchor-no-code-byte", "interp-comment", "unbalanced-bracket"
	Msg  string
}

func (e *EnvelopeError) Error() string { return e.Msg }

func envErr(kind, format string, args ...any) *EnvelopeError {
	return &EnvelopeError{Kind: kind, Msg: fmt.Sprintf(format, args...)}
}

// byteSpan is a half-open byte range [start, end) in normalized source.
type byteSpan struct {
	start, end int
}

// Envelope holds the per-file structural index derived from the normalized
// source bytes.
type Envelope struct {
	src          string                // normalized source
	lineStart    []int                 // byte offset of the first byte of each 1-based line (lineStart[0] unused)
	comments     []lexer.Comment       // every real comment, ascending
	regions      []lexer.LiteralRegion // literal regions, ascending, non-overlapping
	holes        []byteSpan            // interpolation-hole interiors, ascending, non-overlapping
	strSpans     []byteSpan            // merged string/quasiquote spans (regions + holes), ascending, non-overlapping
	nonCode      []byteSpan            // merged strSpans + comments, ascending, non-overlapping
	bracketMatch map[int]int           // lazily built O(N) map: opening bracket byte -> matching closing bracket byte
}

// NewEnvelope builds the envelope for source. The source is normalized here (the
// same boundary the lexer and collector use) so all offsets are consistent.
// It returns an EnvelopeError if the interpolation carve-out fires (a comment
// inside a `${...}` hole) — the caller must fail closed.
func NewEnvelope(source []byte) (*Envelope, error) {
	norm := string(lexer.Normalize(source))
	comments, regions := lexer.CollectComments(source)
	e := &Envelope{
		src:      norm,
		comments: comments,
		regions:  regions,
	}
	e.buildLineStarts()
	e.holes = e.computeInterpolationHoles()
	if err := e.checkInterpolationCarveOut(); err != nil {
		return nil, err
	}
	e.strSpans = e.computeStringSpans()
	e.nonCode = e.computeNonCodeSpans()
	return e, nil
}

// buildLineStarts records the byte offset at which each 1-based line begins.
// lineStart[1] == 0; lineStart[n+1] is one past the n-th '\n'.
func (e *Envelope) buildLineStarts() {
	e.lineStart = []int{0, 0} // index 0 unused; line 1 starts at byte 0
	for i := 0; i < len(e.src); i++ {
		if e.src[i] == '\n' {
			e.lineStart = append(e.lineStart, i+1)
		}
	}
}

// Comments returns the scanned comments (ascending by Start).
func (e *Envelope) Comments() []lexer.Comment { return e.comments }

// Source returns the normalized source the envelope indexes.
func (e *Envelope) Source() string { return e.src }

// offsetOf converts a 1-based (line, column) rune position into a byte offset in
// the normalized source, by walking `column-1` runes from the line start. It
// returns an envelope error if the position is out of range.
func (e *Envelope) offsetOf(line, column int) (int, error) {
	if line < 1 || line >= len(e.lineStart) {
		return 0, envErr("anchor-out-of-range", "line %d out of range (1..%d)", line, len(e.lineStart)-1)
	}
	if column < 1 {
		return 0, envErr("anchor-out-of-range", "column %d < 1", column)
	}
	pos := e.lineStart[line]
	for i := 0; i < column-1; i++ {
		if pos >= len(e.src) {
			return 0, envErr("anchor-out-of-range", "column %d past end of line %d", column, line)
		}
		if e.src[pos] == '\n' {
			return 0, envErr("anchor-out-of-range", "column %d past end of line %d", column, line)
		}
		_, size := utf8.DecodeRuneInString(e.src[pos:])
		pos += size
	}
	return pos, nil
}

// AnchorOf converts an AST position to a byte offset, clamping any anchor that
// lands inside a literal region to that region's start (the interpolation-queue
// token class, design V18). It returns an envelope error for an anchor that maps
// to no code byte.
func (e *Envelope) AnchorOf(p ast.Pos) (int, error) {
	off, err := e.offsetOf(p.Line, p.Column)
	if err != nil {
		return 0, err
	}
	if r := e.regionContaining(off); r != nil {
		return r.Start, nil
	}
	return off, nil
}

// regionContaining returns the literal region whose half-open range contains
// off, or nil. Regions are ascending and non-overlapping, so binary search is
// exact and O(log R).
func (e *Envelope) regionContaining(off int) *lexer.LiteralRegion {
	i := sort.Search(len(e.regions), func(i int) bool { return e.regions[i].End > off })
	if i < len(e.regions) && off >= e.regions[i].Start {
		return &e.regions[i]
	}
	return nil
}

// commentContaining returns the comment whose half-open range contains off, or
// nil. Comments are ascending and non-overlapping, so binary search is O(log C).
func (e *Envelope) commentContaining(off int) *lexer.Comment {
	i := sort.Search(len(e.comments), func(i int) bool { return e.comments[i].End > off })
	if i < len(e.comments) && off >= e.comments[i].Start {
		return &e.comments[i]
	}
	return nil
}

// spanContaining returns the span in a sorted, non-overlapping slice whose
// half-open range [start, end) contains off, or nil. O(log N).
func spanContaining(spans []byteSpan, off int) *byteSpan {
	i := sort.Search(len(spans), func(i int) bool { return spans[i].end > off })
	if i < len(spans) && off >= spans[i].start {
		return &spans[i]
	}
	return nil
}

// inStringSpan reports whether byte offset off lies within the full byte span of
// a string/quasiquote literal INCLUDING its interpolation holes and the `${`/`}`
// delimiters — i.e. anywhere between a literal's opening delimiter and its
// closing delimiter. Interpolation-queue token positions (design V18) point
// inside these spans (an IDENT inside `${text}` is anchored at the `{`); they are
// synthesized by the interpolation lexer and are NOT reliable code anchors, so
// the envelope treats the whole string span as opaque for anchoring. A comment
// can never occur inside a string span except in an interpolation hole, which is
// refused fail-closed (checkInterpolationCarveOut), so opacity here is safe.
func (e *Envelope) inStringSpan(off int) bool {
	return spanContaining(e.strSpans, off) != nil
}

// inNonCodeSpan reports whether byte offset off lies inside any string/quasiquote
// literal span OR any comment span.
func (e *Envelope) inNonCodeSpan(off int) bool {
	return spanContaining(e.nonCode, off) != nil
}

// nonCodeSpanContaining returns the merged non-code span (string literal or
// comment) containing off, or nil if off is a code byte.
func (e *Envelope) nonCodeSpanContaining(off int) *byteSpan {
	return spanContaining(e.nonCode, off)
}

// computeStringSpans merges the literal-region map plus interpolation holes into
// the full outer byte span of each string/quasiquote literal. Adjacent regions
// separated only by an interpolation hole (a region End that abuts a `${` and the
// hole running to the next region Start) belong to the SAME string and merge into
// one span. Called once in NewEnvelope.
func (e *Envelope) computeStringSpans() []byteSpan {
	intervals := make([]byteSpan, 0, len(e.regions)+len(e.holes))
	for _, r := range e.regions {
		intervals = append(intervals, byteSpan{start: r.Start, end: r.End})
	}
	for _, h := range e.holes {
		// A hole's `${` and `}` delimiters bracket it; extend the hole interval to
		// include them so it touches the adjacent regions and merges.
		start := h.start - 2 // include `${`
		if start < 0 {
			start = 0
		}
		intervals = append(intervals, byteSpan{start: start, end: h.end + 1}) // include `}`
	}
	return mergeSpans(intervals)
}

// computeNonCodeSpans merges strSpans and comments into a single sorted,
// non-overlapping slice of non-code byte spans. Called once in NewEnvelope.
func (e *Envelope) computeNonCodeSpans() []byteSpan {
	if len(e.strSpans) == 0 && len(e.comments) == 0 {
		return nil
	}
	intervals := make([]byteSpan, 0, len(e.strSpans)+len(e.comments))
	intervals = append(intervals, e.strSpans...)
	for _, c := range e.comments {
		intervals = append(intervals, byteSpan{start: c.Start, end: c.End})
	}
	return mergeSpans(intervals)
}

// mergeSpans sorts intervals by start and merges any overlapping or touching
// intervals into a minimal ascending non-overlapping slice.
func mergeSpans(intervals []byteSpan) []byteSpan {
	if len(intervals) == 0 {
		return nil
	}
	sort.Slice(intervals, func(i, j int) bool {
		if intervals[i].start != intervals[j].start {
			return intervals[i].start < intervals[j].start
		}
		return intervals[i].end < intervals[j].end
	})
	merged := []byteSpan{intervals[0]}
	for _, iv := range intervals[1:] {
		last := &merged[len(merged)-1]
		if iv.start <= last.end {
			if iv.end > last.end {
				last.end = iv.end
			}
		} else {
			merged = append(merged, iv)
		}
	}
	return merged
}

// checkInterpolationCarveOut enforces BINDING CONSTRAINT 2: if any comment falls
// inside a `${...}` interpolation hole, the whole file is refused fail-closed.
// Both e.comments and e.holes are sorted ascending and non-overlapping, so a
// linear two-pointer scan is exact and O(C + H).
func (e *Envelope) checkInterpolationCarveOut() error {
	hi := 0
	for _, c := range e.comments {
		for hi < len(e.holes) && e.holes[hi].end <= c.Start {
			hi++
		}
		if hi < len(e.holes) && c.Start >= e.holes[hi].start && c.Start < e.holes[hi].end {
			return envErr("interp-comment",
				"comment inside string interpolation ${...} at byte %d is not supported by ailang fmt", c.Start)
		}
	}
	return nil
}

// computeInterpolationHoles reconstructs, from the source and region map, the
// byte ranges of interpolation-hole interiors. A hole exists wherever a literal
// region is immediately followed (at its End byte) by a `{` in the source (the
// collector's pushRegion includes the `$` but stops before the `{`), running to
// the byte where the next literal region of the same string resumes.
//
// Rather than pair regions heuristically, we scan the source: every `${` at a
// byte position that is the End of a literal region opens a hole; the matching
// `}` (brace-depth aware, skipping nested literals via the region map and
// comments via the comment map) closes it.
func (e *Envelope) computeInterpolationHoles() []byteSpan {
	if len(e.regions) == 0 {
		return nil
	}
	var holes []byteSpan
	// Set of region-end offsets for O(1) "does a region end here?" checks.
	regionEnd := make(map[int]bool, len(e.regions))
	for _, r := range e.regions {
		regionEnd[r.End] = true
	}
	i := 0
	for i < len(e.src)-1 {
		if e.src[i] == '$' && e.src[i+1] == '{' && regionEnd[i+1] {
			// Hole opens after the `{`.
			holeStart := i + 2
			end := e.matchInterpClose(holeStart)
			holes = append(holes, byteSpan{start: holeStart, end: end})
			i = end
			continue
		}
		i++
	}
	return holes
}

// MinAnchor returns the minimum (leftmost) byte anchor over an AST node's whole
// subtree — the leftmost recorded token position. For `x + 42` the BinaryOp node
// is positioned at the operator `+`, so MinAnchor recovers `x` by walking
// children. It returns an envelope error if the node has no convertible anchor.
func (e *Envelope) MinAnchor(n ast.Node) (int, error) {
	min := -1
	visitAnchors(n, func(p ast.Pos) {
		if p.Line == 0 {
			return
		}
		off, err := e.AnchorOf(p)
		if err != nil {
			// A single unconvertible child anchor is tolerated if others convert;
			// only fail if NO anchor converts (checked after the walk).
			return
		}
		if min == -1 || off < min {
			min = off
		}
	})
	if min == -1 {
		return 0, envErr("anchor-no-code-byte", "node %T has no convertible anchor", n)
	}
	return min, nil
}

// WidenLeft applies closed-class left widening to a child's min-anchor: it moves
// left over a CLOSED token class that can only belong to this child — opening
// brackets whose byte-level match lies at/after the min-anchor, and the modifier
// keywords `export`/`pure`/`extern`. It STOPS at the hard left wall: the nearest
// enclosing-list open delimiter (parentOpen, a byte offset, or -1 for the file
// level). A child may never widen across a delimiter its PARENT owns. Comments
// before the first child therefore attach to the parent boundary 0, not the child.
//
// This is the load-bearing "hard left wall" clause (design V-Rev3, gemini-3-1-pro
// objection): in `[ /* C */ x ]`, x must NOT consume the list's `[`.
func (e *Envelope) WidenLeft(minAnchor, parentOpen int) int {
	pos := minAnchor
	for pos > 0 {
		// Skip whitespace immediately left.
		j := pos - 1
		for j >= 0 && (e.src[j] == ' ' || e.src[j] == '\t' || e.src[j] == '\n' || e.src[j] == '\r') {
			j--
		}
		if j < 0 {
			break
		}
		// Hard left wall: never cross the parent's open delimiter.
		if parentOpen >= 0 && j <= parentOpen {
			break
		}
		// Never widen into a literal region or comment.
		if e.inNonCodeSpan(j) {
			break
		}
		c := e.src[j]
		switch {
		case c == '[' || c == '(' || c == '{':
			// An opening bracket belongs to this child only if its match lies
			// at/after the current widened start (it wraps part of this child).
			match := e.matchBracket(j)
			if match >= pos {
				pos = j
				continue
			}
			return pos
		case isWordBoundaryLeft(e.src, j):
			// Check for a modifier keyword ending at j+1.
			if kw, start := e.wordEndingAt(j + 1); isModifierKeyword(kw) {
				pos = start
				continue
			}
			return pos
		default:
			return pos
		}
	}
	return pos
}

// matchBracket returns the byte offset of the closing bracket matching an opening
// bracket at open, doing byte-level matching over CODE bytes only (literal-region,
// interpolation-hole, and comment interiors are skipped via nonCode). Returns -1
// if unbalanced or if open is not a code-level opening bracket.
func (e *Envelope) matchBracket(open int) int {
	if open < 0 || open >= len(e.src) {
		return -1
	}
	switch e.src[open] {
	case '[', '(', '{':
	default:
		return -1
	}
	if e.bracketMatch == nil {
		e.buildBracketMatch()
	}
	if closeIdx, ok := e.bracketMatch[open]; ok {
		return closeIdx
	}
	return -1
}

// buildBracketMatch computes matching closing offsets for all code-level opening
// brackets in a single O(N) pass, skipping all non-code spans (strings and
// comments). Separate per-delimiter stacks preserve exact per-bracket-type
// matching semantics.
func (e *Envelope) buildBracketMatch() {
	e.bracketMatch = make(map[int]int)
	var parens, brackets, braces []int
	ncIdx := 0
	n := len(e.src)
	for i := 0; i < n; {
		for ncIdx < len(e.nonCode) && e.nonCode[ncIdx].end <= i {
			ncIdx++
		}
		if ncIdx < len(e.nonCode) && i >= e.nonCode[ncIdx].start {
			i = e.nonCode[ncIdx].end
			ncIdx++
			continue
		}
		switch e.src[i] {
		case '(':
			parens = append(parens, i)
		case ')':
			if k := len(parens); k > 0 {
				e.bracketMatch[parens[k-1]] = i
				parens = parens[:k-1]
			}
		case '[':
			brackets = append(brackets, i)
		case ']':
			if k := len(brackets); k > 0 {
				e.bracketMatch[brackets[k-1]] = i
				brackets = brackets[:k-1]
			}
		case '{':
			braces = append(braces, i)
		case '}':
			if k := len(braces); k > 0 {
				e.bracketMatch[braces[k-1]] = i
				braces = braces[:k-1]
			}
		}
		i++
	}
}

// wordEndingAt returns the identifier/keyword word ending exclusively at `end`
// and its start offset. Returns "" if the byte before `end` is not a word byte.
func (e *Envelope) wordEndingAt(end int) (string, int) {
	if end <= 0 || end > len(e.src) {
		return "", end
	}
	if !isWordByte(e.src[end-1]) {
		return "", end
	}
	start := end
	for start > 0 && isWordByte(e.src[start-1]) {
		start--
	}
	return e.src[start:end], start
}

// isWordByte reports whether b can appear in an identifier/keyword.
func isWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

// isWordBoundaryLeft reports whether the byte at j is the last byte of a word.
func isWordBoundaryLeft(src string, j int) bool {
	return j >= 0 && j < len(src) && isWordByte(src[j])
}

// isModifierKeyword reports whether kw is a closed-class declaration modifier
// that left-widening may absorb into a child.
func isModifierKeyword(kw string) bool {
	switch kw {
	case "export", "pure", "extern":
		return true
	default:
		return false
	}
}

// matchInterpClose returns the byte offset of the matching `}` for a hole opened
// at holeStart (one past `${`), tracking brace depth and skipping literal regions
// (nested strings) and comments so a `}` inside a nested string or comment does
// not close the hole prematurely.
func (e *Envelope) matchInterpClose(holeStart int) int {
	depth := 1
	i := holeStart
	for i < len(e.src) {
		if r := e.regionContaining(i); r != nil {
			i = r.End
			continue
		}
		if c := e.commentContaining(i); c != nil {
			i = c.End
			continue
		}
		switch e.src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i // exclusive of the `}` is the hole end
			}
		}
		i++
	}
	return i // unterminated: run to EOF
}
