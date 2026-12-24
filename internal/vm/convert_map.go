package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/pcoll"
)

func (c converter) mapToEval(m *bytecode.MapObj) (eval.Value, error) {
	entries := make([]pcoll.Entry[*eval.MapEntry], 0, m.Len())
	var convErr error
	m.ForEach(func(k string, e *bytecode.MapEntry) bool {
		key, err := c.toEval(e.Key)
		if err != nil {
			convErr = err
			return false
		}
		val, err := c.toEval(e.Value)
		if err != nil {
			convErr = fmt.Errorf("map[%s]: %w", k, err)
			return false
		}
		entries = append(entries, pcoll.Entry[*eval.MapEntry]{Key: k, Val: &eval.MapEntry{Key: key, Value: val}})
		return true
	})
	if convErr != nil {
		return nil, convErr
	}
	return eval.NewMapFromEntries(entries), nil
}

func (c converter) mapFromEval(m *eval.MapValue) (bytecode.Value, error) {
	entries := make([]pcoll.Entry[*bytecode.MapEntry], 0, m.Size())
	var convErr error
	m.ForEach(func(k string, e *eval.MapEntry) bool {
		key, err := c.fromEval(e.Key)
		if err != nil {
			convErr = err
			return false
		}
		val, err := c.fromEval(e.Value)
		if err != nil {
			convErr = fmt.Errorf("map[%s]: %w", k, err)
			return false
		}
		entries = append(entries, pcoll.Entry[*bytecode.MapEntry]{Key: k, Val: &bytecode.MapEntry{Key: key, Value: val}})
		return true
	})
	if convErr != nil {
		return bytecode.Value{}, convErr
	}
	return bytecode.NewMapFromEntries(entries), nil
}
