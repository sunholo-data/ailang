### Fixed — contracts on a newly added export no longer make a change breaking (class C)

The change classifier (`pkg checkpoint`, `lock --refresh-checkpoints --dry-run`, the publish
cascade) counted any difference in contract lines as class C, including the `requires` and
`ensures` of a function the old version did not export. No dependent can rely on a function
that did not exist, so those contracts are now part of the addition (class B). A contract
added, changed or removed on an existing export is still class C.

Measured in the swarm pilot (2026-12-06): a cheap model that wrote contracts on its new
exports, as the teaching prompt encourages, was refused as making an unapproved breaking
change; the same exports without contracts passed. Replaying the two real checkpoints gives
C before this fix and B after.
