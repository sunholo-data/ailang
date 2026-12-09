// Package importhint builds the actionable suffix appended to IMP010 "symbol not exported by"
// errors, steering an agent away from the two import mistakes that loop it: importing a builtin
// that is already auto-imported, or importing a real symbol from the wrong module.
//
// It is shared by the loader and the linker — the two IMP010 producers — so the hint is identical
// on both paths (the loader path fires first during module loading; the linker path during link).
// A leaf package: it carries no dependency on the stdlib filesystem scan (that arrives via the
// injected Locator), so neither internal/loader nor internal/link gains one. M-AGENT-STUCK-FIXES M2.
package importhint

import (
	"fmt"
	"strings"
)

// autoImportedBuiltins are values bound in every module without an import. Importing one
// (e.g. `import std/string (show)`) is itself the bug behind an IMP010 loop a benchmark agent
// spun on. Verified empirically: of the prelude class methods only `show` is exposed as a bare
// callable — the rest (eq/lt/add/...) are operator-dispatched, and print/println live in std/io.
var autoImportedBuiltins = map[string]bool{"show": true}

// Locator, when set, returns the stdlib module paths that export a symbol. Wired to
// stdlibindex.Modules from the CLI (cmd/ailang/diagnostics_wiring.go) so this package keeps no
// filesystem-scan dependency — mirrors types.ImportSuggester.
var Locator func(string) []string

// SymbolsOf, when set, returns the symbols a given module exports (wired to
// stdlibindex.SymbolsOf). Used to suggest a close-named export when the requested
// symbol exists nowhere — e.g. `flushStdout` -> `flush`. This keeps ONE canonical
// name per operation (no duplicate aliases) while still rescuing a cold-start miss.
var SymbolsOf func(modID string) []string

// ModuleLocator, when set, returns ALL stdlib module paths (e.g. "std/clock"),
// sorted. Wired to stdlibindex.AllModules from the CLI so this leaf package keeps
// no filesystem-scan dependency. Used by ModuleSuggestion to catch a mistyped
// stdlib MODULE name (e.g. `import std/time` -> `std/clock`), the analogue of
// SymbolsOf for symbols. M-DX-AI-DISCOVERY M3.
var ModuleLocator func() []string

// moduleAliases maps a common WRONG stdlib module name (the bare name after
// "std/") to its correct AILANG module — the curated-data analogue of
// autoImportedBuiltins. These are alias slips where the intended module is NOT a
// close edit-distance match (e.g. time->clock is edit-distance 5, so only the
// alias table catches it). Alias hits ALWAYS outrank a Levenshtein hit.
var moduleAliases = map[string]string{
	"time":    "clock",
	"date":    "datetime",
	"dates":   "datetime",
	"http":    "net",
	"url":     "net",
	"regexp":  "regex",
	"strings": "string",
	"lists":   "list",
	"arrays":  "array",
	"os":      "process",
	"sys":     "process",
}

// ModuleSuggestion returns the single best "did you mean: std/<X>?" module for a
// mistyped stdlib module name (the bare name after "std/", e.g. "time"), or "" if
// there is no confident match (a genuinely-unknown module gets no misleading line).
//
// Ranking, deterministic:
//  1. Curated alias table (moduleAliases) — always wins if it hits.
//  2. Levenshtein <= 2 against the live module list (ModuleLocator), if wired.
//     Among equal distances, the lexicographically-smallest module wins (the
//     module list is sorted, so a stable first-min scan is lexicographic).
//
// Returns the FULL module path (e.g. "std/clock").
func ModuleSuggestion(bareName string) string {
	name := strings.ToLower(strings.TrimSpace(bareName))
	if name == "" {
		return ""
	}
	if alias, ok := moduleAliases[name]; ok {
		return "std/" + alias
	}
	if ModuleLocator == nil {
		return ""
	}
	bestDist := 3 // accept edit distance <= 2 only
	best := ""
	for _, m := range ModuleLocator() {
		bare := strings.ToLower(strings.TrimPrefix(m, "std/"))
		if bare == name {
			continue // exact match is not a "did you mean"
		}
		if d := levenshtein(name, bare); d < bestDist {
			bestDist, best = d, m
		}
	}
	return best
}

// IMP010 returns the suffix to append to an IMP010 "not exported by" message, or "" when neither
// import mistake applies (a genuinely unknown symbol gets no misleading hint).
func IMP010(symbol, modID string) string {
	if autoImportedBuiltins[symbol] {
		return fmt.Sprintf(" — '%s' is a builtin available in every module; remove it from the import list", symbol)
	}
	// A std name renamed before 1.0 names its replacement, even after the
	// deprecated alias is gone (M-V1-STDLIB-SURFACE-POLISH §6.3).
	if hint := RenameHint(symbol, modID); hint != "" {
		return hint
	}
	if Locator != nil {
		var others []string
		for _, m := range Locator(symbol) {
			if m != modID {
				others = append(others, m)
			}
		}
		if len(others) > 0 {
			return fmt.Sprintf(" — '%s' is exported by %s; import it from there, not '%s'", symbol, strings.Join(others, ", "), modID)
		}
	}
	// The symbol exists in no module. Rescue a close cold-start miss by suggesting
	// the nearest export of the module the user aimed at (e.g. flushStdout -> flush),
	// rather than shipping a duplicate alias.
	if SymbolsOf != nil {
		if best := closestExportWithMod(symbol, modID, SymbolsOf(modID)); best != "" {
			return fmt.Sprintf(" — did you mean '%s'? (exported by '%s')", best, modID)
		}
	}
	return ""
}

