### Fixed — a script runs all of its expressions (2027-01-01)

`ailang run` on a file without a module line computed its first expression and silently ignored the
rest: `1 + 1` and `2 + 2` printed only `2`. It now prints the value of each, one per line, as
`examples/runnable/patterns.ail` always said. A top-level `let x = …` is in scope in the rest of the
file, and the name of a `let … in …` no longer leaks out of it. All values are computed before the
first is printed, so a script with an error prints only the error. `embed.Engine.Eval` gives a tuple
for several expressions.
