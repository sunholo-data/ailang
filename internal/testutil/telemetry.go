package testutil

import "os"

// ClearTelemetryEnv removes the settings that turn on trace and metric export.
// Call it from TestMain in a package that starts ailang processes: each one
// inherits a developer's settings, exports the test's spans to their real
// project and waits for that on exit. On 2026-12-27 one `ailang run` took 0.35 s
// that way and 2 s with the network blocked, as in `make test`, against 0.04 s.
func ClearTelemetryEnv() {
	for _, name := range telemetryEnv {
		_ = os.Unsetenv(name)
	}
}

// Literals, checked against internal/config by the test: config's own tests
// import this package, so it cannot import config.
var telemetryEnv = []string{
	"OTLP_GOOGLE_CLOUD_PROJECT",
	"OTEL_EXPORTER_OTLP_ENDPOINT",
	"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
	"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
}
