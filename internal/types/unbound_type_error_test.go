package types

import (
	"strings"
	"testing"
)

// #1485: TC_UNBOUND_TYPE_001 for an uppercase name names the type and gives
// one fix: the close match, else the std import, else declare-or-import.
func TestUnboundTypeError(t *testing.T) {
	prev := TypeImportSuggester
	t.Cleanup(func() { TypeImportSuggester = prev })
	TypeImportSuggester = func(name string) []string {
		switch name {
		case "AIError":
			return []string{"std/ai"}
		case "Twice":
			return []string{"std/a", "std/b"}
		}
		return nil
	}
	cases := []struct{ name, suggest, want string }{
		{"Strng", "String", "did you mean the type `String`?"},
		{"AIError", "", "add `import std/ai (AIError)`"},
		{"Twice", "", "std/a, std/b exports a type 'Twice'"},
		{"Nope", "", "declare it (type Nope = ...)"},
	}
	for _, c := range cases {
		msg := UnboundTypeError(c.name, c.suggest).Error()
		for _, w := range []string{TC_UNBOUND_TYPE_001, "unknown type '" + c.name + "'", c.want} {
			if !strings.Contains(msg, w) {
				t.Errorf("%s: message must contain %q:\n%s", c.name, w, msg)
			}
		}
	}
}
