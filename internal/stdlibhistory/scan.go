package stdlibhistory

import (
	"bufio"
	"bytes"
	"github.com/sunholo-data/ailang/internal/strutil"
	"strings"
)

// ScannedExport is one exported declaration extracted from a std/*.ail file.
type ScannedExport struct {
	Module      string
	Name        string
	Kind        string // "func" | "pure" | "type" | "ctor"
	Replacement string // from @deprecated("...") if present
}

var (
	moduleRe     = strutil.NewLazyRegexp(`^module\s+(std/\w+(?:/\w+)*)`)
	pureFuncRe   = strutil.NewLazyRegexp(`^export\s+pure\s+func\s+(\w+)`)
	funcRe       = strutil.NewLazyRegexp(`^export\s+func\s+(\w+)`)
	typeRe       = strutil.NewLazyRegexp(`^export\s+type\s+([A-Z]\w*)`)
	deprecatedRe = strutil.NewLazyRegexp(`^@deprecated\(\s*"([^"]+)"`)
	ctorIdentRe  = strutil.NewLazyRegexp(`^([A-Z]\w*)`)
)

// ScanSource extracts the module path and all exported functions, types, and
// ADT constructors from a single stdlib .ail source file. Both the backfill
// generator (tools/stdlib-history) and the drift test (drift_test.go) call
// this function so the live extraction and ledger generation cannot diverge.
func ScanSource(data []byte) (string, []ScannedExport) {
	var module string
	var out []ScannedExport
	seen := map[string]bool{}
	add := func(name, kind, repl string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, ScannedExport{
			Module:      module,
			Name:        name,
			Kind:        kind,
			Replacement: repl,
		})
	}

	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}

	pendingDep := ""
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if module == "" {
			if m := moduleRe.Get().FindStringSubmatch(trimmed); m != nil {
				module = m[1]
			}
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		if m := deprecatedRe.Get().FindStringSubmatch(trimmed); m != nil {
			pendingDep = m[1]
			continue
		}
		if strings.HasPrefix(trimmed, "@") {
			// Other annotations like @experimental, @verify, etc. do not clear @deprecated.
			continue
		}
		if m := pureFuncRe.Get().FindStringSubmatch(trimmed); m != nil {
			add(m[1], "pure", pendingDep)
			pendingDep = ""
			continue
		}
		if m := funcRe.Get().FindStringSubmatch(trimmed); m != nil {
			add(m[1], "func", pendingDep)
			pendingDep = ""
			continue
		}
		if m := typeRe.Get().FindStringSubmatch(trimmed); m != nil {
			typeName := m[1]
			add(typeName, "type", pendingDep)
			pendingDep = ""
			for _, ctor := range extractTypeCtors(lines, i) {
				add(ctor, "ctor", "")
			}
			continue
		}
		pendingDep = ""
	}

	return module, out
}

// extractTypeCtors collects ADT constructor names from an `export type`
// declaration starting at lines[startIdx]. Record type aliases (`= { ... }`)
// and primitive/type aliases (`= int`, `= [string]`, etc.) yield no constructors.
func extractTypeCtors(lines []string, startIdx int) []string {
	first := stripLineComment(lines[startIdx])
	eqIdx := strings.Index(first, "=")
	if eqIdx < 0 {
		return nil
	}
	rhs := strings.TrimSpace(first[eqIdx+1:])
	// Record alias or tuple/list alias on the same line: not an ADT.
	if strings.HasPrefix(rhs, "{") || strings.HasPrefix(rhs, "[") || strings.HasPrefix(rhs, "(") {
		return nil
	}

	var buf strings.Builder
	if rhs != "" {
		buf.WriteString(rhs)
		buf.WriteByte('\n')
	}

	// Collect continuation lines for multi-line ADT definitions.
	for j := startIdx + 1; j < len(lines); j++ {
		raw := stripLineComment(lines[j])
		tr := strings.TrimSpace(raw)
		if tr == "" {
			if buf.Len() > 0 {
				break
			}
			continue
		}
		if strings.HasPrefix(tr, "deriving") {
			break
		}
		if isTopLevelDeclStart(tr) {
			break
		}
		// If the first non-empty line after `=` starts with `{`, it's a record alias.
		if buf.Len() == 0 && (strings.HasPrefix(tr, "{") || strings.HasPrefix(tr, "[") || strings.HasPrefix(tr, "(")) {
			return nil
		}
		buf.WriteString(tr)
		buf.WriteByte('\n')
	}

	body := buf.String()
	if idx := strings.Index(body, "deriving"); idx >= 0 {
		body = body[:idx]
	}

	var ctors []string
	for _, arm := range splitTopLevelPipes(body) {
		arm = strings.TrimSpace(arm)
		if arm == "" {
			continue
		}
		m := ctorIdentRe.Get().FindStringSubmatch(arm)
		if m == nil {
			continue
		}
		// If this is a single-arm type alias like `export type Foo = Map[string, int]`
		// or `export type Foo = Result[a, b]`, its RHS has `[` immediately after the
		// identifier (type application, not a constructor with `(` or bare nullary ctor).
		rest := strings.TrimSpace(arm[len(m[1]):])
		if strings.HasPrefix(rest, "[") {
			continue
		}
		// Exclude bare builtin/type-alias single-arm definitions? No: a bare
		// `= A | B` has multiple arms, and a single-arm wrapper `export type Id = Id(int)`
		// has `(`. A single-arm `export type Alias = OtherType` with no `|` and no `(`
		// is a type alias, not an ADT constructor.
		ctors = append(ctors, m[1])
	}
	// If there was only 1 arm and no `|` and no `(` in body, it's a type alias
	// (e.g. `export type Foo = Bar`), not an ADT constructor.
	if len(ctors) == 1 && !strings.Contains(body, "|") && !strings.Contains(body, "(") {
		return nil
	}
	return ctors
}

func stripLineComment(s string) string {
	inStr := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' && (i == 0 || s[i-1] != '\\') {
			inStr = !inStr
		}
		if !inStr && i+1 < len(s) && s[i] == '-' && s[i+1] == '-' {
			return s[:i]
		}
	}
	return s
}

func isTopLevelDeclStart(tr string) bool {
	for _, prefix := range []string{"export ", "func ", "pure ", "type ", "import ", "module ", "class ", "instance ", "let ", "test ", "property ", "@"} {
		if strings.HasPrefix(tr, prefix) {
			return true
		}
	}
	return false
}

// splitTopLevelPipes splits s on '|' characters that are outside (), [], {}, and "".
func splitTopLevelPipes(s string) []string {
	var parts []string
	depth := 0
	inStr := false
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' && (i == 0 || s[i-1] != '\\') {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case '|':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	return parts
}
