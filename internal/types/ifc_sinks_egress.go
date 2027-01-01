package types

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/sunholo-data/ailang/internal/ast"
)

// ifc_sinks_egress.go — opt-in stdlib egress policy enforcement
// (M-IFC-PHASE2-EGRESS-DX, #2591).
//
// When a package declares `[ifc] egress_forbid = [...]` in ailang.toml, every
// parameter position of every registered stdlib egress symbol (and bare prelude
// `println`) acts as a `{not ℓ}` sink for each forbidden label `ℓ` inside that
// package's own modules. Uniform all-parameter enforcement treats labelled
// paths, URLs, headers, and prompts as exfiltration channels alike.

var ifcEgressSinks = map[string]bool{
	// std/fs — file writes and observable filesystem mutations
	"std/fs.writeFile":            true,
	"std/fs.writeFileBytes":       true,
	"std/fs.appendFile":           true,
	"std/fs.appendFileBytes":      true,
	"std/fs.writeFileResult":      true,
	"std/fs.appendFileResult":     true,
	"std/fs.writeFileBytesResult": true,
	"std/fs.writeLines":           true,
	"std/fs.writeLinesResult":     true,
	"std/fs.copyFile":             true,
	"std/fs.createTemp":           true,
	"std/fs.mkdir":                true,
	"std/fs.mkdirAll":             true,
	"std/fs.mkdirResult":          true,
	"std/fs.mkdirAllResult":       true,
	"std/fs.removeFile":           true,
	"std/fs.removeFileResult":     true,
	"std/fs.removeDirResult":      true,
	"std/fs.renameFile":           true,
	"std/fs.renameFileResult":     true,

	// std/net — outbound HTTP requests
	"std/net.httpGet":              true,
	"std/net.httpPost":             true,
	"std/net.httpRequest":          true,
	"std/net.httpRequestBytes":     true,
	"std/net.httpRequestWith":      true,
	"std/net.httpRequestBytesWith": true,

	// std/ai — LLM / embedding / media API calls
	"std/ai.call":                          true,
	"std/ai.callJson":                      true,
	"std/ai.callJsonSimple":                true,
	"std/ai.callResult":                    true,
	"std/ai.callJsonResult":                true,
	"std/ai.callJsonSimpleResult":          true,
	"std/ai.callMediaResult":               true,
	"std/ai.callSpeech":                    true,
	"std/ai.callSpeechWithUsage":           true,
	"std/ai.callImage":                     true,
	"std/ai.callImageBase64":               true,
	"std/ai.callImageWithRefs":             true,
	"std/ai.callImageBase64WithRefs":       true,
	"std/ai.callImageBase64Result":         true,
	"std/ai.callImageBase64WithRefsResult": true,
	"std/ai.embed":                         true,
	"std/ai.embedBatch":                    true,
	"std/ai.step":                          true,
	"std/ai.stepWithCache":                 true,
	"std/ai.stepWithOptions":               true,
	"std/ai.stepWithUsage":                 true,
	"std/ai.stepWithStream":                true,
	"std/ai.stepWithStreamRecorded":        true,
	"std/ai.stepWithStreamOptions":         true,
	"std/ai.stepWithStreamOptionsRecorded": true,
	"std/ai.runTools":                      true,

	// std/ai/transport — host-keyed raw HTTP/SSE AI transport
	"std/ai/transport.postJson":    true,
	"std/ai/transport.postSseFold": true,

	// std/io — stdout / stderr output
	"std/io.print":      true,
	"std/io.println":    true,
	"std/io.writeBytes": true,
	"std/io.eprint":     true,
	"std/io.eprintln":   true,

	// std/debug — diagnostic logging
	"std/debug.log":   true,
	"std/debug.check": true,

	// std/stream — network streams and subprocess streams
	"std/stream.connect":                true,
	"std/stream.transmit":               true,
	"std/stream.transmitBinary":         true,
	"std/stream.sseConnect":             true,
	"std/stream.ssePost":                true,
	"std/stream.ndjsonPost":             true,
	"std/stream.httpStreamPost":         true,
	"std/stream.withStream":             true,
	"std/stream.withSSE":                true,
	"std/stream.asyncExecProcess":       true,
	"std/stream.asyncExecProcessLines":  true,
	"std/stream.asyncExecProcessStream": true,

	// std/process — subprocess execution and stdin writes
	"std/process.exec":               true,
	"std/process.execWith":           true,
	"std/process.spawnProcess":       true,
	"std/process.spawnProcessResult": true,
	"std/process.writeProcessStdin":  true,
}

// IFCEgressSinkNames returns the sorted canonical "module.symbol" list of
// registered stdlib egress sinks (used by maintenance guard tests).
func IFCEgressSinkNames() []string {
	out := make([]string, 0, len(ifcEgressSinks))
	for name := range ifcEgressSinks {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func isIFCEgressSink(canonical string) bool {
	return ifcEgressSinks[canonical]
}

func isValidIFCLabelName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
		} else {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
				return false
			}
		}
	}
	return true
}

// validateIFCEgressForbid fails closed on malformed or duplicate egress_forbid entries.
func validateIFCEgressForbid(labels []string) error {
	seen := make(map[string]bool, len(labels))
	for _, label := range labels {
		if label == "" || label == "*" || !isValidIFCLabelName(label) {
			return fmt.Errorf("invalid label %q in [ifc] egress_forbid", label)
		}
		if seen[label] {
			return fmt.Errorf("duplicate label %q in [ifc] egress_forbid", label)
		}
		seen[label] = true
	}
	return nil
}

func canonicalSortedLabels(labels []string) []string {
	if len(labels) == 0 {
		return nil
	}
	out := append([]string(nil), labels...)
	sort.Strings(out)
	return out
}

// preludeEgressVal returns the callable for bare prelude `println` when an
// [ifc] egress_forbid policy is active.
func (c *ifcChecker) preludeEgressVal(name string) (ifcVal, bool) {
	if len(c.egressForbid) == 0 || name != "println" {
		return ifcVal{}, false
	}
	d := canonicalDemand(ifcDemand{
		param:        "s",
		policyForbid: append([]string(nil), c.egressForbid...),
	})
	f := &ifcFn{
		kind:         fnOpaque,
		name:         "println",
		egressPolicy: true,
		params:       []ifcDemand{d},
	}
	return ifcVal{label: LabelBottom(), fn: single(f)}, true
}

func newEgressPolicyError(call *ast.FuncCall, callee, param, forbidden string, arg Label, via []string) *TypeCheckError {
	target := callee
	if len(via) > 0 && !(len(via) == 1 && (via[0] == callee || strings.HasSuffix(callee, "."+via[0]))) {
		target = fmt.Sprintf("%s (via %s)", callee, strings.Join(via, " → "))
	}
	return &TypeCheckError{
		Kind:     SinkRefinementError,
		Position: call.Pos.String(),
		Message: fmt.Sprintf("information-flow violation: value labelled %s reaches parameter %q of %s, which the package's [ifc] egress_forbid policy forbids at egress",
			arg, param, target),
		Suggestion: fmt.Sprintf("declassify or redact the value through a function declaring ! {Declassify} before egress, or remove %q from [ifc] egress_forbid in ailang.toml",
			forbidden),
	}
}
