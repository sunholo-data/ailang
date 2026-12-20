package main

import (
	"crypto/sha256"
	"os"

	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/quickfix"
)

// maxCheckFixPasses bounds iterative quick-fix convergence so a file with many
// mechanical diagnostics converges in one `ailang check --fix` invocation
// without risking unbounded loops.
const maxCheckFixPasses = 128

// checkFixMode is `ailang check --fix`: applies compiler-verified mechanical
// edits (D2=a of M-AI-PREFERRED-LANGUAGE M2) in place before the final check.
var checkFixMode bool

// checkTextEdit aliases quickfix.TextEdit so `ailang check --json`,
// `ailang check --fix`, and `internal/lsp` share a single source of truth.
type checkTextEdit = quickfix.TextEdit

// attachQuickFixEdits enriches errors in out with deterministic mechanical
// TextEdits (read-only; never mutates disk).
func attachQuickFixEdits(out *checkJSONOutput) {
	if out == nil || out.Passed || out.File == "" || len(out.Errors) == 0 {
		return
	}
	raw, err := os.ReadFile(out.File)
	if err != nil {
		return
	}
	src := string(raw)
	for i := range out.Errors {
		if len(out.Errors[i].Edits) > 0 {
			continue
		}
		if edits := computeCheckEdits(out.Errors[i], out.File, src); len(edits) > 0 {
			out.Errors[i].Edits = edits
		}
	}
}

// computeCheckEdits delegates to the shared internal/quickfix engine.
func computeCheckEdits(entry checkJSONError, fallbackFile, src string) []checkTextEdit {
	return quickfix.ComputeEdits(quickfix.Diagnostic{
		Code:    entry.Code,
		Message: entry.Message,
		File:    entry.File,
		Line:    entry.Line,
		Column:  entry.Column,
	}, fallbackFile, src)
}

// applyCheckEdits delegates to the shared internal/quickfix engine.
func applyCheckEdits(src string, edits []checkTextEdit) (string, int) {
	return quickfix.ApplyEdits(src, edits)
}

// runCheckFix iteratively applies mechanical quick-fixes to filename (up to
// maxCheckFixPasses passes) until check passes, no further mechanical fixes
// apply, or a previously visited source state repeats (oscillation guard).
func runCheckFix(filename string, cfg pipeline.Config) (int, error) {
	return runFixLoop(filename, maxCheckFixPasses, func(src string) ([]checkTextEdit, error) {
		res, runErr := pipeline.Run(cfg, pipeline.Source{
			Code:     src,
			Filename: filename,
			IsREPL:   false,
		})
		var entries []checkJSONError
		if runErr != nil {
			entries = pipelineErrorsToCheckJSON(runErr, filename)
		} else if len(res.Errors) > 0 {
			for _, e := range res.Errors {
				entries = append(entries, errorToCheckJSONError(e, filename))
			}
		} else {
			return nil, nil // clean!
		}
		var edits []checkTextEdit
		hasHashComment := false
		for _, entry := range entries {
			if entry.Code == "PAR_HASH_COMMENT" {
				hasHashComment = true
			}
			edits = append(edits, computeCheckEdits(entry, filename, src)...)
		}
		// Batch all safe whole-line `#` comments in the same pass when the
		// parser surfaces PAR_HASH_COMMENT so large files converge in O(1)
		// passes instead of re-running the full pipeline once per line.
		if hasHashComment {
			edits = append(edits, quickfix.BatchHashCommentEdits(filename, src)...)
		}
		return edits, nil
	})
}

// runFixLoop applies edits returned by computePass until no edits remain,
// edits make no change, a previously visited source hash repeats (oscillation
// guard), or maxPasses is reached.
func runFixLoop(filename string, maxPasses int, computePass func(src string) ([]checkTextEdit, error)) (int, error) {
	totalApplied := 0
	visited := make(map[[sha256.Size]byte]bool)
	for pass := 0; pass < maxPasses; pass++ {
		raw, err := os.ReadFile(filename)
		if err != nil {
			return totalApplied, err
		}
		src := string(raw)
		visited[sha256.Sum256(raw)] = true

		edits, err := computePass(src)
		if err != nil {
			return totalApplied, err
		}
		if len(edits) == 0 {
			break
		}
		updated, n := applyCheckEdits(src, edits)
		if n == 0 || updated == src {
			break
		}
		updatedHash := sha256.Sum256([]byte(updated))
		if visited[updatedHash] {
			break // oscillation guard: do not revisit a previously seen state
		}
		visited[updatedHash] = true
		if err := os.WriteFile(filename, []byte(updated), 0o644); err != nil {
			return totalApplied, err
		}
		totalApplied += n
	}
	return totalApplied, nil
}
