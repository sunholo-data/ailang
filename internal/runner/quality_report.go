package runner

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// BytecodeQualityReport bundles all static bytecode/kernel/pipeline-warning
// signals collected in a single lowering+compilation pass for `ailang pkg quality`.
type BytecodeQualityReport struct {
	EvalOnly             []bytecode.EvalOnlyEntry
	KernelEligible       []string
	KernelRefused        map[string]string
	NonTailLinear        []pkg.PerfFinding
	PipelinePerfWarnings []pkg.PerfFinding
}

// AnalyzeBytecodeQuality lowers and compiles res once to gather:
//   - BC001 strict-bytecode evaluator-only reachability (PUB030),
//   - static WASM numeric kernel eligibility & refusal reasons (PUB032),
//   - static linear non-tail self-recursion findings (PUB040), and
//   - pipeline performance warnings such as LIST_TAKE_AFTER_FLATMAP (PUB041).
//
// Zero package code is executed and no WebAssembly module is instantiated.
func AnalyzeBytecodeQuality(res pipeline.Result) (*BytecodeQualityReport, error) {
	prog, err := lowerResult(res, "check")
	if err != nil {
		return nil, fmt.Errorf("bytecode compile: %w", err)
	}
	var img *bytecode.BytecodeImage
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("compile panic: %v", r)
			}
		}()
		img, err = compiler.Compile(prog)
	}()
	if err != nil {
		return nil, fmt.Errorf("bytecode compile: %w", err)
	}
	if err := img.Validate(); err != nil {
		return nil, fmt.Errorf("bytecode validate: %w", err)
	}

	entryModule := EntryModuleID(res)
	if entryModule == "" && len(res.Modules) > 0 {
		return nil, fmt.Errorf("internal: entry module not found among %d compiled modules", len(res.Modules))
	}

	roots := moduleProtoRoots(img, entryModule)
	rootSet := make(map[int]bool, len(roots))
	rootNames := make(map[string]bool, len(roots))
	for _, idx := range roots {
		rootSet[idx] = true
		p := img.Prototypes[idx]
		if !p.Ctor && !p.Value {
			rootNames[p.Name] = true
		}
	}

	elig := kernel.InspectEligibility(prog, kernel.Options{
		Types: img.ADTTypes,
		Keep: func(name string) bool {
			return rootNames[name]
		},
	})

	return &BytecodeQualityReport{
		EvalOnly:             img.EvalOnlyReachable(roots),
		KernelEligible:       elig.Eligible,
		KernelRefused:        elig.Refused,
		NonTailLinear:        auditNonTailLinearSelfRecursion(img, rootSet),
		PipelinePerfWarnings: extractPipelinePerfWarnings(res),
	}, nil
}

// auditNonTailLinearSelfRecursion inspects entry-module prototypes for PUB040:
// linear non-tail self-recursion (exactly 1 self-call site, non-tail, and 0
// tail self-call sites). Multi-call branching recursion (quicksort, mergesort,
// fibonacci, tree traversals) and non-replaceable effect frames are skipped to
// avoid false positives (M-REGISTRY-PERF-QUALITY-GATES D3).
func auditNonTailLinearSelfRecursion(img *bytecode.BytecodeImage, rootSet map[int]bool) []pkg.PerfFinding {
	var findings []pkg.PerfFinding
	for protoIdx, p := range img.Prototypes {
		if !rootSet[protoIdx] || p.EvalOnly || p.Ctor || p.Value {
			continue
		}
		if p.Frame != nil && !p.Frame.Replaceable() {
			continue
		}
		nonTailSelf, tailSelf, firstLine := countPrototypeSelfCalls(img, p, protoIdx)
		if nonTailSelf == 1 && tailSelf == 0 {
			line := firstLine
			if line == 0 {
				line = p.Line
			}
			findings = append(findings, pkg.PerfFinding{
				Code:     "PUB040",
				File:     p.File,
				Line:     line,
				Function: shortDisplayName(p.Name),
				Reason:   "linear non-tail self-recursion (O(N) stack); consider a tail-recursive accumulator",
			})
		}
	}
	return findings
}

