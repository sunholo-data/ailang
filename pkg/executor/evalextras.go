package executor

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sunholo-data/ailang/internal/config"
)

// EvalExtrasNone is what a run banks when it was isolated and nothing was
// switched back on. An empty value means unmeasured, never "none".
const EvalExtrasNone = "none"

// evalExtraHarnesses are the harnesses whose extras can be switched on by name.
var evalExtraHarnesses = []string{"opencode", "pi"}

// EvalExtras returns the extras AILANG_EVAL_EXTRAS switches on for one harness,
// sorted, without the "<harness>:" prefix. Every entry is checked, including
// those for other harnesses, so a typo fails the run instead of quietly
// measuring the wrong arm.
func EvalExtras(harness string) ([]string, error) {
	var names []string
	for _, entry := range config.EvalExtras() {
		h, name, ok := strings.Cut(entry, ":")
		if !ok || name == "" || strings.Contains(name, "..") || !slices.Contains(evalExtraHarnesses, h) {
			return nil, fmt.Errorf("%s: %q is not <harness>:<name> with harness one of %s",
				config.EnvEvalExtras, entry, strings.Join(evalExtraHarnesses, ", "))
		}
		if h == harness {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// FormatEvalExtras renders what an isolated eval run had switched on, for
// Result.EvalExtras.
func FormatEvalExtras(harness string, names []string) string {
	if len(names) == 0 {
		return EvalExtrasNone
	}
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = harness + ":" + n
	}
	return strings.Join(out, ",")
}
