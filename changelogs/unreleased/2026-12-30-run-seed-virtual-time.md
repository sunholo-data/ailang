### Fixed — `ailang run --seed` and `--virtual-time` had no effect (2026-12-30)

Both flags printed a line and changed nothing. They now work on the VM, on the evaluator and for each `--batch` input.

- `--seed N` makes `std/rand` draws repeatable, including `--seed 0`. For `Rand[mode=seeded]` it beats `AILANG_SEED`. `uuid4`, `Rand[mode=crypto]` and `randomBytes` outside seeded mode stay random.
- `--virtual-time` starts `now()` at 0, and only `sleep` moves it, without waiting. A program that polls `now()` without sleeping never sees time pass.

The flags are independent: a seed alone leaves the clock real.
