package smt

import (
	"fmt"
	"strings"
)

// stringUFDecl builds the SMT-LIB declaration for an uninterpreted std/string
// function together with its quantifier-free, sound definition wrapper
// (M-VERIFY-STRING-BUILTINS-INTERPRETED).
//
// Why define-fun wrappers instead of global (forall ((s String)) ...) axioms?
// Quantified axioms over String-typed uninterpreted functions cause Z3's MBQI
// to loop until timeout on satisfiable (counterexample) queries, turning
// refutable mutants into solver timeouts. Defining $str_lower, $str_upper, and
// $str_trim as quantifier-free wrappers around uninterpreted *_raw functions
// gives exact semantics on "" and single ASCII characters [0..127] everywhere
// (including inside helper define-funs such as isLetter(c)) with zero MBQI
// overhead, while keeping non-ASCII and multi-character strings soundly
// uninterpreted (strengthened by per-call-site facts in stringFacts).
//
// Unicode soundness:
//   - Go strings.ToLower / strings.ToUpper perform 1:1 rune-by-rune mapping
//     (unicode.ToLower / unicode.ToUpper). On ASCII [0..127], ToLower maps
//     65..90 ('A'..'Z') to c+32 and fixes all other ASCII runes; ToUpper maps
//     97..122 ('a'..'z') to c-32 and fixes all other ASCII runes.
//   - Z3's str.to_code is exact on [0, 0x2FFFF], which strictly contains
//     ASCII [0..127]; the guard (<= 0 k) (<= k 127) excludes all non-ASCII
//     runes (including those > 0x2FFFF where Z3 returns -1).
//   - Cross-idempotence ($str_lower ($str_upper s)) = ($str_lower s) is
//     INTENTIONALLY OMITTED because it is unsound on Unicode: for '\u017F'
//     ('ſ'), ToUpper('\u017F') == 'S' and ToLower('S') == 's', whereas
//     ToLower('\u017F') == '\u017F'. Symmetrically for '\u0130' ('İ'),
//     ToUpper(ToLower('\u0130')) == 'I' != ToUpper('\u0130').
//
// IMPORTANT: every identifier starting with an uppercase letter inside the
// returned string must be a primitive SMT-LIB sort (String, Int, Seq, Bool),
// because placeUninterpretedDeclarations scans the declaration with
// sortRefPattern to decide whether it depends on a user datatype.
func stringUFDecl(name, symbol, params, result string) string {
	switch name {
	case strLower:
		return strings.Join([]string{
			`(declare-fun $str_lower_raw (String) String)`,
			`(define-fun $str_lower ((c String)) String (ite (= c "") "" (ite (= (str.len c) 1) (let ((k (str.to_code c))) (ite (and (<= 0 k) (<= k 127)) (ite (and (<= 65 k) (<= k 90)) (str.from_code (+ k 32)) c) ($str_lower_raw c))) ($str_lower_raw c))))`,
		}, "\n")
	case strUpper:
		return strings.Join([]string{
			`(declare-fun $str_upper_raw (String) String)`,
			`(define-fun $str_upper ((c String)) String (ite (= c "") "" (ite (= (str.len c) 1) (let ((k (str.to_code c))) (ite (and (<= 0 k) (<= k 127)) (ite (and (<= 97 k) (<= k 122)) (str.from_code (- k 32)) c) ($str_upper_raw c))) ($str_upper_raw c))))`,
		}, "\n")
	case strTrim:
		return strings.Join([]string{
			`(declare-fun $str_trim_raw (String) String)`,
			`(define-fun $str_trim ((s String)) String (ite (= s "") "" ($str_trim_raw s)))`,
		}, "\n")
	default:
		return fmt.Sprintf("(declare-fun %s (%s) %s)", symbol, params, result)
	}
}
