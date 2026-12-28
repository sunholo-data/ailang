### Added — functions without arguments in compiled code

With `AILANG_COMPILE=on`, functions such as `pure func nan() -> float = 0.0 / 0.0` or `defaultOdeConfig()`, and all functions that
call them, can now run as machine code. Results and errors are the VM's. In programs that use the packages `distributions` and
`survival`, this makes the whole run 2 to 3.4 times as fast as before. A `()` inside a list, record or constructor, or as a result, still
runs on the VM.
