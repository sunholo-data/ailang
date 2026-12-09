### Added — CI fails on a breaking change to the Stable stdlib surface

`make check-stable-surface` (in the `checks` job, which every release requires) compares
each Stable export of `std/` with the goldens at the last final release tag, v1.0.0 today.
Removing an export, changing its type, class constraints or effect row, adding a
constructor to a Stable type, or lowering a tier fails the build. Re-freezing the goldens
does not get a break past it: until now `make verify-stdlib` only checked that the goldens
matched the code, so `make freeze-stdlib` accepted a removal exactly as it accepted an
addition. New exports, new modules and Experimental → Stable still pass. An accepted break
needs an entry in `stability/overrides.yaml` with its reason, issue and approver, and the
entry expires with its baseline. The gate is an AILANG program, `tools/stable_surface/`:
`rules.ail` is the pure decision, `main.ail` reads git and the goldens, and it runs on the
binary each change builds, allowed only git's `describe`, `rev-parse`, `ls-tree` and
`show`. `make test-check-stable-surface` runs its 48 tests, a must-fail case for every
rule; each rule was mutated in turn and a test failed every time. Design:
`design_docs/planned/v1_0_0/m-v1-release-gates.md` §4 (M6).

### Added — `ailang iface` records callback effect rows (`type_rows`)

The `type` of an export prints effect labels but never an effect-row variable, so
`mapE`'s `(f: a -> b ! {e}, xs: [a]) -> [b] ! {e}` read `((a)->b,list[a])->list[b]`, and
a change that stopped a callback's effects reaching the result was invisible to every
gate. Exports whose rows carry a variable now also have `type_rows`
(`((a)->b!{c},list[a])->list[b]!{c}`); 37 std exports gain it, 25 of them Stable. It is
left out of interface hashing and of the registry signature set, so no package identity
moves: with `type_rows` removed, all 49 std interfaces are byte-identical to v1.0.0's.
v1.0.0's rows are recorded in `stability/baseline-type-rows/v1.0.0.json`, pinned to the
tag's `std/` tree, so callback rows are compared against v1.0.0 from now on.
