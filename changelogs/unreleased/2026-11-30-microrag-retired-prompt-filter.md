### Fixed — μRAG never injects a chunk from a retired teaching prompt

The μRAG index (`tools/index_ailang_syntax.sh`) is rebuilt by hand, so it outlived the bump to
v0.16.21: on 2026-11-30 every session was still being shown the retired v0.16.20 "Open limitations"
table, including two closed issues and a limitation that no longer reproduces. Both injection paths
(file context and user prompt) now drop a hit whose `[version:…]` tag is not the active prompt
version; untagged hits are unaffected, and if the active version cannot be resolved nothing is
filtered. The user-prompt path searches the top 3 instead of the top 1, so a stale top hit no
longer hides a current one. Re-index after a prompt bump with
`tools/index_ailang_syntax.sh --reset` (an additive run keeps sections the new prompt dropped).
