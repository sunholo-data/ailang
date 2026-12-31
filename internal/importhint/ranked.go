package importhint

import (
	"fmt"
	"sort"
	"strings"
)

const maxRankedSuggestions = 4

// Candidate is one exported symbol of a module offered to the IMP010 ranker.
type Candidate struct {
	Name string `json:"name"`
	Sig  string `json:"sig,omitempty"`
	Kind string `json:"kind,omitempty"` // "func", "type", "ctor"
}

// IMP010Ranked builds the IMP010 suggestion suffix using typed candidates supplied
// by the producer (loader, linker, or REPL). Precedence matches IMP010:
// auto-imported builtin -> pre-1.0 rename hint -> wrong-module locator -> ranked
// candidate suggestions. If candidates is nil and SymbolsOf is wired, untyped
// stdlibindex candidates are used as fallback.
func IMP010Ranked(symbol, modID string, candidates []Candidate) string {
	hint, _ := IMP010RankedWithSuggestions(symbol, modID, candidates)
	return hint
}

// IMP010RankedWithSuggestions is IMP010Ranked plus the ranked candidate slice
// actually used to build the hint (nil when an earlier precedence branch fired or
// no candidate was close enough).
func IMP010RankedWithSuggestions(symbol, modID string, candidates []Candidate) (string, []Candidate) {
	if autoImportedBuiltins[symbol] {
		return fmt.Sprintf(" — '%s' is a builtin available in every module; remove it from the import list", symbol), nil
	}
	// A std name renamed before 1.0 names its replacement, even after the
	// deprecated alias is gone (M-V1-STDLIB-SURFACE-POLISH §6.3).
	if hint := RenameHint(symbol, modID); hint != "" {
		return hint, nil
	}
	if Locator != nil {
		var others []string
		for _, m := range Locator(symbol) {
			if m != modID {
				others = append(others, m)
			}
		}
		if len(others) > 0 {
			return fmt.Sprintf(" — '%s' is exported by %s; import it from there, not '%s'", symbol, strings.Join(others, ", "), modID), nil
		}
	}
	if candidates == nil && SymbolsOf != nil {
		names := SymbolsOf(modID)
		if len(names) > 0 {
			candidates = make([]Candidate, len(names))
			for i, name := range names {
				candidates[i] = Candidate{Name: name}
			}
		}
	}
	ranked := rankCandidates(symbol, modID, candidates)
	if len(ranked) == 0 {
		return "", nil
	}
	return formatRankedHint(modID, ranked), ranked
}

