### Fixed — one unsupported key no longer ends `std/terminal` input

`readEvent` reported a key it does not know, such as Ctrl-A, Alt-Enter, Shift-Tab or Ctrl-Left, without removing its
bytes, so every later call failed on them again and no other key arrived. Each such key is now one
`Err(InputFailure(...))`, and the next call reads on. The keys typed around it are kept. The markers of a bracketed
paste are two such errors, and the text between them arrives.
