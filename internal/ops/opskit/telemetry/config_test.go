package telemetry

import "testing"

func TestIsEnabled(t *testing.T) {
	tests := []struct {
		name     string
		endpoint string
		want     bool
	}{
		{"no endpoint", "", false},
		{"with endpoint", "http://localhost:4318", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("OTEL_SDK_DISABLED", "")
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tt.endpoint)
			if got := IsEnabled(); got != tt.want {
				t.Errorf("IsEnabled() = %v, want %v", got, tt.want)
			}
		})
	}
}

// GOOGLE_CLOUD_PROJECT is the general cloud identity; setting it for Gemini or
// Pub/Sub work must not switch Cloud Trace export on (ailang-core report
// 2026-11-30: ~37k PermissionDenied log lines from a launchd eparse sync).
func TestGoogleCloudProject_OnlyTelemetryVarEnablesExport(t *testing.T) {
	t.Setenv("OTEL_SDK_DISABLED", "")
	t.Setenv("OTEL_TRACES_EXPORTER", "")
	t.Setenv("GOOGLE_CLOUD_PROJECT", "general")
	t.Setenv("OTLP_GOOGLE_CLOUD_PROJECT", "")
	if got := GoogleCloudProject(); got != "" {
		t.Fatalf("GoogleCloudProject() = %q with only GOOGLE_CLOUD_PROJECT set, want \"\"", got)
	}
	if IsGoogleCloudEnabled() {
		t.Fatal("IsGoogleCloudEnabled() = true with only GOOGLE_CLOUD_PROJECT set")
	}
	t.Setenv("OTLP_GOOGLE_CLOUD_PROJECT", "telemetry-only")
	if got := GoogleCloudProject(); got != "telemetry-only" {
		t.Fatalf("GoogleCloudProject() = %q, want telemetry-only", got)
	}
}

func TestTraceOffSwitchesWin(t *testing.T) {
	cases := []struct {
		name, sdkDisabled, tracesExporter   string
		wantCloud, wantOTLP, wantOTLPTraces bool
	}{
		{"nothing set", "", "", true, true, true},
		{"sdk disabled", "true", "", false, false, false},
		{"sdk disabled upper", "TRUE", "", false, false, false},
		{"sdk disabled false", "false", "", true, true, true},
		{"traces none", "", "none", false, true, false},
		{"traces otlp", "", "otlp", true, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OTLP_GOOGLE_CLOUD_PROJECT", "p")
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4318")
			t.Setenv("OTEL_SDK_DISABLED", tc.sdkDisabled)
			t.Setenv("OTEL_TRACES_EXPORTER", tc.tracesExporter)
			if got := IsGoogleCloudEnabled(); got != tc.wantCloud {
				t.Errorf("IsGoogleCloudEnabled() = %v, want %v", got, tc.wantCloud)
			}
			if got := IsEnabled(); got != tc.wantOTLP {
				t.Errorf("IsEnabled() = %v, want %v", got, tc.wantOTLP)
			}
			if got := OTLPTracesEnabled(); got != tc.wantOTLPTraces {
				t.Errorf("OTLPTracesEnabled() = %v, want %v", got, tc.wantOTLPTraces)
			}
		})
	}
}

func TestIsDualExportEnabled(t *testing.T) {
	t.Setenv("OTEL_SDK_DISABLED", "")
	t.Setenv("OTEL_TRACES_EXPORTER", "")
	t.Setenv("OTLP_GOOGLE_CLOUD_PROJECT", "")
	t.Setenv("GOOGLE_CLOUD_PROJECT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	if IsDualExportEnabled() {
		t.Fatal("dual export reported with nothing configured")
	}
	t.Setenv("OTLP_GOOGLE_CLOUD_PROJECT", "p")
	if IsDualExportEnabled() {
		t.Fatal("dual export reported with only Cloud Trace configured")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4318")
	if !IsDualExportEnabled() {
		t.Fatal("dual export not reported with both configured")
	}
}
