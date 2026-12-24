package bytecode

import "testing"

func TestProcessSpawnResultIsAppended(t *testing.T) {
	old := []string{"__io_print", "__io_println", "__io_readLine", "__io_readLineOpt", "__io_writeBytes", "__io_flush", "__io_printErr", "__io_eprintln", "__io_exit", "__terminal_info", "__terminal_withTerminal", "__terminal_readEvent", "__env_getArgs", "__process_spawn_process", "__process_write_stdin", "__process_close_stdin", "__process_cancel", "__stream_async_exec_process", "__stream_cancel_process_source"}
	for i, name := range old {
		if EffectBuiltinNames[i] != name {
			t.Fatalf("persisted index %d changed", i)
		}
	}
	if len(EffectBuiltinNames) <= len(old) || EffectBuiltinNames[len(old)] != "__process_spawn_result" {
		t.Fatal("new effect must be appended")
	}
}
