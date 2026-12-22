package otelplatform

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"reflect"
	"strings"
	"time"

	cloudtrace "github.com/GoogleCloudPlatform/opentelemetry-operations-go/exporter/trace"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/api/option"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/platform/gcptls"
	"github.com/sunholo-data/ailang/internal/tlstrust"
)

// ExporterState describes registration, deliberately not remote delivery health.
type ExporterState string

const (
	ExporterDisabled   ExporterState = "disabled"
	ExporterRegistered ExporterState = "registered"
	ExporterDegraded   ExporterState = "degraded"
)

// InitializationStatus is the result of one initialization, not a process-global
// configuration guess. Warnings explain configured destinations not registered.
type InitializationStatus struct {
	CloudTrace  ExporterState `json:"cloud_trace"`
	OTLPTraces  ExporterState `json:"otlp_traces"`
	OTLPMetrics ExporterState `json:"otlp_metrics"`
	Warnings    []string      `json:"warnings,omitempty"`
}

func (s InitializationStatus) String() string {
	text := fmt.Sprintf("Cloud Trace=%s; OTLP traces=%s; OTLP metrics=%s; delivery unverified", s.CloudTrace, s.OTLPTraces, s.OTLPMetrics)
	if len(s.Warnings) > 0 {
		text += "; " + strings.Join(s.Warnings, "; ")
	}
	return text
}

type initConfig struct {
	otlp bool
	// noOTLPTraces keeps OTLP metrics but registers no OTLP trace exporter
	// (OTEL_TRACES_EXPORTER=none). Negative so the zero value is today's
	// behaviour for every caller that sets only otlp.
	noOTLPTraces     bool
	cloudProject     string
	cloudTimeout     time.Duration
	newCloudExporter func(string) (sdktrace.SpanExporter, error)
}

