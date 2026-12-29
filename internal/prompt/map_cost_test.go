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
			if !strings.Contains(line, "O(1)") || !strings.Contains(line, "average") || !strings.Contains(line, "newest") {
				t.Errorf("expected average constant time on the newest map, got %s", line)
			}
			return
		}
	}
	t.Fatal("missing map lookup cost")
}
