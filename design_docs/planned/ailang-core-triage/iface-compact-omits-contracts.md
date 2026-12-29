# cmd/ailang: `ailang iface --compact` silently omits exported `requires`/`ensures` contracts

- **Date**: 2026-12-29
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `compactInterface`, `outputInterface`, `InterfaceJSON`, `FuncJSON.Contracts`, `TestCompactInterface` across `cmd/ailang/` and `internal/iface/`
- **Estimate**: ~12–20 lines in `cmd/ailang/check.go` (`compactInterface`) + unit test in `cmd/ailang/check_compact_test.go`

## Why

Found while preparing the Symbiosis Clause 4 swarm experiment (`tools/pkgpar_swarm/`, Queue Item 5: pre-injecting `ailang iface --compact <deps>` into tier-0 local `AILANG 12B` package workers alongside lead-written Z3 `requires`/`ensures` contracts; also directly affects Queue Item 9(b) downstream contract visibility).

`internal/iface/json.go:67` already serializes normalized `requires`/`ensures` clauses on every exported function (`Contracts []string \`json:"contracts,omitempty"\`` — M-PKG-PARALLEL-AGENTS D7), so `ailang iface <module>` (full JSON) includes them. **However, `compactInterface()` in `cmd/ailang/check.go:447-503` neither unmarshals nor renders `Contracts`:**

```go
// cmd/ailang/check.go:453-458
Funcs []struct {
    Name       string `json:"name"`
    Type       string `json:"type"`
    Tier       string `json:"tier"`
    ReplacedBy string `json:"replaced_by"`
} `json:"funcs"`
```

### Live reproduction (2026-12-29, `AILANG v1.6.3` / `dev` `1e96f96`)

`tools/pkgpar_swarm/task-chess/base/board/board.ail` exports 5 contracted functions (`bit`, `coordToSq`, `fileOf`, `rankOf`, `popcount`, carrying 5 `requires` and 5 `ensures` clauses). Running:

```bash
ailang iface --compact tools/pkgpar_swarm/task-chess/base/board/board.ail
```

emits:

```text
module tools/pkgpar_swarm/task-chess/base/board/board
type Position = {bb: int, bk: int, bn: int, bp: int, bq: int, br: int, ep: int, fullmove: int, halfmove: int, rights: int, wb: int, white: bool, wk: int, wn: int, wp: int, wq: int, wr: int}
bit : (int)->int
bitScan : (int)->int
colorOffset : (bool)->int
coordToSq : (int,int)->int
...
fileOf : (int)->int
...
popcount : (int)->int
rankOf : (int)->int
```

Every `requires` and `ensures` clause is silently dropped. Any agent or harness (including `AILANG 12B`, Claude, and `pkgpar_swarm` workers) relying on `ailang iface --compact` to learn how to call a contracted dependency cannot see its preconditions or postconditions — forcing either Z3 contract violations (`requires` missed at call sites) or falling back to reading the dependency's full `.ail` source (defeating `--compact`'s ~85–90% context reduction).

## Suggested fix

1. Add `Contracts []string \`json:"contracts"\`` to the anonymous `Funcs` struct inside `compactInterface` (`cmd/ailang/check.go:453`).
2. When `len(f.Contracts) > 0`, render them compactly on indented lines directly under `f.Name : f.Type` (or inline bracketed suffix), e.g.:
   ```text
   bit : (int)->int
     requires (sq >= 0 && sq < 64)
     ensures (result != 0 && (result & (result - 1)) == 0)
   ```
   (preserving exact existing output when `Contracts` is empty, so `TestCompactInterface` and all uncontracted stdlib modules remain byte-identical).
3. Add a regression test in `cmd/ailang/check_compact_test.go` covering a `FuncJSON` with both `requires` and `ensures` (plus one without contracts) and an end-to-end CLI test against `tools/pkgpar_swarm/task-chess/base/board/board.ail` or a small contracted fixture.
4. Re-measure on both `AILANG 12B` and frontier models (Opus/Haiku) per Symbiosis Guardrail ("No language change for one model's sake") to confirm compact-iface contract visibility improves call-site contract compliance without regressing frontier token efficiency.
