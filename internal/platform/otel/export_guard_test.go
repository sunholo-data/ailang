package otelplatform

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type failingExporter struct {
	err   error
	calls atomic.Int32
}

func (e *failingExporter) ExportSpans(context.Context, []sdktrace.ReadOnlySpan) error {
	e.calls.Add(1)
	return e.err
}
func (*failingExporter) Shutdown(context.Context) error { return nil }

// The cloudtrace exporter wraps the RPC error ("failed to export to Google
// Cloud Trace: %w") and joins per-project errors; the code must survive both.
func wrappedRPCError(code codes.Code) error {
	return errors.Join(fmt.Errorf("failed to export to Google Cloud Trace: %w",
		status.Error(code, "Permission 'cloudtrace.traces.patch' denied on resource")))
}

func TestGuardPermanentFailureLogsOnceAndStopsExporting(t *testing.T) {
	for _, code := range []codes.Code{codes.PermissionDenied, codes.Unauthenticated, codes.NotFound} {
		t.Run(code.String(), func(t *testing.T) {
			inner := &failingExporter{err: wrappedRPCError(code)}
			g := newPermanentFailureGuard(inner, "proj")
			var lines []string
			g.logf = func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) }
			for i := 0; i < 5; i++ {
				if err := g.ExportSpans(context.Background(), nil); err != nil {
					t.Fatalf("batch %d: permanent failure returned %v, want nil (the batch processor would log it)", i, err)
				}
			}
			if inner.calls.Load() != 1 {
				t.Fatalf("exporter called %d times, want 1 (no RPC after a permanent failure)", inner.calls.Load())
			}
			if len(lines) != 1 || !strings.Contains(lines[0], `"proj"`) || !strings.Contains(lines[0], code.String()) {
				t.Fatalf("want one log line naming project and code, got %q", lines)
			}
		})
	}
}

func TestGuardTransientFailurePassesThroughAndKeepsExporting(t *testing.T) {
	inner := &failingExporter{err: wrappedRPCError(codes.Unavailable)}
	g := newPermanentFailureGuard(inner, "proj")
	g.logf = func(string, ...any) { t.Fatal("transient failure must not use the once-only log") }
	for i := 0; i < 3; i++ {
		err := g.ExportSpans(context.Background(), nil)
		if err == nil || status.Code(err) != codes.Unavailable {
			t.Fatalf("batch %d: got %v, want the Unavailable error returned", i, err)
		}
	}
	if inner.calls.Load() != 3 {
		t.Fatalf("exporter called %d times, want 3", inner.calls.Load())
	}
	inner.err = errors.New("plain non-gRPC failure")
	if err := g.ExportSpans(context.Background(), nil); err == nil {
		t.Fatal("non-gRPC error swallowed; only known-permanent codes may be")
	}
}

// Wired through initTelemetry, the registered Cloud Trace exporter is guarded:
// a PermissionDenied batch reaches no otel error handler (that handler is what
// printed the flood) and the exporter is called once.
func TestInitializationWrapsCloudExporterInGuard(t *testing.T) {
	isolateExporters(t)
	prev := otel.GetErrorHandler()
	t.Cleanup(func() { otel.SetErrorHandler(prev) })
	var handled atomic.Int32
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(error) { handled.Add(1) }))

	inner := &failingExporter{err: wrappedRPCError(codes.PermissionDenied)}
	shutdown, status, err := initTelemetry(context.Background(), "guard-test", initConfig{
		cloudProject: "fixture-project", cloudTimeout: time.Second,
		newCloudExporter: func(string) (sdktrace.SpanExporter, error) { return inner, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if status.CloudTrace != ExporterRegistered {
		t.Fatalf("status %+v", status)
	}
	_, span := otel.Tracer("guard-test").Start(context.Background(), "work")
	span.End()
	_ = shutdown(context.Background()) // flushes the batch through the exporter
	if inner.calls.Load() != 1 {
		t.Fatalf("exporter called %d times, want 1", inner.calls.Load())
	}
	if handled.Load() != 0 {
		t.Fatalf("permanent export failure reached the otel error handler %d time(s); the guard must absorb it", handled.Load())
	}
}

// OTEL_TRACES_EXPORTER=none keeps OTLP metrics and registers no trace exporter.
func TestInitializationNoOTLPTracesKeepsMetrics(t *testing.T) {
	isolateExporters(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("OTEL_TRACES_EXPORTER", "none")
	shutdown, status, err := InitWithStatus(context.Background(), "no-traces-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = shutdown(context.Background()) }()
	if status.OTLPTraces != ExporterDisabled || status.OTLPMetrics != ExporterRegistered || status.CloudTrace != ExporterDisabled {
		t.Fatalf("want traces disabled, metrics registered: %+v", status)
	}
}

// GOOGLE_CLOUD_PROJECT alone registers nothing; OTEL_SDK_DISABLED beats an explicit project.
func TestInitializationEnablementContract(t *testing.T) {
	isolateExporters(t)
	t.Setenv("GOOGLE_CLOUD_PROJECT", "general-identity")
	_, status, err := InitWithStatus(context.Background(), "contract-test")
	if err != nil {
		t.Fatal(err)
	}
	if status.CloudTrace != ExporterDisabled {
		t.Fatalf("GOOGLE_CLOUD_PROJECT alone enabled Cloud Trace: %+v", status)
	}
	t.Setenv("OTLP_GOOGLE_CLOUD_PROJECT", "trace-project")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("OTEL_SDK_DISABLED", "true")
	_, status, err = InitWithStatus(context.Background(), "contract-test")
	if err != nil {
		t.Fatal(err)
	}
	if status.CloudTrace != ExporterDisabled || status.OTLPTraces != ExporterDisabled || status.OTLPMetrics != ExporterDisabled {
		t.Fatalf("OTEL_SDK_DISABLED=true did not win: %+v", status)
	}
}
