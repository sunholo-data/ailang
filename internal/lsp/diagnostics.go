package lsp

import (
	"errors"
	"github.com/sunholo-data/ailang/internal/strutil"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/quickfix"
	"github.com/sunholo-data/ailang/internal/types"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
)

// embeddedLocRe extracts an embedded "at <file>:<line>:<col>:" span from
// non-Report compiler errors (e.g. `++ operator at file:line:col: ...` or
// `undefined variable: x at file:line:col`) so LSP diagnostics and range-
// filtered codeAction requests land on the exact offending line/column.
var embeddedLocRe = strutil.NewLazyRegexp(`\bat ((?:[A-Za-z]:)?[^\s:]+):(\d+):(\d+)(?::|\b)`)

// DiagnosticSource is the value placed in protocol.Diagnostic.Source so
// editors can disambiguate AILANG-checker output from other LSP servers
// running against the same file.
const DiagnosticSource = "ailang"

// lspPipelineConfig returns the pipeline.Config that every LSP handler
// uses when invoking pipeline.Run. The single notable setting is
// RelaxModules: the LSP receives absolute file URIs from the editor and
// has no reliable way to compute the relative-to-project-root path the
// strict module-path check expects — so MOD010 would fire on essentially
// every file we open and drown out real diagnostics. Strict checking
// remains the right default for `ailang check`; the LSP wants navigation
// + real edit-time feedback, not deployment-shape gatekeeping.
func lspPipelineConfig() pipeline.Config {
	return pipeline.Config{
		RelaxModules: true,
	}
}

// runPipelineForDiagnostics runs the type-check pipeline on the given source
// and returns LSP diagnostics derived from any structured errors it
// produces. Exhaustiveness warnings come back as DiagnosticSeverityWarning;
// type/elaborator errors as DiagnosticSeverityError.
//
// The path is the on-disk filename (used for span filtering — diagnostics
// for OTHER files are dropped, since LSP diagnostics are URI-scoped).
func runPipelineForDiagnostics(path string, code string) []protocol.Diagnostic {
	cfg := lspPipelineConfig()
	src := pipeline.Source{
		Code:     code,
		Filename: path,
	}

	result, topErr := pipeline.Run(cfg, src)

	// Many pipeline failures (e.g. typechecker errors that abort the run)
	// surface only via the top-level err return — not in result.Errors.
	// Match cmd/ailang/check.go's behaviour: use the structured error if
	// available, fall back to result.Errors, and dedupe.
	out := make([]protocol.Diagnostic, 0, 1+len(result.Errors)+len(result.Warnings))
	seen := map[string]bool{}
	var addError func(e error)
	addError = func(e error) {
		if e == nil {
			return
		}
		var many types.MatchErrors
		if errors.As(e, &many) && len(many) > 1 {
			for _, me := range many {
				addError(me)
			}
			return
		}
		var holes types.HoleErrors
		if errors.As(e, &holes) && len(holes) > 1 {
			for _, he := range holes {
				addError(he)
			}
			return
		}
		if d, ok := errorToDiagnostic(e, path, code); ok {
			codeStr, _ := d.Code.(string)
			key := codeStr + "|" + d.Message
			if !seen[key] {
				seen[key] = true
				out = append(out, d)
			}
		}
	}
	addError(topErr)
	for _, e := range result.Errors {
		addError(e)
	}
	for _, w := range result.Warnings {
		if w == nil {
			continue
		}
		out = append(out, exhaustivenessWarningToDiagnostic(w))
	}
	return out
}

