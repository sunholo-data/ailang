package otelplatform

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// permanentFailureGuard wraps the Cloud Trace exporter so a failure that no
// retry can fix is reported ONCE and then switches export off for the rest of
// the process.
//
// Without it, an identity lacking cloudtrace.traces.patch fails every batch
// (every 5s) for the life of the process, and each failure is logged twice:
// once by the exporter's own error handler, once by the batch span processor.
// Measured 2026-11-30 on a launchd eparse sync: ~37,000 PermissionDenied lines
// (~10 MB/day) that buried a real parse failure for ~38 hours.
//
// The exporter is built with a discarding error handler (see cloudExporter),
// so this guard is the single place a Cloud Trace export error is reported:
// transient errors go back to the batch processor (logged once per batch, as
// before), permanent ones are logged here once and swallowed.
type permanentFailureGuard struct {
	sdktrace.SpanExporter
	project  string
	disabled atomic.Bool
	once     sync.Once
	logf     func(format string, args ...any)
}

func newPermanentFailureGuard(e sdktrace.SpanExporter, project string) *permanentFailureGuard {
	return &permanentFailureGuard{SpanExporter: e, project: project, logf: log.Printf}
}

// ExportSpans forwards to the wrapped exporter until a permanent failure, then
// drops every later batch without a network call.
func (g *permanentFailureGuard) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	if g.disabled.Load() {
		return nil
	}
	err := g.SpanExporter.ExportSpans(ctx, spans)
	if err == nil {
		return nil
	}
	if !isPermanentExportError(err) {
		return fmt.Errorf("export to Google Cloud Trace (project %s): %w", g.project, err)
	}
	g.disabled.Store(true)
	g.once.Do(func() {
		st := rpcStatus(err)
		g.logf("Telemetry: Cloud Trace export to project %q refused (%s: %s); export disabled for this process. "+
			"Unset OTLP_GOOGLE_CLOUD_PROJECT, or set OTEL_TRACES_EXPORTER=none, where tracing is not wanted.",
			g.project, st.Code(), st.Message())
	})
	return nil
}

// rpcStatus finds the gRPC status inside the exporter's wrapped, joined error,
// so the log line carries the server's message rather than every wrapper.
func rpcStatus(err error) *status.Status {
	var se interface{ GRPCStatus() *status.Status }
	if errors.As(err, &se) {
		return se.GRPCStatus()
	}
	return status.Convert(err)
}

// isPermanentExportError reports whether retrying the export cannot succeed
// without an operator changing IAM, credentials or the project id.
func isPermanentExportError(err error) bool {
	switch status.Code(err) {
	case codes.PermissionDenied, codes.Unauthenticated, codes.NotFound:
		return true
	default:
		return false
	}
}
