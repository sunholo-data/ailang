package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// The wider gate (M-VM-SINGLE-ENGINE, Phase 0). The base run grants almost
// everything, so it says nothing about refusals. The checks here run a program
// with exactly what it needs, and then with one thing less at a time.

// What the evaluator must say when it refuses. Without this a check could pass
// because nothing was refused on either side.
const (
	refusedCap    = "requires capability, but none provided"
	refusedBudget = "budget exhausted"
	refusedDepth  = "RT_REC_003"
)

// A program with contracts also runs with --verify-contracts. All of them must
// hold, unless a comment in the program gives the error it must stop with.
var (
	hasContract   = regexp.MustCompile(`(?m)^(?:[^-\n]|-[^-\n])*\b(?:requires|ensures)\s*\{`)
	contractError = regexp.MustCompile(`(?m)^-- contract error: (.+)$`)
)

// check is one extra run of a program on both engines.
type check struct {
	name    string
	setup   setup
	refusal string // "" when the program must run to its usual end
}

const (
	exactly   = "exactly enough"
	deepTrace = "deep trace"
	contracts = "contracts checked"
)

// checksFor lists the checks of a program. dir is for changed copies of it.
//
// Each refused run records a trace as well. It shows that both engines stopped
// at the same operation, which the error text alone does not. The budget runs
// hide the values, so hidden values are compared over nearly the whole program.
func checksFor(file, entry, src string, needs Needs, dir string) ([]check, error) {
	full := setup{file: file, entry: entry, caps: needs.caps(""), depth: needs.Depth, tier: "standard", steady: true}
	deep := full
	deep.tier = "deep"
	checks := []check{{name: exactly, setup: full}, {name: deepTrace, setup: deep}}
	if hasContract.MatchString(src) {
		s := deep
		// A function with an ensures clause makes no tail calls.
		s.contracts, s.depth = true, 0
		c := check{name: contracts, setup: s}
		if m := contractError.FindStringSubmatch(src); m != nil {
			c.refusal = m[1]
		}
		checks = append(checks, c)
	}
	if needs.Depth > 1 {
		s := full
		s.depth--
		checks = append(checks, check{name: "one call less deep", setup: s, refusal: refusedDepth})
	}
	for _, c := range sortedKeys(needs.Uses) {
		s := full
		s.caps = needs.caps(c)
		checks = append(checks, check{name: "without " + c, setup: s, refusal: refusedCap})
		uses := needs.Uses[c]
		if uses == 0 {
			continue
		}
		copied, err := budgetCopy(dir, file, src, entry, c, uses-1)
		if err != nil {
			return nil, err
		}
		s = full
		// A budget turns off the entry's tail call, which takes one more level.
		s.file, s.hideValues, s.depth = copied, true, 0
		checks = append(checks, check{name: c + " budget one too small", setup: s, refusal: refusedBudget})
	}
	return checks, nil
}

// budgetCopy writes file to dir with a budget for effect on its entry function.
func budgetCopy(dir, file, src, entry, effect string, limit int) (string, error) {
	changed, ok := withBudget(src, entry, effect, limit)
	if !ok {
		return "", fmt.Errorf("%s: cannot put a budget for %s on %s", file, effect, entry)
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%d", effect, limit), filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte(changed), 0o600)
}

// withBudget sets `effect @limit=n` in the effect row of the entry function.
func withBudget(src, entry, effect string, n int) (string, bool) {
	row := effectRow(src, entry)
	if row == nil {
		return "", false
	}
	old := src[row[2]:row[3]]
	label := regexp.MustCompile(`\b` + regexp.QuoteMeta(effect) + `\b(\[[^\]]*\])?( *@limit=\d+)?`)
	at := label.FindStringSubmatchIndex(old)
	if at == nil {
		return "", false
	}
	params := ""
	if at[2] >= 0 {
		params = old[at[2]:at[3]]
	}
	changed := old[:at[0]] + fmt.Sprintf("%s%s @limit=%d", effect, params, n) + old[at[1]:]
	return src[:row[2]] + changed + src[row[3]:], true
}

// effectRow finds the effect row of the entry function. Its text is at [2]:[3].
func effectRow(src, entry string) []int {
	return regexp.MustCompile(`export func ` + regexp.QuoteMeta(entry) + `\([^{]*?!\s*\{([^}]*)\}`).FindStringSubmatchIndex(src)
}

var effectName = regexp.MustCompile(`(?:^|,)\s*([A-Z]\w*)`)

// declared lists the effects in the row of the entry function. The type checker
// makes sure that a program has no others.
func declared(src, entry string) []string {
	var out []string
	if row := effectRow(src, entry); row != nil {
		for _, m := range effectName.FindAllStringSubmatch(src[row[2]:row[3]], -1) {
			out = append(out, m[1])
		}
	}
	return out
}

// leavesNothingBehind reports whether two runs of a program with these effects
// cannot see each other, so that they may run at the same time.
func leavesNothingBehind(effects []string) bool {
	for _, c := range effects {
		switch c {
		case "IO", "Clock", "Rand", "Env", "AI", "Debug":
		default:
			return false
		}
	}
	return true
}

// caps lists the needed capabilities except one. It is never empty: with no
// grant at all the program is refused before either engine starts.
func (n Needs) caps(except string) string {
	var out []string
	for _, c := range sortedKeys(n.Uses) {
		if c != except {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return "Trace"
	}
	return strings.Join(out, ",")
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// judge compares the two runs of a check. The program ran on the VM without a
// trace, so it must stay there with one.
func judge(c check, onEval, onVM Run) []string {
	out := differences(onEval, onVM)
	if onEval.TimedOut || onVM.TimedOut {
		return out
	}
	if c.refusal != "" && !strings.Contains(onEval.Stderr, c.refusal) {
		out = append(out, fmt.Sprintf("the evaluator did not refuse with %q, so the check tests nothing; run `make vm-parity-update`", c.refusal))
	}
	if c.refusal == "" {
		for _, r := range []string{refusedBudget, refusedDepth} {
			if strings.Contains(onEval.Stderr, r) != strings.Contains(onVM.Stderr, r) {
				out = append(out, "only one engine refused: "+r)
			}
		}
	}
	if c.refusal != "" && onEval.Trace.Engine == "" && onVM.Trace.Engine == "" {
		return out // refused while loading, before an engine was chosen
	}
	if onEval.Trace.Engine != "evaluator" {
		out = append(out, fmt.Sprintf("the evaluator's trace names engine %q", onEval.Trace.Engine))
	}
	if got := onVM.Trace; got.Engine != "vm" {
		out = append(out, fmt.Sprintf("the traced run left the VM (engine %q): %s", got.Engine, got.EngineReason))
	}
	return out
}
