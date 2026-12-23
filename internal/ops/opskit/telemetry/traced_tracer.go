package telemetry

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

// Tracer returns a tracer from the process-global OTel API provider
// (otel.GetTracerProvider().Tracer(name)). With nothing registered that is the
// API's built-in no-op; once opskit/otel installs the SDK provider, spans from
// the same call export.
func Tracer(name string) trace.Tracer {
	return otel.GetTracerProvider().Tracer(name)
}

// StartSpan creates an OTel span on tracer. Pure OTel wrapper with zero
// internal/effects dependencies (M-PLATFORM-SPLIT Stage 3A).
func StartSpan(ctx context.Context, tracer trace.Tracer, spanName string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	return tracer.Start(ctx, spanName, opts...)
}
