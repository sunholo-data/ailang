package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/sunholo-data/ailang/internal/strutil"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/elaborate"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/types"
)

// checkJSONOutput represents the JSON output format for ailang check --json
type checkJSONOutput struct {
	File       string                `json:"file"`
	Passed     bool                  `json:"passed"`
	ErrorCount int                   `json:"error_count"`
	Files      []checkJSONFileResult `json:"files,omitempty"`
	Errors     []checkJSONError      `json:"errors"`
	// Warnings are non-blocking pipeline warnings, same shape as errors;
	// always emitted (as [] when empty) for a stable JSON schema (check_warnings.go).
	Warnings []checkJSONError `json:"warnings"`
}

// checkJSONFileResult reports per-file status for `ailang check --package --json`
// / `--package-dir --json` (M-IFC-PHASE2-EGRESS-DX, #2131 / D-TRIAGE-61 = A).
type checkJSONFileResult struct {
	File       string `json:"file"`
	Status     string `json:"status"`
	ErrorCount int    `json:"error_count"`
}

// checkJSONError represents a single error in JSON check output
type checkJSONError struct {
	Code       string          `json:"code"`
	Message    string          `json:"message"`
	File       string          `json:"file,omitempty"`
	Line       int             `json:"line,omitempty"`
	Column     int             `json:"column,omitempty"`
	Suggestion string          `json:"suggestion,omitempty"`
	Edits      []checkTextEdit `json:"edits,omitempty"`
}

// checkAgentFormat selects the compact, AI-agent-optimized one-line diagnostic
// rendering (M-AILANG-SEMANTIC-CONTEXT R1, --format=agent). Set once at command
// entry; read-only thereafter. The agent path reuses the same structured-error
// machinery as --json (outputCheckJSON is the single emit point), so it is just
// a different serialization of the same checkJSONOutput.
var checkAgentFormat bool

// outputCheckJSON writes a checkJSONOutput to stdout — as compact agent lines when
// --format=agent is active, otherwise as indented JSON.
func outputCheckJSON(out checkJSONOutput) {
	if out.Errors == nil {
		out.Errors = []checkJSONError{}
	}
	if out.Warnings == nil {
		out.Warnings = []checkJSONError{}
	}
	attachQuickFixEdits(&out)
	if checkAgentFormat {
		outputCheckAgent(out)
		return
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to marshal JSON: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(data))
}

// outputCheckAgent renders diagnostics as dense, one-line-per-error text optimized
// for AI agent context windows (M-AILANG-SEMANTIC-CONTEXT R1): no ANSI, no boxes,
// no source-context dump — just "file:line:col CODE: message → suggestion". This is
// SEMANTIC distillation (the typed error + fix hint) rather than the full compiler
// output, so the agent loop spends tokens on meaning, not framing. On success it
// emits a single "ok: <file>" line so the agent gets a clear, parseable pass signal.
func outputCheckAgent(out checkJSONOutput) {
	if out.Passed {
		fmt.Printf("ok: %s\n", out.File)
	} else {
		for _, e := range out.Errors {
			fmt.Println(distillAgentLine(e, out.File))
		}
	}
	// Warnings follow the verdict, so a reader of the first line is unaffected.
	for _, w := range out.Warnings {
		fmt.Println(agentWarnLine(w, out.File))
	}
}

// diagLocRe extracts "at <file>:<line>:<col>" from type/elaboration error text.
// Supports Unix paths and Windows drive-letter paths (e.g. C:\dir\file.ail:4:19).
var diagLocRe = strutil.NewLazyRegexp(`\bat ([A-Za-z]:\\[^\s:\[\]]+|[^\s:\[\]]+):(\d+):(\d+)\b`)

