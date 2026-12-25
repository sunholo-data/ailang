package bytecode

import "slices"

// Calls that a trace shows or hides (M-VM-SINGLE-ENGINE, phase 3b).
//
// A deep trace has an event when a function starts and when it returns, and no
// trace may hold a value that a labelled call passes or returns. The compiler
// notes both on the call (CallSite). The ordinary code does not look at them, so
// that a run without a trace costs nothing: to record one, the VM runs a copy of
// the image in which those calls are TRACED_CALL instructions (Traced).

// CallSite describes the call instruction at IP.
type CallSite struct {
	IP int
	// Name is what the trace calls the function, or "" for a call that is not
	// the program's own.
	Name string
	// Redact names the IFC labels of the values the call passes or returns.
	Redact string
	// Inst is the instruction itself. Only a copy made by Traced has it.
	Inst Instruction
}

func (i Instruction) isTailCall() bool {
	return i.Op() == OpTailCall || i.Op() == OpTailCallDirect ||
		i.Op() == OpWide && WideKind(i.B()) == WideTailCall
}

// Traced returns img for a run that is traced: img itself, or a copy that shares
// all but the prototypes it changes. calls says that the trace has function
// events, and then every call becomes a TRACED_CALL. Otherwise only the labelled
// ones do and, if there are any, the tail calls: a tail call may replace a frame
// that holds a label scope open.
func (img *BytecodeImage) Traced(calls bool) *BytecodeImage {
	labels := slices.ContainsFunc(img.Prototypes, func(p *FuncPrototype) bool {
		return slices.ContainsFunc(p.CallSites, func(s CallSite) bool { return s.Redact != "" })
	})
	if !calls && !labels {
		return img
	}
	out := *img
	out.Prototypes = make([]*FuncPrototype, len(img.Prototypes))
	for i, p := range img.Prototypes {
		out.Prototypes[i] = p.traced(calls)
	}
	return &out
}

func (p *FuncPrototype) traced(calls bool) *FuncPrototype {
	var out *FuncPrototype
	for i, s := range p.CallSites {
		inst := p.Instructions[s.IP]
		if !calls && s.Redact == "" && !inst.isTailCall() {
			continue
		}
		if out == nil {
			copied := *p
			out = &copied
			out.Instructions = slices.Clone(p.Instructions)
			out.CallSites = slices.Clone(p.CallSites)
		}
		out.CallSites[i].Inst = inst
		out.Instructions[s.IP] = Instruction(OpTracedCall) | Instruction(i)<<8
	}
	if out == nil {
		return p
	}
	return out
}

// TracedSite returns the call that the TRACED_CALL instruction inst stands for.
func (p *FuncPrototype) TracedSite(inst Instruction) *CallSite { return &p.CallSites[inst>>8] }
