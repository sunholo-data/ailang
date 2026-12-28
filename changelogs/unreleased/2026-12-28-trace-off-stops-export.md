### Fixed — `AILANG_TRACE=off` stops trace export, not just span collection

With `OTLP_GOOGLE_CLOUD_PROJECT` or `OTEL_EXPORTER_OTLP_ENDPOINT` set, `ailang run`
under `AILANG_TRACE=off`, `AILANG_NO_TRACE=1` or `--trace-tier off` still started the
exporters, sent its root span (which names the program's file) and waited for it.
The off tier now starts no trace exporter, in `run`, `check` and `repl`. OTLP metrics
are not affected; `OTEL_SDK_DISABLED=true` still turns off everything.

`--trace-tier` now governs the whole process, as documented: `--trace-tier standard`
exports even under `AILANG_TRACE=off`, and `--trace-tier deep` also reaches the
`effect.*` spans, which used to follow `AILANG_TRACE` only.
