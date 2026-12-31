### Fixed

- Contract evaluations now run `ai-check` from the harness executable by default. A different AILANG version on `PATH` can no longer silently change the verification counters. If the executable cannot be located, verification reports an error.
