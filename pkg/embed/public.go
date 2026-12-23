package embed

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

// Value aliases the runtime value type returned by Engine.Call so external
// callers (e.g., ailang-ops) never need to import internal/eval directly.
type Value = eval.Value

// SecretApprover aliases the effects-layer approval gate interface so external
// callers can satisfy it without importing internal/effects directly.
type SecretApprover = effects.SecretApprover

// RecordFields converts an AILANG record result to a Go map, failing loudly
// when the value is not a record (rather than returning an empty map).
func RecordFields(v Value) (map[string]any, error) {
	goVal, err := ToGo(v)
	if err != nil {
		return nil, fmt.Errorf("converting AILANG result: %w", err)
	}
	fields, ok := goVal.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected AILANG record, got %T", goVal)
	}
	return fields, nil
}
