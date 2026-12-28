### Fixed — Go embedding: arguments of a function that AILANG code returned are checked

Since v1.7.0, `pkg/embed` runs programs on the bytecode VM, whose compiled code finds
a record field by its position. The arguments of an export were checked against its
declared types, but those of a function that a call had *returned* were not. If Go
code passed such a function a record with fields its type does not have, it could
read the wrong field without an error.

A compiled function now keeps its type, and what Go code passes to it is checked the
same way: extra fields are left out, a whole number is accepted for a `float`, and a
missing field or a value of another type is an error. Programs run with `ailang run`,
and requests to `serve-api`, were not affected.
