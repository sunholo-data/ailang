package compiler

import "github.com/sunholo-data/ailang/internal/bytecode"

// callSite records what a trace needs to know about the call instruction that
// is emitted next. Every call and tail call has a site, because the VM must be
// able to take over any of them (bytecode/trace_sites.go).
func (fc *funcCompiler) callSite(name, redact string) {
	fc.proto.CallSites = append(fc.proto.CallSites, bytecode.CallSite{
		IP: len(fc.proto.Instructions), Name: name, Redact: redact,
	})
}

// builtinSite is callSite for a built-in. A trace never shows the call itself,
// but an effect records its values, and a function argument may have effects.
func (fc *funcCompiler) builtinSite(op bytecode.OpCode, redact string) {
	if redact != "" && (op == bytecode.OpEffectCall || op == bytecode.OpBuiltinCallHOF) {
		fc.callSite("", redact)
	}
}
