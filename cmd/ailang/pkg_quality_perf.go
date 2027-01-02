package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/runner"
)

// measureBytecodeAndPerf runs a single lowering+bytecode compilation pass per
// package source file to collect PUB030 strict-bytecode issues, PUB032 WASM
// numeric kernel eligibility with grouped refusal reasons, and PUB040–PUB042
// static performance findings. Zero package code is executed.
func measureBytecodeAndPerf(absDir string, sourceFiles []string, in *pkg.QualityInputs) {
	sbRes := &pkg.StrictBytecodeResult{Checked: true, OK: true}
	seenIssues := make(map[string]bool)
	kernelEligible := make(map[string]bool)
	kernelRefused := make(map[string]string)
	seenNonTail := make(map[string]bool)
	seenPipe := make(map[string]bool)
	perf := &pkg.PerfInputs{}

	if quad, unbounded, aErr := pkg.AuditPerfSourceFiles(absDir, sourceFiles); aErr == nil {
		perf.QuadraticLoops = quad
		perf.UnboundedEffect = unbounded
	}

	for _, file := range sourceFiles {
		content, err := os.ReadFile(file)
		if err != nil {
			sbRes.OK = false
			sbRes.Error = fmt.Sprintf("read %s: %v", file, err)
			in.StrictBytecode = sbRes
			return
		}
		cfg := pipeline.Config{
			DryLink:      true,
			RelaxModules: true,
			PackageDir:   absDir,
		}
		pr, err := pipeline.Run(cfg, pipeline.Source{Code: string(content), Filename: file})
		if err != nil {
			sbRes.OK = false
			sbRes.Error = fmt.Sprintf("%s: %v", filepath.Base(file), err)
			in.StrictBytecode = sbRes
			return
		}
		if len(pr.Errors) > 0 {
			sbRes.OK = false
			sbRes.Error = fmt.Sprintf("%s: %v", filepath.Base(file), pr.Errors[0])
			in.StrictBytecode = sbRes
			return
		}
		bq, bqErr := runner.AnalyzeBytecodeQuality(pr)
		if bqErr != nil {
			sbRes.OK = false
			sbRes.Error = fmt.Sprintf("%s: %v", filepath.Base(file), bqErr)
			in.StrictBytecode = sbRes
			return
		}

		for _, e := range bq.EvalOnly {
			loc := relSlashPath(absDir, e.File)
			item := e.Name
			if loc != "" && e.Line > 0 {
				item = fmt.Sprintf("%s (%s:%d): %s", e.Name, loc, e.Line, e.Reason)
			} else if e.Reason != "" {
				item = fmt.Sprintf("%s: %s", e.Name, e.Reason)
			}
			if !seenIssues[item] {
				seenIssues[item] = true
				sbRes.Issues = append(sbRes.Issues, item)
			}
		}

		for _, fnName := range bq.KernelEligible {
			kernelEligible[fnName] = true
			delete(kernelRefused, fnName)
		}
		for fnName, reason := range bq.KernelRefused {
			if !kernelEligible[fnName] {
				kernelRefused[fnName] = reason
			}
		}

		for _, f := range bq.NonTailLinear {
			f.File = relSlashPath(absDir, f.File)
			key := f.String()
			if !seenNonTail[key] {
				seenNonTail[key] = true
				perf.NonTailLinear = append(perf.NonTailLinear, f)
			}
		}

		for _, w := range bq.PipelinePerfWarnings {
			w.File = relSlashPath(absDir, w.File)
			key := w.String()
			if !seenPipe[key] {
				seenPipe[key] = true
				perf.PipelineWarns = append(perf.PipelineWarns, w)
			}
		}
	}

	if len(sbRes.Issues) > 0 {
		sort.Strings(sbRes.Issues)
		sbRes.OK = false
	}
	in.StrictBytecode = sbRes

	totalKernels := len(kernelEligible) + len(kernelRefused)
	if totalKernels > 0 {
		in.KernelEligibility = &pkg.KernelEligibility{
			Eligible: len(kernelEligible),
			Total:    totalKernels,
			Reasons:  pkg.SummarizeKernelRefusals(kernelRefused),
		}
	}

	sortPerfSlice(perf.NonTailLinear)
	sortPerfSlice(perf.PipelineWarns)
	if len(perf.NonTailLinear) > 0 || len(perf.QuadraticLoops) > 0 ||
		len(perf.PipelineWarns) > 0 || len(perf.UnboundedEffect) > 0 {
		in.Perf = perf
	}
}

func relSlashPath(absDir, p string) string {
	if p == "" {
		return ""
	}
	if rel, err := filepath.Rel(absDir, p); err == nil {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(p)
}

func sortPerfSlice(fs []pkg.PerfFinding) {
	sort.SliceStable(fs, func(i, j int) bool {
		if fs[i].File != fs[j].File {
			return fs[i].File < fs[j].File
		}
		if fs[i].Line != fs[j].Line {
			return fs[i].Line < fs[j].Line
		}
		if fs[i].Function != fs[j].Function {
			return fs[i].Function < fs[j].Function
		}
		return fs[i].Reason < fs[j].Reason
	})
}