// Closest returns the candidate most likely intended for `want` (prefix match,
// then edit distance <= 2), or "" when none is close. Shared by the
// typechecker's unknown-constructor diagnostic (TC_MATCH_001).
func Closest(want string, candidates []string) string {
	return closestExport(want, candidates)
}

// closestExport returns the export most likely intended for `want`, or "" when no
// export is close enough (a genuinely unknown symbol gets no misleading hint).
// Signals, strongest first: the same name up to case and underscores
// (nth_or↔nthOr — the snake_case→camelCase renames, which a prefix match would
// send to `nth`), then a prefix relationship (flushStdout↔flush, shorter side
// ≥3 chars), then a small Levenshtein distance (catches transposition/typo misses).
func closestExport(want string, exports []string) string {
	return closestExportWithMod(want, "", exports)
}

func closestExportWithMod(want, modID string, exports []string) string {
	wl := strings.ToLower(want)
	if wn := normaliseName(want); wn != "" {
		for _, e := range exports {
			if e != want && normaliseName(e) == wn {
				return e
			}
		}
	}
	best := ""
	for _, e := range exports {
		el := strings.ToLower(e)
		if el == wl {
			continue
		}
		shorter := len(el)
		if len(wl) < shorter {
			shorter = len(wl)
		}
		if shorter >= 3 && (strings.HasPrefix(wl, el) || strings.HasPrefix(el, wl)) {
			if best == "" || lenDiff(e, want) < lenDiff(best, want) {
				best = e
			}
		}
	}
	if best != "" {
		return best
	}
	bestDist := 3 // only accept edit distance <= 2
	for _, e := range exports {
		if d := levenshtein(wl, strings.ToLower(e)); d < bestDist {
			bestDist, best = d, e
		}
	}
	if best != "" {
		return best
	}
	// Fallback: camelCase/snake_case word-token overlap (e.g. nthChar -> charAt,
	// parseInt -> stringToInt). Requires either a >=4-char shared word or a
	// >=3-char exact word match on a multi-word identifier, so single unrelated
	// words ("nope", "zzqqxx") still return "".
	return closestByWordOverlap(want, modID, exports)
}

// closestByWordOverlap matches compound identifiers that share meaningful
// camelCase/snake_case word tokens with an export (e.g. nthChar -> charAt).
// modID, when non-empty (e.g. "std/string"), suppresses module-name echo tokens
// ("string" in std/string) so they cannot outscore substantive words like "length"
// or fabricate misleading suggestions on unrelated symbols.
func closestByWordOverlap(want, modID string, exports []string) string {
	wantWords := splitIdentWords(want)
	if len(wantWords) == 0 {
		return ""
	}
	modBare := ""
	if modID != "" {
		if idx := strings.LastIndex(modID, "/"); idx >= 0 {
			modBare = strings.ToLower(modID[idx+1:])
		} else {
			modBare = strings.ToLower(modID)
		}
	}
	best := ""
	bestScore := 0
	for _, e := range exports {
		if strings.EqualFold(e, want) {
			continue
		}
		expWords := splitIdentWords(e)
		score := 0
		for _, ww := range wantWords {
			if modBare != "" && ww == modBare {
				continue
			}
			for _, ew := range expWords {
				if modBare != "" && ew == modBare {
					continue
				}
				if ww == ew {
					if len(ww) >= 4 || (len(ww) >= 3 && len(wantWords) >= 2) {
						score += len(ww) * 2
					}
				} else if len(ww) >= 4 && len(ew) >= 4 && (strings.HasPrefix(ew, ww) || strings.HasPrefix(ww, ew)) {
					score += len(ww)
				}
			}
		}
		if score > bestScore || (score > 0 && score == bestScore && lenDiff(e, want) < lenDiff(best, want)) {
			bestScore = score
			best = e
		}
	}
	return best
}

// splitIdentWords splits a camelCase or snake_case identifier into lowercase word tokens.
func splitIdentWords(s string) []string {
	var words []string
	var cur []byte
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' || c == '-' {
			flush()
			continue
		}
		if c >= 'A' && c <= 'Z' && len(cur) > 0 {
			flush()
		}
		cur = append(cur, c)
	}
	flush()
	return words
}

// normaliseName folds case and drops underscores: nth_or, nthOr and NTHOR all
// normalise to "nthor".
func normaliseName(s string) string {
	return strings.ReplaceAll(strings.ToLower(s), "_", "")
}

func lenDiff(a, b string) int {
	if d := len(a) - len(b); d >= 0 {
		return d
	} else {
		return -d
	}
}

// EditDistance is the Levenshtein distance between a and b, for callers that
// rank their own candidates (the elaborator's type-name suggestions).
func EditDistance(a, b string) int { return levenshtein(a, b) }

func levenshtein(a, b string) int {
	if a == b {
		return 0
	}
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = prev[j] + 1
			if v := cur[j-1] + 1; v < cur[j] {
				cur[j] = v
			}
			if v := prev[j-1] + cost; v < cur[j] {
				cur[j] = v
			}
		}
		prev = cur
	}
	return prev[len(b)]
}