// rankCandidates selects up to maxRankedSuggestions exports matching want,
// ordered deterministically by tier:
//  0. normalised equality (case/underscore fold, e.g. nth_or -> nthOr)
//  1. abbreviation (want is a strict prefix of export, len(want) >= 2; e.g. ji -> jint)
//  2. export-is-prefix-of-want (shorter side >= 3; e.g. flushStdout -> flush)
//  3. Levenshtein edit distance <= 2
//  4. camelCase/snake_case word-token overlap (excluding module-name echo)
func rankCandidates(want, modID string, raw []Candidate) []Candidate {
	if want == "" || len(raw) == 0 {
		return nil
	}
	cands := dedupeSortCandidates(raw)
	wl := strings.ToLower(want)
	wn := normaliseName(want)

	var (
		tier0 []Candidate
		tier1 []Candidate
		tier2 []Candidate
		tier3 []levCandidate
		tier4 []overlapCandidate
	)

	wantWords := splitIdentWords(want)
	modBare := bareModuleName(modID)

	for _, c := range cands {
		if c.Name == "" || c.Name == want {
			continue
		}
		el := strings.ToLower(c.Name)

		if wn != "" && normaliseName(c.Name) == wn {
			tier0 = append(tier0, c)
			continue
		}
		if len(wl) >= 2 && len(el) > len(wl) && strings.HasPrefix(el, wl) {
			tier1 = append(tier1, c)
			continue
		}
		if len(el) >= 3 && len(wl) > len(el) && strings.HasPrefix(wl, el) {
			tier2 = append(tier2, c)
			continue
		}
		if d := levenshtein(wl, el); d <= 2 && d < len(wl) && d < len(el) {
			tier3 = append(tier3, levCandidate{
				cand:      c,
				dist:      d,
				exactDist: levenshtein(want, c.Name),
			})
			continue
		}
		if score := wordOverlapScore(want, wantWords, modBare, c.Name); score > 0 {
			tier4 = append(tier4, overlapCandidate{cand: c, score: score})
		}
	}

	sort.Slice(tier1, func(i, j int) bool {
		pi := strings.HasPrefix(tier1[i].Name, want)
		pj := strings.HasPrefix(tier1[j].Name, want)
		if pi != pj {
			return pi
		}
		di, dj := lenDiff(tier1[i].Name, want), lenDiff(tier1[j].Name, want)
		if di != dj {
			return di < dj
		}
		return tier1[i].Name < tier1[j].Name
	})

	sort.Slice(tier2, func(i, j int) bool {
		pi := strings.HasPrefix(want, tier2[i].Name)
		pj := strings.HasPrefix(want, tier2[j].Name)
		if pi != pj {
			return pi
		}
		di, dj := lenDiff(tier2[i].Name, want), lenDiff(tier2[j].Name, want)
		if di != dj {
			return di < dj
		}
		return tier2[i].Name < tier2[j].Name
	})

	sort.Slice(tier3, func(i, j int) bool {
		if tier3[i].dist != tier3[j].dist {
			return tier3[i].dist < tier3[j].dist
		}
		if tier3[i].exactDist != tier3[j].exactDist {
			return tier3[i].exactDist < tier3[j].exactDist
		}
		return tier3[i].cand.Name < tier3[j].cand.Name
	})

	sort.Slice(tier4, func(i, j int) bool {
		if tier4[i].score != tier4[j].score {
			return tier4[i].score > tier4[j].score
		}
		di, dj := lenDiff(tier4[i].cand.Name, want), lenDiff(tier4[j].cand.Name, want)
		if di != dj {
			return di < dj
		}
		return tier4[i].cand.Name < tier4[j].cand.Name
	})

	out := make([]Candidate, 0, maxRankedSuggestions)
	appendTier := func(cs []Candidate) {
		for _, c := range cs {
			if len(out) >= maxRankedSuggestions {
				return
			}
			out = append(out, c)
		}
	}
	appendTier(tier0)
	appendTier(tier1)
	appendTier(tier2)
	for _, lc := range tier3 {
		if len(out) >= maxRankedSuggestions {
			break
		}
		out = append(out, lc.cand)
	}
	for _, oc := range tier4 {
		if len(out) >= maxRankedSuggestions {
			break
		}
		out = append(out, oc.cand)
	}
	return out
}

type levCandidate struct {
	cand      Candidate
	dist      int
	exactDist int
}

type overlapCandidate struct {
	cand  Candidate
	score int
}

func dedupeSortCandidates(raw []Candidate) []Candidate {
	byName := make(map[string]Candidate, len(raw))
	for _, c := range raw {
		if c.Name == "" {
			continue
		}
		prev, exists := byName[c.Name]
		if !exists || candidatePriority(c) > candidatePriority(prev) {
			byName[c.Name] = c
		}
	}
	out := make([]Candidate, 0, len(byName))
	for _, c := range byName {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func candidatePriority(c Candidate) int {
	p := 0
	switch c.Kind {
	case "func":
		p = 30
	case "ctor":
		p = 20
	case "type":
		p = 10
	}
	if c.Sig != "" {
		p++
	}
	return p
}

func formatRankedHint(modID string, ranked []Candidate) string {
	top := ranked[0]
	if len(ranked) == 1 {
		if top.Sig == "" {
			return fmt.Sprintf(" — did you mean '%s'? (exported by '%s')", top.Name, modID)
		}
		return fmt.Sprintf(" — did you mean '%s'? (%s: %s)", top.Name, top.Name, top.Sig)
	}
	hasAnySig := false
	for _, c := range ranked {
		if c.Sig != "" {
			hasAnySig = true
			break
		}
	}
	rest := make([]string, 0, len(ranked)-1)
	for _, c := range ranked[1:] {
		rest = append(rest, formatCandidate(c))
	}
	if !hasAnySig {
		return fmt.Sprintf(" — did you mean '%s'? (exported by '%s'; also close: %s)", top.Name, modID, strings.Join(rest, ", "))
	}
	return fmt.Sprintf(" — did you mean '%s'? (%s; also close: %s)", top.Name, formatCandidate(top), strings.Join(rest, ", "))
}

func formatCandidate(c Candidate) string {
	if c.Sig != "" {
		return fmt.Sprintf("%s: %s", c.Name, c.Sig)
	}
	return c.Name
}
