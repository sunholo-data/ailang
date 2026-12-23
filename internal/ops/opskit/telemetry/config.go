package telemetry

import (
	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
)

// The four functions here report CONFIGURATION INTENT — which export
// destinations the environment asks for — not registration or delivery. They
// read the environment only, so the language core can consult them (see
// NewEffectSpanWrapper) without linking the SDK. Registration itself lives in
// internal/platform/otel, which reads the same intent through these.

// IsEnabled reports whether an OTLP endpoint is configured and the SDK is not
// switched off (OTEL_SDK_DISABLED=true).
func IsEnabled() bool { return config.OTLPEndpoint() != "" && !config.OTelSDKDisabled() }

// OTLPTracesEnabled reports whether OTLP export should carry traces: OTLP is
// enabled and OTEL_TRACES_EXPORTER is not none. Metrics follow IsEnabled.
func OTLPTracesEnabled() bool { return IsEnabled() && !config.TraceExportDisabled() }

// IsGoogleCloudEnabled reports whether a Cloud Trace project is configured.
func IsGoogleCloudEnabled() bool { return GoogleCloudProject() != "" }

// GoogleCloudProject is the Cloud Trace export project: OTLP_GOOGLE_CLOUD_PROJECT
// only, "" when export is off. Env-only on purpose (see
// config.TraceProjectFromEnv): a non-empty value is what enables export.
func GoogleCloudProject() string { return config.TraceProjectFromEnv() }

// IsDualExportEnabled reports whether both destinations are configured.
func IsDualExportEnabled() bool { return IsGoogleCloudEnabled() && IsEnabled() }
