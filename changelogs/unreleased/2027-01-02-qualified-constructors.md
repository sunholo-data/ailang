### Fixed

- Module aliases now resolve exported ADT constructors in expressions such as `C.Red` and `C.Blue(9)`, even when multiple modules export the same constructor name (#3019).
