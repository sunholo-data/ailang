### Added — runtime list accessors

Go callers can construct, iterate, index, and split immutable AILANG lists without reading the backing slice. `NewList` takes ownership of its input and `ToSlice` returns an independent shallow copy.