// formatErrorWithSourceExcerpt appends a 1-line source excerpt and caret under
// the reported column for non-parser diagnostics whose message embeds a
// location matching filename. ParserError already carries its own 3-line source
// window, so parse errors are returned unchanged.
func formatErrorWithSourceExcerpt(err error, filename, src string) string {
	msg := err.Error()
	if src == "" || msg == "" {
		return msg
	}
	var pes *loader.ParseErrors
	var pe *parser.ParserError
	if errors.As(err, &pes) || errors.As(err, &pe) {
		return msg
	}
	m := diagLocRe.Get().FindStringSubmatch(msg)
	if m == nil {
		return msg
	}
	locFile := m[1]
	if filename != "" && locFile != filename && filepath.Base(locFile) != filepath.Base(filename) {
		return msg
	}
	line, errL := strconv.Atoi(m[2])
	col, errC := strconv.Atoi(m[3])
	if errL != nil || errC != nil || line <= 0 || col <= 0 {
		return msg
	}
	lines := strings.Split(src, "\n")
	if line > len(lines) {
		return msg
	}
	srcLine := lines[line-1]
	width := len(strconv.Itoa(line))
	return fmt.Sprintf("%s\n  %*d | %s\n  %*s | %s^", msg, width, line, srcLine, width, "", strings.Repeat(" ", col-1))
}

// agentLocRe extracts an embedded "at <file>:<line>:<col>: <rest>" location that
// many AILANG type/elaboration errors carry inside their message string (they are
// not yet structured ailerrors.Report values, so checkJSONError.Span is empty and
// Line==0). Pulling the location to the front and dropping the noisy
// "type error in <mod> (decl N): " framing is the semantic distillation R1 is about.
var agentLocRe = strutil.NewLazyRegexp(`\bat ([^\s:]+):(\d+):(\d+): (.*)$`)

// distillAgentLine renders one diagnostic as a single dense, token-lean line:
// "file:line:col CODE: message → suggestion". Prefers structured fields; falls back
// to parsing the location out of the message for not-yet-structured errors.
func distillAgentLine(e checkJSONError, fallbackFile string) string {
	file, line, col := e.File, e.Line, e.Column
	code, msg := e.Code, e.Message
	if line == 0 {
		if m := agentLocRe.Get().FindStringSubmatch(msg); m != nil {
			file = m[1]
			line, _ = strconv.Atoi(m[2])
			col, _ = strconv.Atoi(m[3])
			msg = m[4]
			if code == "" || code == "ERROR" {
				if strings.HasPrefix(e.Message, "type error") {
					code = "TYPE_ERROR"
				}
			}
		}
	}
	if file == "" {
		file = fallbackFile
	}
	loc := file
	if line > 0 {
		loc = fmt.Sprintf("%s:%d:%d", file, line, col)
	}
	out := strings.TrimSpace(fmt.Sprintf("%s %s: %s", loc, code, msg))
	if e.Suggestion != "" {
		out += " → " + e.Suggestion
	}
	return out
}

// pipelineErrorsToCheckJSON converts a pipeline error to its JSON entries:
// one per error when the error carries several (every TC_MATCH_* error of a
// module, so an author can fix them in one pass), else one.
func pipelineErrorsToCheckJSON(err error, filename string) []checkJSONError {
	var many types.MatchErrors
	if errors.As(err, &many) && len(many) > 1 {
		out := make([]checkJSONError, len(many))
		for i, e := range many {
			out[i] = errorToCheckJSONError(e, filename)
		}
		return out
	}
	var holes types.HoleErrors
	if errors.As(err, &holes) && len(holes) > 1 {
		out := make([]checkJSONError, len(holes))
		for i, e := range holes {
			out[i] = errorToCheckJSONError(e, filename)
		}
		return out
	}
	return []checkJSONError{errorToCheckJSONError(err, filename)}
}

