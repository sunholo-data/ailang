package vm

import (
	"fmt"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

func mapToEval(m *bytecode.MapObj, display bool) (eval.Value, error) {
	entries := make(map[string]*eval.MapEntry, m.Len())
	var convErr error
	m.ForEach(func(k string, e bytecode.MapEntry) bool {
		key, err := bytecodeToEval(e.Key, display)
		if err != nil {
			convErr = err
			return false
		}
		val, err := bytecodeToEval(e.Value, display)
		if err != nil {
			convErr = fmt.Errorf("map[%s]: %w", k, err)
			return false
		}
		entries[k] = &eval.MapEntry{Key: key, Value: val}
		return true
	})
	if convErr != nil {
		return nil, convErr
	}
	return eval.NewMapFromGoMap(entries), nil
}

func mapFromEval(m *eval.MapValue) (bytecode.Value, error) {
	entries := make(map[string]bytecode.MapEntry, m.Size())
	var convErr error
	m.ForEach(func(k string, e *eval.MapEntry) bool {
		key, err := EvalToBytecode(e.Key)
		if err != nil {
			convErr = err
			return false
		}
		val, err := EvalToBytecode(e.Value)
		if err != nil {
			convErr = fmt.Errorf("map[%s]: %w", k, err)
			return false
		}
		entries[k] = bytecode.MapEntry{Key: key, Value: val}
		return true
	})
	if convErr != nil {
		return bytecode.Value{}, convErr
	}
	return bytecode.NewMap(entries), nil
}
