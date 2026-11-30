### Added

- The strict bytecode VM executes integer bitwise operators and logical shifts with dedicated instructions. The performance sweep tracks depth-4 chess perft with exact count checks for both positions.

### Changed

- Scalar bitwise contracts can now be checked using 64-bit bitvectors. Previously skipped contracts can now report violations, including negative shift counts. Bitwise goals that use integers inside records, ADTs, or lists still report an unsupported-encoding skip.
