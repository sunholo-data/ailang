package bytecode

import "testing"

func TestWorkerEffectAppendPreservesExistingIndices(t *testing.T) {
	for i, name := range []string{
		"__io_print", "__io_println", "__io_readLine", "__io_readLineOpt", "__io_writeBytes", "__io_flush", "__io_printErr", "__io_eprintln", "__io_exit", "__terminal_info", "__terminal_withTerminal", "__terminal_readEvent", "__env_getArgs",
	} {
		if len(EffectBuiltinNames) <= i || EffectBuiltinNames[i] != name {
			t.Fatalf("persisted effect index %d changed from %s", i, name)
		}
	}
}
