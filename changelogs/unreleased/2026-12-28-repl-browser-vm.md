### Changed — the REPL and the browser build run on the bytecode VM

`ailang repl` and the browser build no longer use the evaluator. In the browser build, run in Node, `fib(20)`
takes 1.5 ms instead of 80 ms, a call of a small function 0.02 ms instead of 0.7 ms, and a test page needed
69 MB instead of 95 MB. Start-up time is the same (3.3 s), and
the file is 3.4% larger.

What behaves differently:

- To load a module again compiles the modules that import it again too, so their top-level values are
  computed again. They kept the old values before. One that no longer compiles returns the compiler's error.
- If the new module declares other types, names at the prompt that use the old ones must be defined or
  imported again. The error says so.
- Arguments and handler results from JavaScript are checked against the declared types. `half(5)` works for a
  `float` parameter, and `inc(1.5)` for `func inc(x) = x + 1`. A value of the wrong type is an error, also
  where the evaluator happened to give an answer.
- A constructor that a module no longer has is forgotten when the module is loaded again.

### Fixed — Go embedding: a returned function may be called from several goroutines at once

Such a call could fail with "a function was called while its program was running".
