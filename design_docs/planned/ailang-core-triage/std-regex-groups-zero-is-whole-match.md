# std/regex: RegexMatch.groups[0] is the whole match — already documented

- **Date**: 2026-02-27
- **Class**: already-covered
- **Recommend**: duplicate-of `design_docs/implemented/v0_30_0/m-stdlib-regex.md`
- **Searched**: `regex` in design_docs/; `groups\[0\]` and `whole match` across design_docs/, docs/, std/; `RegexMatch` in docs/
- **Estimate**: n/a (duplicate)

The report claims the docs "say 'capture groups'" and therefore imply `groups[0]` is the first
capture, making `groups[0] = whole match` an undocumented Go `FindSubmatch` convention. But the
convention is explicitly stated in the very docstring the report quotes — the reporter read only
its first line:

- `std/regex.ail` (`RegexMatch` docstring): line 24 says "capture groups", and **line 25
  immediately continues: "groups[0] is the whole match; groups[i] is capture group i. Optional
  groups that did not participate report start = end = -1 and text = \"\"."** The report's quote
  stops at line 24.
- `design_docs/implemented/v0_30_0/m-stdlib-regex.md` (`RegexMatch` spec, doc says :164-165,
  verified current): identical wording — "groups[0] is the whole match; groups[i] is capture
  group i" — plus a worked example using `m.groups[1].text` / `m.groups[2].text` for the first
  and second captures (doc's "level"/"body" example, :243-244). This is the design-doc ruling
  the rubric's row 1 looks for.
- `docs/docs/prompts/current.md` (std/regex teaching section, "A `RegexMatch` is ..."): "groups
  includes the whole match first". Same text mirrored into `docs/static/llms-full.txt` (:4650).

So the behaviour is intentional, spec'd at design time, and documented at all three layers an
AILANG programmer touches: module docstring (what `ailang prompt`/REPL tooling surfaces), design
doc, and teaching prompt. Code written *from those* sources gets the indexing right; the report's
own repro found `["obj.v", "obj"]`, exactly as documented.

**Residual gap worth a note, not a doc:** `docs/docs/reference/stdlib.md` covers `std/regex` only
as a one-line table entry (:30) with no `RegexMatch` detail, so someone reading only the web
reference misses the convention. If the maintainers want to close that, it is a one-sentence
addition to that table entry or a short std/regex section — not a design decision. The report's
alternative remedy (expose `m.captures` separately) would duplicate the existing field and change
the public type surface for no documented-confusion payoff; the design doc already fixed the
indexing convention, and `groups` is the Go/PCRE-universal shape.
