### Fixed — the browser (WASM) build accepts effectful `onEvent` / `selectEvents` handlers

`std/stream`'s `onEvent` and `selectEvents` promise an effect-polymorphic handler
(`StreamEvent -> bool ! {e}`), but the builtins they forward to typed the handler as
pure. `ailang check` accepted an effectful handler; the WASM build, whose module
registry types the wrapper from its body, refused it ("argument 2 of `onEvent`
performs {IO}, but `onEvent` takes a pure function there"). On v1.0.0-rc.4 that
stopped every browser module that streams, such as the Gemini Live demos. Both
builtins now carry the open row. A registry test loads the real `std/stream` and an
effectful handler for each function. Fixes #2665.
