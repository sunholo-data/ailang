// DELETE AT LC-4 — pins the slice representation, not the API.
package eval

import "testing"

func TestListAccessorSharing(t *testing.T) {
	src := NewList([]Value{nil, nil, nil})
	_, tail, ok := src.Uncons()
	if !ok || &tail.Elements[0] != &src.Elements[1] {
		t.Fatal("Uncons copied tail")
	}
	for k := range src.Len() {
		rest, ok := src.DropPrefix(k)
		if !ok || &rest.Elements[0] != &src.Elements[k] {
			t.Fatalf("prefix %d copied tail", k)
		}
	}
}
