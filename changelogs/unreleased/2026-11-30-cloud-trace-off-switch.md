### Changed — Cloud Trace export is enabled by `OTLP_GOOGLE_CLOUD_PROJECT` only

`GOOGLE_CLOUD_PROJECT` no longer turns on Google Cloud Trace export. It is the general cloud
identity (Gemini, Vertex, Pub/Sub, Firestore), and a process that set it for that work got trace
export too, with no way to keep one without the other. A launchd eparse sync whose identity lacked
`cloudtrace.traces.patch` logged ~37,000 PermissionDenied lines (~10 MB/day) that way and buried a
real parse failure for ~38 h. **Migration:** where you want Cloud Trace, set
`OTLP_GOOGLE_CLOUD_PROJECT=<project>`. Prod Cloud Run services and executor-spawned children
already set it. `ailang trace list` / `trace view` still read from `GOOGLE_CLOUD_PROJECT` (reading
is not exporting).

### Added — OpenTelemetry-standard off switches for trace export

`OTEL_SDK_DISABLED=true` turns off all export (Cloud Trace, OTLP traces and OTLP metrics);
`OTEL_TRACES_EXPORTER=none` turns off trace export (Cloud Trace and OTLP traces) and keeps OTLP
metrics. Both win over any project or endpoint variable, and also stop the run path from
collecting spans that would go nowhere.

### Fixed — Cloud Trace export failures that cannot recover are logged once, not every 5 s

A PermissionDenied, Unauthenticated or NotFound from Cloud Trace now logs one line naming the
project and the code, then disables export for the rest of the process. Previously every batch
failed, and each failure was printed twice (by the exporter's error handler and again by the batch
processor), with the full troubleshooting URL each time. Transient errors are still returned
and retried as before, now printed once per batch.
