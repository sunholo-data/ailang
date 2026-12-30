package prompt

import (
	"strings"
	"testing"
)

func TestActiveMapCosts(t *testing.T) {
	body, err := NewLoader(Syntax, WithRoot("../.."), WithVerify()).LoadPrompt("")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "| `M.lookup`") {
			for _, term := range []string{"M.member", "M.insert", "M.remove", "O(1)", "average", "newest"} {
				if !strings.Contains(line, term) {
					t.Errorf("missing %q in map cost row %s", term, line)
				}
			}
			return
		}
	}
	t.Fatal("missing map cost row")
}
