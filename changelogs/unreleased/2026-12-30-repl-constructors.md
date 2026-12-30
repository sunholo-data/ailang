### Fixed

- The REPL now remembers imported and locally declared constructors across inputs. After `import std/option (Option, Some, None)`, `Some(3)` evaluates to `Some(3) :: Option Int` (#3111).
