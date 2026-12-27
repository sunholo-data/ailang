package testutil

import (
	"slices"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/telemetry"
)

func TestClearTelemetryEnv(t *testing.T) {
	want := []string{config.EnvTraceProject, config.EnvOTLPEndpoint, config.EnvOTLPTracesEndpoint, config.EnvOTLPMetricsEndpoint}
	if !slices.Equal(telemetryEnv, want) {
		t.Fatalf("telemetryEnv = %v, config has %v", telemetryEnv, want)
	}
	for _, name := range telemetryEnv {
		t.Setenv(name, "http://127.0.0.1:1")
	}
	if !telemetry.IsEnabled() || telemetry.GoogleCloudProject() == "" {
		t.Fatal("control: these settings do not turn export on")
	}
	ClearTelemetryEnv()
	if telemetry.IsEnabled() || telemetry.GoogleCloudProject() != "" {
		t.Error("export is still on")
	}
}
