### Changed — Two type-checker performance tests measure allocation, not elapsed time

- `TestDeepNestingCheckPerformance2361` and `TestCheckScaling2903` failed on busy CI machines with nothing wrong. They now limit bytes allocated, which repeat to within 1% under full load, and still fail with the original fixes reverted.
