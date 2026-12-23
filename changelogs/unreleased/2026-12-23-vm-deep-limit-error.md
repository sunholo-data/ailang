### Fixed — The recursion limit through a callback is reported at once on the VM

- A program that passed `--max-recursion-depth` while recursing through `map` or another callback took time that grew with the square of the depth: 27 s at 120,000 calls, now 0.06 s. The error text is unchanged.