// initTelemetry constructs everything before installing providers globally.
// Each resource has exactly one shutdown owner, including partial failure paths.
func initTelemetry(ctx context.Context, serviceName string, cfg initConfig) (shutdown ShutdownFunc, status InitializationStatus, err error) {
	status = InitializationStatus{CloudTrace: ExporterDisabled, OTLPTraces: ExporterDisabled, OTLPMetrics: ExporterDisabled}
	if cfg.cloudProject != "" {
		status.CloudTrace = ExporterDegraded
	}
	if cfg.otlp {
		status.OTLPMetrics = ExporterDegraded
		if !cfg.noOTLPTraces {
			status.OTLPTraces = ExporterDegraded
		}
		for _, key := range []string{config.EnvOTLPEndpoint, config.EnvOTLPTracesEndpoint, config.EnvOTLPMetricsEndpoint} {
			if err := validateEndpoint(key); err != nil {
				return nil, status, err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, status, err
	}
	if !cfg.otlp && cfg.cloudProject == "" {
		return boundedShutdown(nil), status, nil
	}
	res, err := NewResource(serviceName)
	if err != nil {
		return nil, status, err
	}
	var owned []func(context.Context) error
	defer func() {
		if err != nil {
			err = errors.Join(err, boundedShutdown(owned)(context.Background()))
		}
	}()
	var exporters []sdktrace.SpanExporter
	cloudRegistered, otlpTracesBuilt := false, false
	if cfg.cloudProject != "" {
		exporter, cloudErr := cloudExporter(ctx, cfg)
		if cloudErr != nil {
			if ctx.Err() != nil || !errors.Is(cloudErr, context.DeadlineExceeded) {
				return nil, status, fmt.Errorf("initialize Cloud Trace: %w", cloudErr)
			}
			status.Warnings = append(status.Warnings, "Cloud Trace initialization timed out; exporter not registered")
		} else {
			exporter = newPermanentFailureGuard(exporter, cfg.cloudProject)
			exporters = append(exporters, exporter)
			owned = append(owned, exporter.Shutdown)
			cloudRegistered = true
		}
	}
	var metricExporter sdkmetric.Exporter
	if cfg.otlp {
		// No network preflight: SDK HTTP transport owns default ports, TLS and
		// retries. Export failure is bounded and later batches can recover.
		tlsCfg, tlsErr := tlstrust.TLSConfig(nil)
		if tlsErr != nil {
			return nil, status, tlsErr
		}
		if !cfg.noOTLPTraces {
			traceOpts := []otlptracehttp.Option{otlptracehttp.WithTimeout(3 * time.Second)}
			if tlsCfg != nil {
				traceOpts = append(traceOpts, otlptracehttp.WithTLSClientConfig(tlsCfg))
			}
			exporter, traceErr := otlptracehttp.New(ctx, traceOpts...)
			if traceErr != nil {
				return nil, status, traceErr
			}
			exporters = append(exporters, exporter)
			owned = append(owned, exporter.Shutdown)
			otlpTracesBuilt = true
		}
		metricOpts := []otlpmetrichttp.Option{otlpmetrichttp.WithTimeout(3 * time.Second)}
		if tlsCfg != nil {
			metricOpts = append(metricOpts, otlpmetrichttp.WithTLSClientConfig(tlsCfg))
		}
		metricExporter, err = otlpmetrichttp.New(ctx, metricOpts...)
		if err != nil {
			return nil, status, err
		}
		owned = append(owned, metricExporter.Shutdown)
	}
	// Parent cancellation must not publish partially initialized global state.
	if err := ctx.Err(); err != nil {
		return nil, status, err
	}
	if len(exporters) == 0 && metricExporter == nil {
		return boundedShutdown(nil), status, nil
	}
	// Providers now own exporters; do not also shut exporters down directly.
	// Reverse-order cleanup flushes traces (appended last) first within the
	// shared deadline.
	owned = nil
	if metricExporter != nil {
		meters := sdkmetric.NewMeterProvider(sdkmetric.WithResource(res), sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter, sdkmetric.WithTimeout(3*time.Second))))
		owned = append(owned, meters.Shutdown)
		otel.SetMeterProvider(meters)
		status.OTLPMetrics = ExporterRegistered
		// Report what was built, not what was asked for.
		if otlpTracesBuilt {
			status.OTLPTraces = ExporterRegistered
		}
	}
	if len(exporters) > 0 {
		opts := []sdktrace.TracerProviderOption{sdktrace.WithResource(res)}
		if cfg.cloudProject != "" {
			opts = append(opts, sdktrace.WithSampler(dropExportSelfSpans(sdktrace.AlwaysSample())))
		} else {
			opts = append(opts, sdktrace.WithSampler(dropExportSelfSpans(sdktrace.ParentBased(sdktrace.AlwaysSample()))))
		}
		for _, exporter := range exporters {
			opts = append(opts, sdktrace.WithBatcher(exporter, sdktrace.WithExportTimeout(3*time.Second)))
		}
		traces := sdktrace.NewTracerProvider(opts...)
		owned = append(owned, traces.Shutdown)
		otel.SetTracerProvider(traces)
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	}
	if cloudRegistered {
		status.CloudTrace = ExporterRegistered
	}
	return boundedShutdown(owned), status, nil
}

// cloudTraceClientOptions is the Cloud Trace client's option set, named so a
// test can pin it. WithTelemetryDisabled is load-bearing: without it the
// google-api gRPC transport installs otelgrpc's client handler and every
// BatchWriteSpans call emits a span that the next BatchWriteSpans call ships.
func cloudTraceClientOptions() []option.ClientOption {
	return []option.ClientOption{option.WithTelemetryDisabled()}
}

// Validate URLs before the SDK can log an invalid setting and use its default.
// Diagnostics intentionally name the setting, not credentials in a supplied URL.
func validateEndpoint(key string) error {
	value := config.Raw(key)
	if value == "" {
		return nil
	}
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.Fragment != "" {
		return fmt.Errorf("%s must be an absolute HTTP or HTTPS URL without a fragment", key)
	}
	return nil
}

// isNilExporter reports whether e is nil OR is a non-nil interface wrapping a
// nil pointer. The second case is the one that matters: every failing
// constructor in this package's dependency tree returns a typed nil, and
// calling a method on it segfaults rather than erroring. Callers normalise to
// an untyped nil so the ordinary `!= nil` checks downstream stay correct.
func isNilExporter(e sdktrace.SpanExporter) bool {
	if e == nil {
		return true
	}
	switch v := reflect.ValueOf(e); v.Kind() {
	case reflect.Ptr, reflect.Map, reflect.Slice, reflect.Chan, reflect.Func, reflect.Interface:
		return v.IsNil()
	default:
		return false
	}
}

