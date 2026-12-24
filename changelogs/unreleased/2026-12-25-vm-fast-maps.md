### Changed — maps and sets run up to 3 times faster on the VM (2026-12-25)

On the bytecode VM, the default engine, `std/map` and `std/set` now keep the versions of a map in one shared hash
table instead of a tree. A program that carries one map forward no longer copies a path for each `insert`, `remove`
or `update`. Against v1.6.2, counting takes 0.40 of the CPU time, 600,000 inserts 0.34, a visited set of `(int, int)`
0.31, and 1M lookups 0.62. Programs that branch from old versions at every step take up to 1.07.
Values, key order, `show` and error texts are the same.

**Programs that go back to old versions of a large map can see short pauses.** Changing an old version, or reading one
that is more than eight changes behind, converts it to a tree. At 200,000 entries that takes about 30 ms, or 60 ms with
tuple keys, and the longest step we found was about 140 ms. A program that keeps many old versions and uses them can cause
several such steps. After the second old version, the map and what `insert`, `remove` and `update` make from it stay
trees, at the speed of v1.6. **The way back is `M.fromList(M.toList(m))`**, which starts a new table. Maps of up to eight
entries have no pauses. An old version that is still held can keep up to 8 MB of replaced text alive.

The evaluator does not change. Design:
[M-VM-FAST-MAPS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-vm-fast-maps.md).