// errorToCheckJSONError converts an error to a structured JSON error entry
func errorToCheckJSONError(err error, filename string) checkJSONError {
	if rep, ok := ailerrors.AsReport(err); ok {
		entry := checkJSONError{
			Code:    rep.Code,
			Message: rep.Message,
		}
		if rep.Span != nil {
			entry.File = rep.Span.Start.File
			entry.Line = rep.Span.Start.Line
			entry.Column = rep.Span.Start.Column
		}
		if rep.Fix != nil {
			entry.Suggestion = rep.Fix.Suggestion
		}
		return entry
	}
	if entry, ok := parseErrorEntry(err, err.Error(), filename); ok {
		return entry
	}
	// Fallback for non-Report errors
	return checkJSONError{
		Code:    jsonErrorCode(err.Error()),
		Message: err.Error(),
		File:    filename,
	}
}

// parseErrorEntry is the --json entry of a module that does not parse
// (loader.ParseErrors keeps the parser's errors through the module-load
// path): the FIRST parser error as it is — its PAR_ code and position, or
// "ERROR" with no position when that first error carries no code — never a
// later error's code, so code, position and message describe one error.
// message is the entry's text (callers prefix the file in directory and
// package checks).
func parseErrorEntry(err error, message, filename string) (checkJSONError, bool) {
	var pes *loader.ParseErrors
	if err == nil || !errors.As(err, &pes) || len(pes.Errs) == 0 {
		return checkJSONError{}, false
	}
	entry := checkJSONError{Code: "ERROR", Message: message, File: filename}
	var pe *parser.ParserError
	if errors.As(pes.Errs[0], &pe) && pe.Code != "" {
		entry.Code, entry.Line, entry.Column = pe.Code, pe.Pos.Line, pe.Pos.Column
		if pe.Pos.File != "" {
			entry.File = pe.Pos.File
		}
	}
	return entry, true
}

// errorEntryFor is the --json entry of one flattened error message, using its
// structured cause when there is one (a parse error) and the message's inline
// code otherwise.
func errorEntryFor(message string, cause error) checkJSONError {
	if entry, ok := parseErrorEntry(cause, message, ""); ok {
		return entry
	}
	return checkJSONError{Code: jsonErrorCode(message), Message: message}
}

// jsonErrorCode is the --json code of an error that is not a structured
// report: the nominal-identity code its message carries
// (M-V1-NOMINAL-TYPE-IDENTITY: TC_NOMINAL_001, TC_AMBIGUOUS_TYPE_001,
// TC_AMBIGUOUS_CTOR_001) or record unification (#2210/#2221: TC_REC_001, TC_REC_004,
// TC_REC_003, TC004), else the generic "ERROR". When several appear (a
// TC_AMBIGUOUS_CTOR_001 whose cause carries TC_NOMINAL_001) the first in the
// message is the error's own. Other inline TC_* codes keep "ERROR", as before,
// so existing consumers see no change. The body checks of #2232/#2248
// (TC_TEST_001, TC_CONTRACT_001) and a contract's effects (#2297,
// TC_CONTRACT_002) are reports, coded here too, and so is a
// signature variable the body does not keep general (#2273, TC_RIGID_001), and
// a call that breaks an imported function's class constraint (#2290,
// TC_CONSTRAINT_001). An extern declaration (#2390, EXT004) is coded too: in
// package and directory checks it reaches here as flattened text. So is a
// use of another module's binding at numeric types its variants do not cover
// (#2378, TC_NUMVAR_001), and a callback hand-off whose effects the checker
// cannot determine (#2324, #2314, TC_CALLBACK_ROW_001).
func jsonErrorCode(msg string) string {
	best, at := "ERROR", -1
	codes := append(append(append(types.NominalIdentityCodes(), types.RecordRowCodes()...), types.TypeSizeCodes()...), elaborate.CodeTestBody, pipeline.CodeContract, pipeline.CodeContractEffect, pipeline.CodeCallbackRow, types.TC_FORALL_001, types.TC_RIGID_001, types.TC_CONSTRAINT_001, ailerrors.EXT004, types.NumVariantLimitCode)
	for _, code := range codes {
		if i := strings.Index(msg, code); i >= 0 && (at < 0 || i < at) {
			best, at = code, i
		}
	}
	return best
}
