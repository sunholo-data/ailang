### Fixed

- `ailang test` now resolves generic type arguments in the caller's scope when generating property inputs. An unbound argument that shares a name with a type parameter now produces a `no_generator` skip instead of a false pass or unbounded recursion.
