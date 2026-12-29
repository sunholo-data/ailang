### Fixed — later stages of a long program are compiled to machine code too (2026-12-29)

The VM stopped compiling busy functions after 8 rounds, without a message. A program with many stages ran the later ones on the VM.
Now it goes on until the compiled code reaches a fixed size (512 functions), and `AILANG_COMPILE_TRACE=1` says when that happens. The
`hidden_signal` demo takes 1.1 s instead of 2.1 s. Its peak memory rose from 1.2 to 1.6 GB, for the lists that its picture stage now
handles in compiled code.
