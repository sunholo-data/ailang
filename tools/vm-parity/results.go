package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const resultsFile = "tests/vm_corpus/results.json"

// Result is the saved outcome of a program: what both engines must do. It also
// catches a mistake the two engines share.
type Result struct {
	Exit   int      `json:"exit"`
	Stdout []string `json:"stdout,omitempty"`
	Stderr []string `json:"stderr,omitempty"`
	// Varies is why Stdout, Stderr and Trace are not saved.
	Varies string `json:"varies,omitempty"`
	// Trace is a hash of the normalised standard trace.
	Trace string `json:"trace,omitempty"`
	Needs
}

// Needs is the least a program runs with. One less is refused.
type Needs struct {
	// Uses maps each needed capability to the least budget. 0 means that the
	// program does not finish, or that no budget on its entry can stop it.
	Uses map[string]int `json:"uses,omitempty"`
	// Depth is the least --max-recursion-depth. 0 means that no limit helps.
	Depth int `json:"depth,omitempty"`
}

func hash(lines []string) string {
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:8])
}

var commandDir = regexp.MustCompile(`resolvedPath: \\"[^"\\]*/`)

func savedTrace(r Run) string {
	events := slices.Clone(r.Trace.Events)
	for i := range events {
		// Where a command is installed depends on the machine.
		events[i] = commandDir.ReplaceAllString(portable(events[i]), `resolvedPath: \"`)
	}
	return hash(events)
}

// outcome is the part of a run that is saved.
func outcome(r Run) Result {
	return Result{Exit: r.Exit, Stdout: shorten(strings.Split(portable(r.Stdout), "\n")), Stderr: shorten(savedErrors(r.Stderr))}
}

// savedErrors drops what depends on the build and the machine.
func savedErrors(stderr string) []string {
	var out []string
	for _, line := range programLines(stderr) {
		if !strings.HasPrefix(line, "Warning: stdlib version mismatch") {
			out = append(out, portable(line))
		}
	}
	return out
}

func portable(s string) string {
	if wd, err := os.Getwd(); err == nil {
		s = strings.ReplaceAll(s, wd, "<repo>")
	}
	return s
}

// savedBytes is how much of one output is kept as text. A longer one is kept as
// its first lines and a hash of the whole.
const savedBytes = 600

func shorten(lines []string) []string {
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	} else if len(lines) > 0 {
		lines = append(slices.Clone(lines), "<no newline at the end>")
	}
	size := 0
	for i, l := range lines {
		if size += len(l); size > savedBytes {
			return append(slices.Clone(lines[:i]), fmt.Sprintf("<%d lines in all, sha256 %s>", len(lines), hash(lines)))
		}
	}
	return lines
}

// unlike lists how a run differs from the saved result.
func (want Result) unlike(got Result) []string {
	var out []string
	if want.Exit != got.Exit {
		out = append(out, fmt.Sprintf("exit code: saved %d, now %d", want.Exit, got.Exit))
	}
	if want.Varies != "" {
		return out
	}
	for _, p := range []struct {
		what      string
		want, got []string
	}{{"output", want.Stdout, got.Stdout}, {"error text", want.Stderr, got.Stderr}} {
		if !slices.Equal(p.want, p.got) {
			i := 0
			for i < len(p.want) && i < len(p.got) && p.want[i] == p.got[i] {
				i++
			}
			out = append(out, fmt.Sprintf("%s, line %d\n    saved: %.200s\n    now:   %.200s", p.what, i+1, lineAt(p.want, i), lineAt(p.got, i)))
		}
	}
	return out
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path) // #nosec G304 -- one of this command's own files
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func writeJSON(path, indent string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", indent)
	if err := enc.Encode(v); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644) // #nosec G306 -- a tracked source file
}

// measure finds what a program needs, on the evaluator. It tries things out, so
// it takes many runs and is only used to write the saved results.
func (r *runner) measure(file, entry, src, dir string) (Needs, error) {
	n := Needs{Uses: map[string]int{}}
	full := setup{file: file, entry: entry, caps: grantedCaps, tier: "standard", steady: true}
	usual := r.run(full, evaluator)
	granted := strings.Split(grantedCaps, ",")
	mayUse := declared(src, entry)
	for i, c := range granted {
		if !slices.Contains(mayUse, c) {
			continue
		}
		s := full
		s.caps = strings.Join(append(slices.Clone(granted[:i]), granted[i+1:]...), ",")
		if got := r.run(s, evaluator); strings.Contains(got.Stderr, refusedCap) && !sameRun(usual, got) {
			n.Uses[c] = 0
		}
	}
	full.caps = n.caps("")
	if got := r.run(full, evaluator); !sameRun(usual, got) {
		return n, fmt.Errorf("%s: runs differently with only %q granted: %v", file, full.caps, differences(usual, got))
	}
	for c := range n.Uses {
		least, err := r.leastBudget(full, src, dir, c, usual.Trace.Uses[c])
		if err != nil {
			return n, err
		}
		n.Uses[c] = least
	}
	n.Depth = search(20_000, func(depth int) bool {
		s := full
		s.depth = depth
		return !strings.Contains(r.run(s, evaluator).Stderr, refusedDepth)
	})
	return n, nil
}

// leastBudget is the smallest budget that does not stop the program, or 0.
func (r *runner) leastBudget(s setup, src, dir, effect string, guess int) (int, error) {
	var failed error
	enough := func(limit int) bool {
		copied, err := budgetCopy(dir, s.file, src, s.entry, effect, limit)
		if err != nil {
			failed = err
			return true
		}
		c := s
		c.file = copied
		return !strings.Contains(r.run(c, evaluator).Stderr, refusedBudget)
	}
	if guess > 0 && enough(guess) && !enough(guess-1) {
		return guess, failed
	}
	if enough(0) {
		return 0, failed
	}
	return search(100_000, enough), failed
}

// search returns the smallest n from 1 to most for which enough is true, or 0.
func search(most int, enough func(int) bool) int {
	low, high := 0, 1 // low is not enough
	for !enough(high) {
		if low, high = high, high*2; high > most {
			return 0
		}
	}
	return low + 1 + sort.Search(high-low-1, func(i int) bool { return enough(low + 1 + i) })
}

func withoutStart(r Run) []string {
	return slices.DeleteFunc(slices.Clone(r.Trace.Events), func(e string) bool { return strings.HasPrefix(e, `{"event":"module_start"`) })
}

// sameRun ignores the list of granted capabilities in the first event.
func sameRun(a, b Run) bool {
	return a.Exit == b.Exit && slices.Equal(withoutNotes(a), withoutNotes(b)) && slices.Equal(withoutStart(a), withoutStart(b))
}

func withoutNotes(r Run) []string {
	return slices.DeleteFunc(programLines(r.Stderr), func(l string) bool {
		return strings.HasPrefix(l, "Note: entrypoint ") || strings.HasPrefix(l, "Hint: Run with --caps ")
	})
}
