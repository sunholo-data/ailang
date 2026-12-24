### Fixed — Secrets in file paths and URLs could reach Google Cloud Trace

With `OTLP_GOOGLE_CLOUD_PROJECT` set and no OTLP endpoint, the spans of effect
operations carried `fs.path`, `stream.url`, `process.command` and the text of
failed calls as they were, also when they held a labelled value such as one from
`std/secret`. Now a program that handles labelled values exports none of these
there. If you used that setting with secrets in paths, URLs or commands, rotate
the secrets.

With an OTLP endpoint only labelled calls were hidden already; the text of their
errors now is too. `AILANG_TRACE_VALUES=off` hides these attributes in every
program, as it does for the rest of the trace. REPL spans no longer show them.

### Fixed — The compile cache works for absolute paths on Windows

A module named by its absolute path (`C:/…`) could not be stored: its cache
directory had a colon in its name, which Windows refuses. Every run compiled it
again and printed `CACHE_WRITE_FAILED`.