// errorToDiagnostic converts a pipeline error to an LSP Diagnostic if it
// carries enough position info to be placed in the editor. The bool is false
// when the error has no position (we drop those rather than dumping them at
// {0,0} where they'd cover legitimate code).
func errorToDiagnostic(err error, path string, code string) (protocol.Diagnostic, bool) {
	if err == nil {
		return protocol.Diagnostic{}, false
	}

	if rep, ok := ailerrors.AsReport(err); ok && rep != nil && rep.Span != nil {
		// Drop diagnostics whose span belongs to a *different* file.
		// Cross-file diagnostics belong on the OTHER file's URI; we'll
		// surface them when that file is opened.
		if rep.Span.Start.File != "" && rep.Span.Start.File != path {
			return protocol.Diagnostic{}, false
		}
		return protocol.Diagnostic{
			Range:    spanToRange(rep.Span),
			Severity: protocol.DiagnosticSeverityError,
			Source:   DiagnosticSource,
			Code:     rep.Code,
			Message:  rep.Message,
		}, true
	}

	// Unwrap loader.ParseErrors so structured parser error codes (PAR017,
	// PAR018, PAR_HASH_COMMENT, etc.) and their exact positions are preserved,
	// matching `ailang check --json`.
	var pes *loader.ParseErrors
	if errors.As(err, &pes) && len(pes.Errs) > 0 {
		var pe *parser.ParserError
		if errors.As(pes.Errs[0], &pe) && pe.Code != "" {
			if pe.Pos.File != "" && pe.Pos.File != path {
				return protocol.Diagnostic{}, false
			}
			line := uint32(max0(pe.Pos.Line - 1))
			col := uint32(max0(pe.Pos.Column - 1))
			return protocol.Diagnostic{
				Range: protocol.Range{
					Start: protocol.Position{Line: line, Character: col},
					End:   protocol.Position{Line: line, Character: col + 1},
				},
				Severity: protocol.DiagnosticSeverityError,
				Source:   DiagnosticSource,
				Code:     pe.Code,
				Message:  pe.Message,
			}, true
		}
	}

	msg := err.Error()

	// Extract embedded `at <file>:<line>:<col>` spans from non-Report compiler
	// errors (e.g. `++ operator at file:line:col: ...` or `undefined variable`)
	// so LSP squiggles and range-filtered codeAction requests hit the exact line.
	if m := embeddedLocRe.Get().FindStringSubmatch(msg); m != nil {
		embFile := m[1]
		if path == "" || embFile == path || filepath.Clean(embFile) == filepath.Clean(path) {
			lineNum, errL := strconv.Atoi(m[2])
			colNum, errC := strconv.Atoi(m[3])
			if errL == nil && errC == nil && lineNum >= 1 {
				line := uint32(max0(lineNum - 1))
				col := uint32(max0(colNum - 1))
				return protocol.Diagnostic{
					Range: protocol.Range{
						Start: protocol.Position{Line: line, Character: col},
						End:   protocol.Position{Line: line, Character: col + 1},
					},
					Severity: protocol.DiagnosticSeverityError,
					Source:   DiagnosticSource,
					Code:     "ERROR",
					Message:  msg,
				}, true
			}
		}
	}

	// Place effect-checking failures on the offending `func <name>` header line.
	if fn := quickfix.ExtractEffectFailureFunc(msg); fn != "" && code != "" {
		if fnLine := quickfix.FindFuncDeclLine(code, fn); fnLine >= 1 {
			line := uint32(fnLine - 1)
			return protocol.Diagnostic{
				Range: protocol.Range{
					Start: protocol.Position{Line: line, Character: 0},
					End:   protocol.Position{Line: line, Character: 1},
				},
				Severity: protocol.DiagnosticSeverityError,
				Source:   DiagnosticSource,
				Code:     "ERROR",
				Message:  msg,
			}, true
		}
	}

	// Fallback: error without a structured position. Place it at the start
	// of the file so it's still visible, but only for errors we can be sure
	// originated from THIS file (we have no way to tell, so we surface them).
	return protocol.Diagnostic{
		Range:    protocol.Range{Start: protocol.Position{Line: 0, Character: 0}, End: protocol.Position{Line: 0, Character: 1}},
		Severity: protocol.DiagnosticSeverityError,
		Source:   DiagnosticSource,
		Code:     "ERROR",
		Message:  msg,
	}, true
}

// exhaustivenessWarningToDiagnostic maps an elaborator exhaustiveness
// warning to LSP Diagnostic{Severity: Warning}. Exhaustiveness warnings are
// the only Result.Warnings shape today; if more variants land, expand here.
func exhaustivenessWarningToDiagnostic(w interface{}) protocol.Diagnostic {
	// Use a typed assertion via a tiny interface so we don't import elaborate
	// (which would create a layering concern). The fields we care about are
	// the location and message.
	type warning interface {
		Position() (line, col int)
		String() string
	}
	if tw, ok := w.(warning); ok {
		line, col := tw.Position()
		return protocol.Diagnostic{
			Range: protocol.Range{
				Start: protocol.Position{Line: uint32(max0(line - 1)), Character: uint32(max0(col - 1))},
				End:   protocol.Position{Line: uint32(max0(line - 1)), Character: uint32(max0(col))},
			},
			Severity: protocol.DiagnosticSeverityWarning,
			Source:   DiagnosticSource,
			Code:     "exhaustiveness",
			Message:  tw.String(),
		}
	}
	// Unknown warning shape — surface at file start as Warning so it's not lost.
	if stringer, ok := w.(interface{ String() string }); ok {
		return protocol.Diagnostic{
			Range:    protocol.Range{Start: protocol.Position{Line: 0, Character: 0}, End: protocol.Position{Line: 0, Character: 1}},
			Severity: protocol.DiagnosticSeverityWarning,
			Source:   DiagnosticSource,
			Code:     "warning",
			Message:  stringer.String(),
		}
	}
	return protocol.Diagnostic{
		Range:    protocol.Range{Start: protocol.Position{Line: 0, Character: 0}, End: protocol.Position{Line: 0, Character: 1}},
		Severity: protocol.DiagnosticSeverityWarning,
		Source:   DiagnosticSource,
		Code:     "warning",
		Message:  "elaborator warning",
	}
}

// spanToRange maps an AILANG ast.Span (1-indexed line/col) to an LSP Range
// (0-indexed line/character). End defaults to one column past Start when
// the span is degenerate.
func spanToRange(s *ast.Span) protocol.Range {
	startLine := uint32(max0(s.Start.Line - 1))
	startCol := uint32(max0(s.Start.Column - 1))
	endLine := startLine
	endCol := startCol + 1
	if s.End.Line > 0 {
		endLine = uint32(max0(s.End.Line - 1))
	}
	if s.End.Column > 0 {
		endCol = uint32(max0(s.End.Column - 1))
	}
	if endLine < startLine || (endLine == startLine && endCol < startCol) {
		endCol = startCol + 1
		endLine = startLine
	}
	return protocol.Range{
		Start: protocol.Position{Line: startLine, Character: startCol},
		End:   protocol.Position{Line: endLine, Character: endCol},
	}
}

// uriToPath strips the file:// scheme from an LSP DocumentURI, returning
// a filesystem path. Non-file URIs are returned as-is.
func uriToPath(u protocol.DocumentURI) string {
	s := string(u)
	if strings.HasPrefix(s, "file://") {
		return uri.New(s).Filename()
	}
	return s
}

func max0(n int) int {
	if n < 0 {
		return 0
	}
	return n
}
