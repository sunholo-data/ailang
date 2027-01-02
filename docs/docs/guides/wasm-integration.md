---
id: wasm-integration
title: WebAssembly Integration Guide
sidebar_label: WASM Integration
reviewed: 2026-11-26
reviewBy: 2027-02-26
---

# WebAssembly Integration Guide

AILANG compiles to WebAssembly (`ailang.wasm`, ~33 MB uncompressed / ~7 MB gzipped with embedded stdlib) so browsers can type-check, evaluate, and run effectful AILANG modules offline with zero backend.

:::tip See WASM in Action
Try the live browser demos: [DocParse](https://www.sunholo.com/ailang-demos/docparse.html), [Document Extractor](https://www.sunholo.com/ailang-demos/extractor.html), and [All 9 Demos](https://www.sunholo.com/ailang-demos/).
:::

## Quick Start

Download the release bundle (`ailang.wasm`, `wasm_exec.js`, `ailang-repl.js`) or build from source with `make build-wasm`:

```bash
curl -L https://github.com/sunholo-data/ailang/releases/latest/download/ailang-wasm.tar.gz | tar -xz
# Or build from source:
make build-wasm && cp bin/ailang.wasm "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/ailang-repl.js /path/to/site/
```

`wasm_exec.js` must come from the Go version that built `ailang.wasm`.

<details>
<summary>HTML, Docusaurus, and React setup snippets</summary>

**Vanilla HTML:**
```html
<script src="wasm_exec.js"></script>
<script src="ailang-repl.js"></script>
<script>
  const repl = new AilangREPL();
  repl.init('/path/to/ailang.wasm').then(() => {
    console.log(repl.eval('1 + 2')); // "3 :: Int"
  });
</script>
```

**Docusaurus / React:** Copy `ailang.wasm` + `wasm_exec.js` to `docs/static/wasm/`, copy `web/ailang-repl.js` + `web/AilangRepl.jsx` to `docs/src/components/`, add `/wasm/wasm_exec.js` (`async: false`) to `scripts` in `docusaurus.config.js`, and render `<AilangRepl />` in MDX.

</details>

## JavaScript API (`AilangREPL`)

| Method | Returns | Purpose |
|---|---|---|
| `init(wasmPath)` / `onReady(cb)` | `Promise` / `void` | Initialize WASM binary and embedded stdlib |
| `eval(input)` / `command(cmd)` / `reset()` | `string` | Evaluate expression, run REPL command (`:type`, `:help`), or reset state |
| `getVersion()` / `getVersionInfo()` / `needsContinuation(line)` | `string \| Object \| bool` | Version info and multi-line input check |
| `loadModule(name, code)` | `{success, exports?, error?}` | Compile and register an AILANG module |
| `listModules()` / `importModule(name)` | `string[]` / `string` | List loaded modules, or import one into the REPL |
| `call(mod, fn, ...args)` | `{success, result?, display?, error?}` | Call an exported function. Arguments can be numbers, strings, booleans, arrays or objects; `result` is a JavaScript value and `display` is its AILANG text |
| `setEffectHandler(cap, op, fn)` / `setAIHandler(fn)` / `grantCapability(cap)` | `{success, error?}` | Bridge AILANG capabilities (`IO`, `FS`, `AI`) to JS callbacks, or grant one that has a built-in implementation (`Net`, `Clock`) |
| `evalAsync(input)` / `callAsync(mod, fn, ...args)` | `Promise` | Async variants required when JS effect handlers return `Promise`s. `callAsync` takes only number, string and boolean arguments |

```javascript
const repl = new AilangREPL();
await repl.init('/wasm/ailang.wasm');

const loaded = repl.loadModule('invoice', `
module invoice
import std/math (intToFloat)

export func add(x: int, y: int) -> int = x + y
export func greet(name: string) -> string = "Hello, \${name}"
export func calculateTotal(quantity: int, unitPrice: float) -> float =
  intToFloat(quantity) * unitPrice
`);
if (!loaded.success) throw new Error(loaded.error);

console.log(repl.call('invoice', 'add', 2, 3).result);                // 5
console.log(repl.call('invoice', 'greet', 'AILANG').result);          // "Hello, AILANG"
console.log(repl.call('invoice', 'calculateTotal', 3, 19.99).result); // 59.97
```

Inside a JavaScript template literal, write AILANG's `${...}` as `\${...}` and `\` as `\\`.

## Effect Handlers in the Browser

In the browser, JavaScript callbacks can back AILANG's `! {IO}`, `! {FS}`, and `! {AI}` effects. `std/net` and `std/clock` never call JavaScript handlers: they use the HTTP client and clock built into the WASM binary, and only need `grantCapability`. To control a request from JavaScript, `fetch` it yourself and pass the text to `call`. Use `ailangEvalAsync` / `ailangCallAsync` (or `repl.evalAsync` / `repl.callAsync`) whenever any handler is `async`:

```javascript
ailangSetEffectHandler("IO", {
  print:    (msg) => { output.textContent += msg; },
  println:  (msg) => { output.textContent += msg + '\n'; },
  readLine: ()    => prompt("Enter input:")
});

ailangSetAIHandler(async (input) => {
  const resp = await fetch('/api/ai', { method: 'POST', body: input });
  return await resp.text(); // auto-grants AI capability
});

repl.loadModule('demo', `
module demo
import std/ai as AI
export func ask(question: string) -> string ! {AI} = AI.call(question)
`);

const answer = await ailangCallAsync('demo', 'ask', 'What is 2+2?');
```

For typed multi-turn `std/ai` (`step`, `stepWithCache`, `stepWithStream`), see [Browser `ai.step` (BYO API key)](./wasm-ai-step-byo-key.md).

What crosses between JavaScript and AILANG is checked against the declared types:

- An object for a record may have more fields than the type; they are left out. A missing field is an error.
- An ADT value is `{_ctor: "Ok", _fields: [...]}`, or `ailangADT("Ok", ...)`. A handler returns the type that the
  effect's operation declares.
- An AILANG function becomes a JavaScript function. Your code may keep it and call it later, for example
  when an event arrives.

### Loading a module again

`ailangLoadModule` with a name that is already loaded replaces that module, and compiles the modules that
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

## Capabilities, Deployment & Troubleshooting

| Feature | CLI | WASM |
|---|---|---|
| Stdlib (`std/*`) | Yes | Embedded (`importModule('std/list')`) |
| Effects (`IO`, `Net`, `FS`, `AI`, `Clock`) | `--caps` | JS callbacks for `IO`, `FS` and `AI`; built-in `Net` (subject to CORS) and `Clock` |
| Custom file imports | Yes | Use `loadModule()` |
| REPL history persistence | Yes | No |

<details>
<summary>Static hosting, CI/CD bundling, and common troubleshooting</summary>

- **Nginx / CDN**: Enable `gzip_types application/wasm;`, set `Cache-Control "public, max-age=31536000, immutable"`, and add `<link rel="preload" href="/wasm/ailang.wasm" as="fetch" crossorigin>`.
- **"ambiguous type variable α with classes [Num]"**: Add explicit parameter/return type annotations on numeric REPL functions (`let add: Int -> Int -> Int = ...`).
- **"module X not loaded"**: Call `repl.loadModule(name, code)` before `importModule(name)` or `call(name, ...)`.
- **Effects silent or failing**: Register handlers or call `repl.grantCapability(...)` before running, and use `evalAsync`/`callAsync` for Promise-returning callbacks.

</details>

## Next Steps

- [Live Playground](/docs/playground) · [Browser `ai.step` (BYO key)](./wasm-ai-step-byo-key) · [Web Example Source](https://github.com/sunholo-data/ailang/blob/main/web/example.mdx)
