---
id: wasm-integration
title: WebAssembly Integration Guide
sidebar_label: WASM Integration
reviewed: 2027-01-02
reviewBy: 2027-04-02
---

# WebAssembly Integration Guide

AILANG compiles to WebAssembly (`ailang.wasm`, ~33 MB uncompressed / ~7 MB gzipped with embedded stdlib) so browsers can type-check and run AILANG modules with no backend.

:::tip See WASM in Action
Try the live browser demos: [DocParse](https://www.sunholo.com/ailang-demos/docparse.html), [Document Extractor](https://www.sunholo.com/ailang-demos/extractor.html), and [All 9 Demos](https://www.sunholo.com/ailang-demos/).
:::

## Quick Start

Download the release bundle. Its three files (`ailang.wasm`, `wasm_exec.js`, `ailang-repl.js`) come from the same build:

```bash
curl -L https://github.com/sunholo-data/ailang/releases/latest/download/ailang-wasm.tar.gz | tar -xz
```

Or build from a checkout. `wasm_exec.js` must come from the Go version that built the binary:

```bash
make build-wasm
cp bin/ailang.wasm web/ailang-repl.js "$(go env GOROOT)/lib/wasm/wasm_exec.js" /path/to/site/
```

Then load both scripts and start the REPL:

```html
<script src="wasm_exec.js"></script>
<script src="ailang-repl.js"></script>
<script>
  const repl = new AilangREPL();
  repl.init('/path/to/ailang.wasm').then(() => {
    console.log(repl.eval('1 + 2')); // 3 :: Int
  });
</script>
```

**Docusaurus:** put `ailang.wasm` and `wasm_exec.js` in `static/wasm/`, `ailang-repl.js` in `static/js/`, and `web/AilangRepl.jsx` in `src/components/`. Add `/wasm/wasm_exec.js` and `/js/ailang-repl.js` (both `async: false`) to `scripts` in `docusaurus.config.js`, then import and render `<AilangRepl />` in MDX.

## JavaScript API (`AilangREPL`)

| Method | Returns | Purpose |
|---|---|---|
| `init(wasmPath)` / `onReady(cb)` | `Promise` / `void` | Initialize WASM binary and embedded stdlib |
| `eval(input)` / `command(cmd)` | `string` | Evaluate an expression or run a REPL command (`:type`, `:help`) |
| `reset()` | `string` | Clear the session, including your modules and granted capabilities |
| `getVersion()` / `getVersionInfo()` / `needsContinuation(line)` | `string \| Object \| bool` | Version info and multi-line input check |
| `loadModule(name, code)` | `{success, exports?, error?}` | Compile and register a module |
| `listModules()` / `importModule(name)` | `string[]` / `string` | List loaded modules, or import one into the prompt |
| `call(mod, fn, ...args)` | `{success, result?, display?, error?}` | Call an exported function |
| `setEffectHandler(cap, handlers)` / `setAIHandler(fn)` | `{success, error?}` | Back an effect with JavaScript and grant its capability |
| `grantCapability(cap)` | `{success, error?}` | Grant a capability without a handler |
| `evalAsync(input)` / `callAsync(mod, fn, ...args)` | `Promise` | Required when an effect handler returns a `Promise` |

```javascript
const repl = new AilangREPL();
await repl.init('/wasm/ailang.wasm');

// Write \${...} so that AILANG, not the JavaScript template, fills it in.
const loaded = repl.loadModule('demo/math', `
module demo/math
export func add(x: int, y: int) -> int = x + y
export func greet(name: string) -> string = "Hello, \${name}"
`);
if (!loaded.success) throw new Error(loaded.error);

repl.call('demo/math', 'add', 2, 3).result;      // 5 (a JavaScript number)
repl.call('demo/math', 'greet', 'Ada').result;   // "Hello, Ada"
```

`result` is a JavaScript value; `display` is the text that AILANG's `show` gives. `call` accepts numbers, strings, booleans, arrays and objects. `callAsync` accepts only numbers, strings and booleans, so pass structured data to it as a JSON string.

## Effect Handlers in the Browser

Handlers are keyed by operation name. Use `callAsync` or `evalAsync` if any handler is `async`:

```javascript
repl.setEffectHandler('IO', {
  print:    (msg) => { output.textContent += msg; },
  println:  (msg) => { output.textContent += msg + '\n'; },
  readLine: ()    => prompt('Enter input:') ?? ''
});

repl.setAIHandler(async (input) => {
  const resp = await fetch('/api/ai', { method: 'POST', body: input });
  return await resp.text();
});

repl.loadModule('demo/ask', `
module demo/ask
import std/ai as AI
export func ask(question: string) -> string ! {AI} = AI.call(question)
`);

const answer = await repl.callAsync('demo/ask', 'ask', 'What is 2+2?');
console.log(answer.success ? answer.result : answer.error);
```

| Effect | In the browser |
|---|---|
| `IO`, `FS`, `Stream` | Your `setEffectHandler` functions. `IO` is granted from the start and prints to the console by default |
| `AI` | `setAIHandler`. For typed multi-turn `step` calls, see [Browser `ai.step` (BYO API key)](./wasm-ai-step-byo-key.md) |
| `Clock` | Built in: call `grantCapability('Clock')`. Handlers are ignored |
| `Net` | Handlers are ignored, so `std/net` cannot be routed through `fetch`. Fetch in JavaScript and pass the response to your function as an argument |

What crosses between JavaScript and AILANG is checked against the declared types:

- An object for a record may have more fields than the type; they are left out. A missing field is an error.
- An ADT value is `{_ctor: "Ok", _fields: [...]}`, or `ailangADT("Ok", ...)`. A handler returns the type that the
  effect's operation declares.
- An AILANG function becomes a JavaScript function. Your code may keep it and call it later, for example
  when an event arrives.

### Loading a module again

`loadModule` with a name that is already loaded replaces that module, and compiles the modules that
import it again. Their top-level values are computed again too. If one of them no longer compiles, calls of it
return the compiler's error until you load a version that fits. At the prompt, names keep the code they
had. If the new module declares other types, names that use the old ones must be defined or imported again.

## Cognitive OS Substrate

The WASM build includes the Go-side **Cognitive OS substrate** for deterministic, replayable browser agents (`examples/cognitive_os/single_agent_replay.ail`):

| Effect | Stdlib | JS Bridge / Status |
|---|---|---|
| `DOM` | `std/dom` | Scoped DOM mutations (`AddPanel`, `UpdateNode`, `RemoveNode`, `AddTimeline`, `applyPatchResult`); `ailangSetDOMApplyPatchHandler` / `ailangSetDOMApplyBatchHandler` |
| `Msg` | `std/cognition` | Transport-independent mailbox messaging (`sendMsgResult`); `ailangSetMsgSendHandler` / `ailangSetMsgRecvHandler` |
| `Trace` | `std/trace` | Cognitive event log with Lamport-clock JSONL replay |

```ailang
module myagent

import std/dom (DOMPatch, AddPanel, applyPatchResult)
import std/cognition (sendMsgResult)
import std/result (Result, Ok, Err)

export func renderHeatmap(region: string) -> string ! {DOM} = {
  match applyPatchResult(region, AddPanel("Status", "Running...")) {
    Ok(r)  => "node:${r.node_id}",
    Err(e) => "failed:${e.code}"
  }
}

export func relay(to: string, payload: string) -> string ! {Msg} = {
  match sendMsgResult(to, payload) {
    Ok(r)  => "sent:${r.msg_id}@${show(r.clock)}",
    Err(e) => "send_failed:${e.code}"
  }
}
```

## Deployment & Troubleshooting

- **Nginx / CDN**: Enable `gzip_types application/wasm;`, set `Cache-Control "public, max-age=31536000, immutable"`, and add `<link rel="preload" href="/wasm/ailang.wasm" as="fetch" crossorigin>`.
- **"ambiguous type variable α with classes [Num]"**: Add parameter and return types to the function.
- **"module X not loaded"**: Call `repl.loadModule(name, code)` before `importModule(name)` or `call(name, ...)`. The standard library is already loaded.
- **Effects failing**: Register the handler or call `repl.grantCapability(...)` before running, and use `evalAsync`/`callAsync` for Promise-returning handlers.

## Next Steps

- [Live Playground](/docs/playground) · [Browser `ai.step` (BYO key)](./wasm-ai-step-byo-key)