func shortDisplayName(name string) string {
	disp := core.DisplayFuncName(name)
	if idx := strings.LastIndex(disp, "."); idx >= 0 && idx+1 < len(disp) {
		return disp[idx+1:]
	}
	return disp
}

// countPrototypeSelfCalls walks a prototype's bytecode instructions, skipping
// pseudo-instruction payload words, and counts non-tail vs tail self-calls.
func countPrototypeSelfCalls(img *bytecode.BytecodeImage, p *bytecode.FuncPrototype, protoIdx int) (nonTail, tail, firstLine int) {
	insns := p.Instructions
	for ip := 0; ip < len(insns); ip++ {
		inst := insns[ip]
		op := inst.Op()
		switch op {
		case bytecode.OpCallDirect:
			if int(inst.C()) < len(p.NestedProtos) && p.NestedProtos[inst.C()] == protoIdx {
				nonTail++
				if firstLine == 0 && ip < len(p.LineInfo) {
					firstLine = p.LineInfo[ip]
				}
			}
		case bytecode.OpTailCallDirect:
			if int(inst.C()) < len(p.NestedProtos) && p.NestedProtos[inst.C()] == protoIdx {
				tail++
			}
		case bytecode.OpCall:
			if isSelfClosureCall(p, ip, inst.A(), protoIdx) {
				nonTail++
				if firstLine == 0 && ip < len(p.LineInfo) {
					firstLine = p.LineInfo[ip]
				}
			}
		case bytecode.OpTailCall:
			if isSelfClosureCall(p, ip, inst.A(), protoIdx) {
				tail++
			}
		case bytecode.OpClosure:
			// Skip C capture pseudo-MOVE words following OpClosure.
			if int(inst.Bx()) < len(p.NestedProtos) {
				target := p.NestedProtos[inst.Bx()]
				if target >= 0 && target < len(img.Prototypes) {
					ip += int(img.Prototypes[target].NumCaptures)
				}
			}
		case bytecode.OpMakeRecord, bytecode.OpUpdateRecord:
			ip += int(inst.C())
		case bytecode.OpMakeADT:
			ip++ // skip OpADTType word
		case bytecode.OpWide:
			for ip+1 < len(insns) && insns[ip+1].Op() == bytecode.OpWideArg {
				ip++
			}
		}
	}
	return nonTail, tail, firstLine
}

// isSelfClosureCall scans backward from an OpCall/OpTailCall to see whether
// calleeReg was materialized by an OpClosure referencing protoIdx.
func isSelfClosureCall(p *bytecode.FuncPrototype, callIP int, calleeReg uint8, protoIdx int) bool {
	for j := callIP - 1; j >= 0; j-- {
		prev := p.Instructions[j]
		if prev.Op() == bytecode.OpClosure {
			if prev.A() != calleeReg {
				continue
			}
			return int(prev.Bx()) < len(p.NestedProtos) && p.NestedProtos[prev.Bx()] == protoIdx
		}
		if prev.A() == calleeReg {
			switch prev.Op() {
			case bytecode.OpJump, bytecode.OpJumpIfFalse, bytecode.OpReturn,
				bytecode.OpCall, bytecode.OpTailCall, bytecode.OpTailCallDirect,
				bytecode.OpADTType, bytecode.OpWideArg:
				continue
			default:
				return false
			}
		}
	}
	return false
}

func extractPipelinePerfWarnings(res pipeline.Result) []pkg.PerfFinding {
	type codedWarning interface {
		Code() string
	}
	type fileWarning interface {
		WarningFile() string
	}
	type posWarning interface {
		Position() (line, col int)
	}
	var out []pkg.PerfFinding
	for _, w := range res.Warnings {
		cw, ok := w.(codedWarning)
		if !ok || cw.Code() != "LIST_TAKE_AFTER_FLATMAP" {
			continue
		}
		var file string
		if fw, ok := w.(fileWarning); ok {
			file = fw.WarningFile()
		}
		var line int
		if pw, ok := w.(posWarning); ok {
			line, _ = pw.Position()
		}
		out = append(out, pkg.PerfFinding{
			Code:   "PUB041",
			File:   file,
			Line:   line,
			Reason: "LIST_TAKE_AFTER_FLATMAP: strict take(n, flatMap(...)) materializes all elements; prefer takeFlatMap",
		})
	}
	return out
}
