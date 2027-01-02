### Fixed

- `ailang run --process-allow-env=PATH,HOME` limits which host variables child processes inherit, including managed and streaming workers. Use `--process-allow-env=` to inherit none. Omitting the flag preserves existing behavior (#3059).
