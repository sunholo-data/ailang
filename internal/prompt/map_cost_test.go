package prompt

import (
	"strings"
	"testing"
)

func TestActiveMapCosts(t *testing.T) {
	content, err := LoadPrompt("")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []string{
		"| `M.lookup`, `M.member`, `M.insert`, `M.remove` | O(1) on average",
		"| `M.fromList` | O(n)",
	} {
		if !strings.Contains(content, row) {
			t.Errorf("missing active cost guidance %q", row)
		}
	}
}
