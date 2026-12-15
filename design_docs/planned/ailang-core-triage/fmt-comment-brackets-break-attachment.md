# ailang fmt: any `{`, `}` or `[` in comment text breaks (or silently corrupts) comment attachment

- **Date**: 2026-12-15
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `could not be attached to any boundary`, `comment attachment`, `AttachComments`, `envelope`, `hard left wall`, `inStringSpan`/`matchBracket` in design_docs/ and docs/; `FEFF` in `*.ail`; checked `design_docs/planned/ailang-core-triage/fmt-roundtrip-interpolation-defect.md` (different defect — interpolation re-sugaring, not comment attachment) and `design_docs/implemented/v0_30_0/m-ailang-fmt-phase2.md` (the attachment design — states the contract the code violates, does not cover this failure). No existing doc rules on the fix.
- **Estimate**: omit (design-doc)

## Reporter's mechanism is wrong; the real one (verified at HEAD 68da33ec)

The report blames string-escape decoding of comment text shifting byte lengths. Disproved empirically: `\n`/`\t` inside the comment pass; a plain `u{FEFF}` with **no backslash** fails identically; a bare `"` passes. The trigger is **bracket characters in comment text**:

| comment body | `fmt --check` |
|---|---|
| `-- plain comment` | OK |
| `-- X \n Y`, `-- X \t Y` | OK |
| `-- open brace { only` | **Error: could not be attached to any boundary** |
| `-- braces {} balanced` | **Error** |
| `-- shape is {name: string}` | **Error** |
| `-- bracket [ only` | **Error** |
| `-- close brace } only` | no error, but attachment is silently corrupted (see below) |

`\u{FEFF}` triggers via its **braces**, not the escape — which is why the reporter's escape theory looked plausible. Mechanism: `openBraceBefore` (`internal/format/attach.go`) scans left from a list's first child for the nearest `{`/`[`, and `matchBracket`/`WidenLeft`/`enclosingLetWall` (`internal/format/envelope.go`) all skip only **string spans** (`inStringSpan`) — comment bytes are scanned as if they were code. A `{` inside a comment between a block's real `{` and its first child is taken as the block's opening brace; `listEnd` then matches that false opener to the next `}` (often inside the same comment), so the comment itself falls before every list's `[lo, hi]` range and attachment fails closed with the reported error. A `}` in a comment instead *shortens* `listEnd` to inside the comment and the file still formats — attachment proceeds with a corrupted wall/end, so the same defect can also mis-attach silently in shapes that don't error. A top-level comment with `{` escapes only when a real `{` sits between it and the scan start; nothing excludes comment bytes anywhere in these scans.

This contradicts the governing design doc explicitly: `design_docs/implemented/v0_30_0/m-ailang-fmt-phase2.md` ("Child-boundary resolution") specifies byte-level bracket matching **"over code bytes … brackets inside comments/literals are excluded by the region map"** — but the region map covers only string/char/regex/quasiquote literals, never comments, even though the envelope already holds each comment's exact `Start`/`End` (`lexer.Comment`). The implementation deviates from a documented invariant.

Real-world impact as reported: `ailang-parse` repo `docparse/services/csv_parser.ail:26` (a comment quoting `\u{FEFF}id`) makes fmt refuse the whole file. Any comment mentioning record syntax `{name: string}`, `${...}`, `\u{...}` etc. trips it — common in AI-authored explanatory comments.

## Why design-doc, not direct-fix

- **Exceeds direct-fix thresholds**: the fix is to make all four byte-level scan sites (`matchBracket` ~envelope.go:357, `WidenLeft` ~:325, `openBraceBefore` attach.go:~453, `enclosingLetWall` attach.go:~382 — all funnel through `inStringSpan`) skip comment spans as well as literal regions, i.e. a new/extended opaque-span helper in `internal/format/envelope.go` plus a rename/doc update of `inStringSpan`'s contract — ~10–20 lines plus tests. Over `DIRECT_FIX_MAX_LINES` (2).
- **Contract change with a corpus gate**: it widens the fail-closed attachment contract (files that error today must format losslessly), and the phase2 doc itself gates such changes on zero refusals over the corpus plus the marker property test — a doc-level decision, not a two-liner.
- **Silent-corruption shape needs a ruling too**: fixing only the error case leaves the `}`-shortens-`listEnd` hazard (mis-attachment without error). The doc should require comment-span opacity at *every* byte-level scan, and add corpus/property fixtures for `{`-only, `}`-only, and balanced-braces comments.

## Notes for whoever picks it up

- Root fix belongs in the envelope: build a comment-span interval list (from `e.comments`, already byte-exact on the normalized source) alongside `stringSpans()`, and have the scanners treat comment interiors as opaque exactly like string interiors. Do NOT push comments into the literal-region map — `AnchorOf` clamps anchors to region starts, which would corrupt comment-adjacent token anchors.
- Add repros to `internal/format/attach_test.go`/`corpus_comment_test.go`: `{` alone, `}` alone, balanced `{}`, `[` alone, `{...}` in a top-level comment, and a doc-style `{name: string}` — the corpus sweeps contain none of these shapes, which is why CI missed it (same gap pattern as the interpolation round-trip triage row).
- Verify idempotence after the fix: `-- close brace } only` currently round-trips only because the corrupted attachment happens to be harmless in the minimal case.
