package eval_harness

import "regexp"

// compileFailureRe matches the stderr of an `ailang run` that never reached execution: the
// phase labels the CLI prints ("parse errors in", "type error in", "module loading error")
// and the error-code families that only compile-time phases emit (parser, module, type
// checker, loader, imports, elaboration, linking, desugaring). Runtime families (RT, EVA,
// CTR) are deliberately absent.
var compileFailureRe = regexp.MustCompile(
	`parse error|type error|syntax error|module loading error|` +
		`\b(?:PAR|MOD|TC|LDR|IMP|ELB|LNK|DSG)(?:\d{3}\b|_[A-Z0-9_]+)`)

// IsCompileFailure reports whether a failed run's output shows the program did not compile.
//
// It is the ONE classifier for both the standard runner and the agent grade probe. They used
// to carry separate substring lists that knew only "parse error" / "type error", so an import
// error such as `Error: IMP010: symbol 'X' not exported by 'std/net'` was banked with
// compile_ok=true and reported as a runtime error (measured 2026-11-28, api_call_json).
func IsCompileFailure(output string) bool {
	return compileFailureRe.MatchString(output)
}
