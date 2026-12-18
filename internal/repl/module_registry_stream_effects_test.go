package repl

import (
	"os"
	"strings"
	"testing"
)

// The WASM build loads modules through ModuleRegistry, which types a stdlib
// wrapper's export from its body. std/stream's onEvent and selectEvents
// promise an effect-polymorphic handler (`StreamEvent -> bool ! {e}`) and
// forward it to the _stream_onEvent / _stream_select_events builtins. When
// those builtins typed the handler as pure, e collapsed to {} here, so the
// browser refused an effectful handler that `ailang check` accepted
// (sunholo-data/ailang#2665).
func TestStreamHandlersAcceptEffectfulCallbacksInRegistry(t *testing.T) {
	reg := NewModuleRegistry()
	for _, mod := range []string{"std/option", "std/result", "std/io", "std/bytes", "std/process", "std/stream"} {
		src, err := os.ReadFile("../../std/" + strings.TrimPrefix(mod, "std/") + ".ail")
		if err != nil {
			t.Fatalf("read %s: %v", mod, err)
		}
		if _, err := reg.LoadModule(mod, string(src)); err != nil {
			t.Fatalf("load %s: %v", mod, err)
		}
	}

	code := `module probe/stream_effects
import std/stream (onEvent, selectEvents, StreamConn, StreamEvent, StreamSource)
import std/io (println)

func cb(e: StreamEvent) -> bool ! {IO} { println("event"); true }

export func viaOnEvent(conn: StreamConn) -> () ! {IO, Stream} = onEvent(conn, \e. cb(e))

export func viaSelectEvents(sources: [StreamSource]) -> () ! {IO, Stream} = selectEvents(sources, \e. cb(e))
`
	if _, err := reg.LoadModule("probe/stream_effects", code); err != nil {
		t.Fatalf("an effectful handler must type-check through the registry as it does in ailang check: %v", err)
	}
}