func boundedShutdown(funcs []func(context.Context) error) ShutdownFunc {
	return func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var errs []error
		for i := len(funcs) - 1; i >= 0; i-- {
			errs = append(errs, funcs[i](ctx))
		}
		return errors.Join(errs...)
	}
}

// cloudExporter bounds credential discovery. Its unbuffered handoff ensures a
// result arriving after timeout/cancellation is disposed instead of leaked.
func cloudExporter(ctx context.Context, cfg initConfig) (sdktrace.SpanExporter, error) {
	if cfg.cloudTimeout == 0 {
		cfg.cloudTimeout = 3 * time.Second
	}
	if cfg.newCloudExporter == nil {
		cfg.newCloudExporter = func(project string) (sdktrace.SpanExporter, error) {
			// The exporter's own BatchWriteSpans RPC must not be traced. The
			// google-api client attaches otelgrpc.NewClientHandler() by default
			// (transport/grpc/dial.go addOpenTelemetryStatsHandler), which names a
			// span after the RPC. That span is queued, shipped by the NEXT export,
			// and produces another — a loop that runs at the batch interval
			// forever, whatever the service is doing. Measured 2026-09-22: a
			// steady 12 spans/min (the 5s default delay) into every dashboard,
			// which then discarded 173 of 174 batches as internal noise while the
			// traffic alone held a scale-to-zero Cloud Run instance up 24/7.
			//
			// Returning cloudtrace.New directly is a nil-interface trap. It is
			// declared (*Exporter, error) and returns `nil, err` on every failure
			// path, so assigning that straight into the sdktrace.SpanExporter
			// interface yields a NON-NIL interface holding a nil *Exporter.
			// `exporter != nil` then passes and (*Exporter).Shutdown dereferences
			// e.traceExporter — a segfault, not an error.
			//
			// Measured 2026-09-30: with no Application Default Credentials
			// reachable (a test's temp HOME, or an offline box), cloudtrace.New
			// fails, the dispose path below calls Shutdown on the nil pointer, and
			// the whole process dies. `ailang repl --help` exited 2 with a SIGSEGV
			// instead of printing help — three cmd/ailang tests fail that way, and
			// it would hit any command on a machine that cannot reach GCP.
			silenceCloudTraceDeprecation() // #2151: the notice polluted every eval tool result
			// Discard the exporter's own error reports: the same error is
			// returned from ExportSpans, where permanentFailureGuard reports it
			// once (permanent) or hands it to the batch processor (transient).
			// Left at the default, every failed batch was logged twice.
			traceOpts := cloudTraceClientOptions()
			tlsOpts, tlsErr := gcptls.ClientOptions()
			if tlsErr != nil {
				return nil, tlsErr
			}
			traceOpts = append(traceOpts, tlsOpts...)
			exp, cerr := cloudtrace.New(
				cloudtrace.WithProjectID(project),
				cloudtrace.WithTraceClientOptions(traceOpts),
				cloudtrace.WithErrorHandler(otel.ErrorHandlerFunc(func(error) {})),
			)
			if cerr != nil {
				return nil, cerr
			}
			if exp == nil {
				return nil, errors.New("Cloud Trace constructor returned no exporter and no error")
			}
			return exp, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.cloudTimeout)
	defer cancel()
	type result struct {
		exporter sdktrace.SpanExporter
		err      error
	}
	results := make(chan result)
	go func() {
		exporter, err := cfg.newCloudExporter(cfg.cloudProject)
		// isNilExporter, not `== nil`: newCloudExporter is an injection point and
		// a typed nil satisfies `!= nil`. See the constructor comment above.
		if isNilExporter(exporter) {
			exporter = nil
			if err == nil {
				err = errors.New("Cloud Trace constructor returned no exporter")
			}
		}
		if err == nil {
			select {
			case results <- result{exporter: exporter}:
				return
			case <-ctx.Done():
			}
		}
		if exporter != nil {
			if closeErr := boundedShutdown([]func(context.Context) error{exporter.Shutdown})(context.Background()); closeErr != nil {
				log.Printf("Telemetry: disposing unregistered Cloud Trace exporter: %v", closeErr)
			}
		}
		if err != nil {
			select {
			case results <- result{err: err}:
			case <-ctx.Done():
			}
		}
	}()
	select {
	case r := <-results:
		return r.exporter, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
