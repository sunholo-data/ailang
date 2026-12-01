package main

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/stateaudit"
)

// `ailang inspect --state` (M-EXPLICIT-STATE): the implicit-state-machine
// report of internal/stateaudit, added to each file as the `state` key and,
// in the agent format, a `state:` block for files with findings.

// inspectState audits one type-checked file. res came from cfg/src; when the
// root module was served from the compile cache the audit reruns it with
// NoCache to get the constructor universe.
func inspectState(res pipeline.Result, cfg pipeline.Config, src pipeline.Source) (*[]stateaudit.Finding, error) {
	in, err := stateaudit.Complete(stateaudit.FromResult(res), cfg, src)
	if err != nil {
		return nil, err
	}
	findings := stateaudit.Audit(in).Findings
	if findings == nil {
		findings = []stateaudit.Finding{}
	}
	return &findings, nil
}

// renderInspectState is the agent-format `state:` block, empty unless the
// file has at least one finding (unresolved notes alone print nothing).
func renderInspectState(state *[]stateaudit.Finding) string {
	if state == nil || !(stateaudit.Report{Findings: *state}).HasFindings() {
		return ""
	}
	var b strings.Builder
	b.WriteString("state:\n")
	for _, f := range *state {
		b.WriteString("  ")
		b.WriteString(stateFindingLine(f))
		b.WriteByte('\n')
	}
	return b.String()
}

func stateFindingLine(f stateaudit.Finding) string {
	var line string
	switch f.Kind {
	case stateaudit.KindMode:
		line = fmt.Sprintf("%s.%s: string ∈ {%s} → consider %s", f.Record, f.Field, quoteAll(f.Values), f.Suggestion)
	case stateaudit.KindImpliedFlag:
		line = fmt.Sprintf("%s: %s ⇒ %s — (%s=false, %s=true) is never constructed", f.Record, f.Field, f.Implies, f.Implies, f.Field)
	case stateaudit.KindHiddenPairs:
		where := f.Function
		if len(f.Context) > 0 {
			where += " (under " + strings.Join(f.Context, " / ") + ")"
		}
		switch {
		case f.Coverage == stateaudit.CoverageUnknown:
			line = where + ": catch-all coverage unknown (no constructor universe)"
		case len(f.Hidden) == 0:
			line = where + ": the catch-all hides nothing"
		default:
			line = where + ": the catch-all hides " + strings.Join(f.Hidden, ", ")
			if f.Truncated {
				line += ", …"
			}
		}
	default:
		line = fmt.Sprintf("? %s.%s unresolved: %s", f.Record, f.Field, f.Reason)
	}
	var meta []string
	if len(f.Through) > 0 {
		meta = append(meta, "through "+strings.Join(f.Through, ", "))
	}
	if f.WithinModule {
		meta = append(meta, "within this module")
	}
	if f.UnattributedAccesses > 0 {
		meta = append(meta, fmt.Sprintf("%d unattributed access(es) of a same-named field", f.UnattributedAccesses))
	}
	if len(f.Lines) > 0 {
		ls := make([]string, len(f.Lines))
		for i, l := range f.Lines {
			ls[i] = fmt.Sprint(l)
		}
		label := "lines "
		if len(ls) == 1 {
			label = "line "
		}
		meta = append(meta, label+strings.Join(ls, ", "))
	}
	if len(meta) > 0 {
		line += " [" + strings.Join(meta, "; ") + "]"
	}
	return line
}

func quoteAll(vs []string) string {
	q := make([]string, len(vs))
	for i, v := range vs {
		q[i] = fmt.Sprintf("%q", v)
	}
	return strings.Join(q, ", ")
}
