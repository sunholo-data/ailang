### Fixed

- `ailang check` now warns when a map key or set element contains a function inside repeated generic wrappers such as `Box[Box[int -> int]]` (#2376).
