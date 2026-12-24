package types

import (
	"fmt"
	"sort"
)

// Defensive analysis limits are failures, never permission to omit a demand.
// Normal convergence is by summary equality and repeated application states.
const (
	ifcAnalysisDepth = 1000
	ifcAnalysisWork  = 1000000
	// ifcSummaryBytes bounds one function summary's canonical size. The work
	// budget counts steps, not memory: a summary that grows every round (the
	// recursive-lambda chain, M-IFC-RECURSIVE-LAMBDA-FOLD) reached 1.4 GB
	// before 1e6 steps. Real summaries are a few KiB (specstore's largest: 3.5).
	ifcSummaryBytes                     = 64 << 10
	IFCAnalysisLimitError TypeErrorKind = "ifc_analysis_limit"
)

type ifcAnalysisLimit struct {
	reason    string
	where     string // the module function being analysed, when known
	observed  int    // measured size or steps, when known (> 0)
	limit     int    // configured cap, when known (> 0)
	unit      string // e.g. "bytes" or "steps"
	component string // largest contributing component of the summary, when known
}

func (e ifcAnalysisLimit) diagnostic() *TypeCheckError {
	detail := e.reason
	if e.observed > 0 && e.limit > 0 {
		unit := e.unit
		if unit == "" {
			unit = "bytes"
		}
		detail = fmt.Sprintf("%s: %d %s > %d limit", e.reason, e.observed, unit, e.limit)
	}
	msg := fmt.Sprintf("information-flow analysis limit exceeded (%s)", detail)
	if e.where != "" {
		msg += fmt.Sprintf(" while analysing function %s", e.where)
	}
	if e.component != "" {
		msg += fmt.Sprintf("; largest contributor: %s", e.component)
	}
	msg += "; callable requirements could not be verified"
	return &TypeCheckError{
		Kind:       IFCAnalysisLimitError,
		Message:    msg,
		Suggestion: "simplify recursive higher-order calls, function-valued record fields, or nested closures in that function, or annotate data-only return/binding types before checking again",
	}
}

// summarizeLargestContributor identifies the biggest part of a summary that
// tripped ifcSummaryBytes so the diagnostic names what grew (parameter, result
// callable, deferred calls, or composite shapes). Called only on the error path.
func summarizeLargestContributor(sig *ifcSig, s *ifcSummary) string {
	if s == nil {
		return ""
	}
	resBytes := 0
	var bestResAlt *ifcFn
	bestResAltBytes := 0
	if s.result != nil {
		resBytes = len(callableKey(s.result))
		for _, alt := range s.result.alts {
			if n := len(fnKey(alt)); n > bestResAltBytes {
				bestResAltBytes = n
				bestResAlt = alt
			}
		}
	}

	type group struct {
		label      string
		bytes      int
		count      int
		shapeBytes int
	}
	groups := map[string]*group{}
	for _, d := range s.deferred {
		label := describeDeferredTarget(sig, s.key, d.target)
		g := groups[label]
		if g == nil {
			g = &group{label: label}
			groups[label] = g
		}
		g.bytes += len(deferredKey(d))
		g.count++
		for _, a := range d.args {
			if a.shape != nil {
				g.shapeBytes += len(shapeKey(a.shape))
			}
		}
	}
	// Deterministic tie-breaking by label.
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var bestGroup *group
	for _, k := range keys {
		g := groups[k]
		if bestGroup == nil || g.bytes > bestGroup.bytes {
			bestGroup = g
		}
	}

	if bestGroup != nil && bestGroup.bytes >= resBytes {
		if bestGroup.shapeBytes > bestGroup.bytes/2 {
			return fmt.Sprintf("deferred calls on %s (%d bytes across %d entries; %d bytes in composite shapes)",
				bestGroup.label, bestGroup.bytes, bestGroup.count, bestGroup.shapeBytes)
		}
		return fmt.Sprintf("deferred calls on %s (%d bytes across %d entries)",
			bestGroup.label, bestGroup.bytes, bestGroup.count)
	}
	if resBytes > 0 {
		if bestResAlt != nil && bestResAlt.kind == fnLambda {
			return fmt.Sprintf("result callable (%d bytes; largest: lambda %s %d bytes)",
				resBytes, bestResAlt.owner, bestResAltBytes)
		}
		return fmt.Sprintf("result callable (%d bytes)", resBytes)
	}
	return ""
}

func describeDeferredTarget(sig *ifcSig, ownerKey string, target *ifcCallable) string {
	if target == nil || len(target.alts) == 0 {
		return "unknown target"
	}
	for _, alt := range target.alts {
		if alt.kind == fnProbe && alt.owner == ownerKey && sig != nil && alt.idx >= 0 && alt.idx < len(sig.params) {
			return fmt.Sprintf("parameter %q", sig.params[alt.idx].name)
		}
	}
	if len(target.alts) == 1 {
		alt := target.alts[0]
		if alt.kind == fnLambda {
			return "lambda " + alt.owner
		}
		if alt.name != "" {
			return fmt.Sprintf("callee %q", alt.name)
		}
	}
	k := callableKey(target)
	if len(k) > 40 {
		k = k[:37] + "..."
	}
	return k
}

func (c *ifcChecker) analysisStep() {
	c.analysisRemaining--
	if c.analysisRemaining < 0 {
		panic(ifcAnalysisLimit{
			reason:   "summary work budget",
			where:    c.where,
			observed: ifcAnalysisWork,
			limit:    ifcAnalysisWork,
			unit:     "steps",
		})
	}
}

// Recover only the typed defensive limit. Programming errors retain their panic.
func guardIFCAnalysis(run func() []*TypeCheckError) (errs []*TypeCheckError) {
	defer func() {
		if p := recover(); p != nil {
			if limit, ok := p.(ifcAnalysisLimit); ok {
				errs = []*TypeCheckError{limit.diagnostic()}
			} else {
				panic(p)
			}
		}
	}()
	return run()
}
