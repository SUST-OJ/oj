package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/trace"
)

// TelemetryLogHandler bridges slog, OTLP log pipeline, stdout, and records active trace span events.
type TelemetryLogHandler struct {
	consoleHandler slog.Handler
	otlpHandler    slog.Handler
}

func NewTelemetryLogHandler(console slog.Handler, otlp slog.Handler) *TelemetryLogHandler {
	return &TelemetryLogHandler{
		consoleHandler: console,
		otlpHandler:    otlp,
	}
}

func (h *TelemetryLogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.consoleHandler.Enabled(ctx, level)
}

func (h *TelemetryLogHandler) Handle(ctx context.Context, r slog.Record) error {
	// 1. Log to console stdout/stderr
	_ = h.consoleHandler.Handle(ctx, r)

	// 2. Forward to OpenTelemetry log exporter
	if h.otlpHandler != nil {
		_ = h.otlpHandler.Handle(ctx, r)
	}

	// 3. Attach log message to active OpenTelemetry span
	span := trace.SpanFromContext(ctx)
	
	if r.Level >= slog.LevelError {
		var endSpan func()
		// If there's no active span (e.g. background worker), create one to capture the error for Sentry
		if !span.IsRecording() {
			tracer := otel.Tracer("slog-error-interceptor")
			_, span = tracer.Start(ctx, r.Message)
			endSpan = func() { span.End() }
		} else {
			endSpan = func() {}
		}

		var err error
		var attrs []attribute.KeyValue
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == "error" {
				if e, ok := a.Value.Any().(error); ok {
					err = e
				} else {
					err = fmt.Errorf("%v", a.Value.Any())
				}
			} else {
				attrs = append(attrs, attribute.String(a.Key, fmt.Sprintf("%v", a.Value.Any())))
			}
			return true
		})
		
		if err == nil {
			err = fmt.Errorf(r.Message)
		}

		// RecordError automatically translates to an OTLP Exception event (which Sentry turns into an Issue)
		span.RecordError(err, trace.WithAttributes(attrs...))
		span.SetStatus(codes.Error, r.Message)
		
		endSpan()
	} else if span.IsRecording() {
		attrs := []attribute.KeyValue{
			attribute.String("log.level", r.Level.String()),
		}
		r.Attrs(func(a slog.Attr) bool {
			attrs = append(attrs, attribute.String(a.Key, fmt.Sprintf("%v", a.Value.Any())))
			return true
		})
		span.AddEvent(r.Message, trace.WithAttributes(attrs...))
	}

	return nil
}

func (h *TelemetryLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	var nextOtlp slog.Handler
	if h.otlpHandler != nil {
		nextOtlp = h.otlpHandler.WithAttrs(attrs)
	}
	return &TelemetryLogHandler{
		consoleHandler: h.consoleHandler.WithAttrs(attrs),
		otlpHandler:    nextOtlp,
	}
}

func (h *TelemetryLogHandler) WithGroup(name string) slog.Handler {
	var nextOtlp slog.Handler
	if h.otlpHandler != nil {
		nextOtlp = h.otlpHandler.WithGroup(name)
	}
	return &TelemetryLogHandler{
		consoleHandler: h.consoleHandler.WithGroup(name),
		otlpHandler:    nextOtlp,
	}
}

// SetupTelemetry initializes both OTLP Traces and OTLP Logs directly to the collector.
// It returns a single shutdown function to cleanly flush all data on exit.
func SetupTelemetry(serviceName string) (func(context.Context) error, error) {
	ctx := context.Background()
	cfg := GetConfig()

	res, err := resource.New(ctx,
		resource.WithAttributes(semconv.ServiceNameKey.String(serviceName)),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create telemetry resource: %w", err)
	}

	traceProvider, err := initTracer(ctx, cfg, res)
	if err != nil {
		return nil, err
	}
	otel.SetTracerProvider(traceProvider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	logProvider, err := initLogs(ctx, cfg, res, serviceName)
	if err != nil {
		return nil, err
	}
	global.SetLoggerProvider(logProvider)

	// Configure local console logs handler
	var consoleHandler slog.Handler
	if cfg.Environment == "development" {
		consoleHandler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		})
	} else {
		consoleHandler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		})
	}

	// Create OTLP logger handler
	otlpLogger := otelslog.NewLogger(serviceName)

	// Setup Default slog logger to route through our custom handler
	customHandler := NewTelemetryLogHandler(consoleHandler, otlpLogger.Handler())
	slog.SetDefault(slog.New(customHandler))

	// Return a unified shutdown function
	shutdown := func(ctx context.Context) error {
		var errs []error
		if err := traceProvider.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("trace shutdown failed: %w", err))
		}
		if err := logProvider.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("log shutdown failed: %w", err))
		}
		if len(errs) > 0 {
			return fmt.Errorf("telemetry shutdown errors: %v", errs)
		}
		return nil
	}

	return shutdown, nil
}

// initTracer configures the trace exporter and processor
func initTracer(ctx context.Context, cfg *Config, res *resource.Resource) (*sdktrace.TracerProvider, error) {
	exporter, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpoint(cfg.CollectorAddr),
		otlptracegrpc.WithInsecure(),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create trace exporter: %w", err)
	}

	var processor sdktrace.SpanProcessor
	var sampler sdktrace.Sampler

	if cfg.Environment == "development" {
		processor = sdktrace.NewSimpleSpanProcessor(exporter)
	} else {
		processor = sdktrace.NewBatchSpanProcessor(exporter)
	}

	// Always sample 100% of traces at the head so the collector can perform tail-based sampling
	sampler = sdktrace.AlwaysSample()

	return sdktrace.NewTracerProvider(
		sdktrace.WithSampler(sampler),
		sdktrace.WithResource(res),
		sdktrace.WithSpanProcessor(processor),
	), nil
}

// initLogs configures the log exporter and processor
func initLogs(ctx context.Context, cfg *Config, res *resource.Resource, serviceName string) (*sdklog.LoggerProvider, error) {
	exporter, err := otlploggrpc.New(ctx,
		otlploggrpc.WithEndpoint(cfg.CollectorAddr),
		otlploggrpc.WithInsecure(),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create log exporter: %w", err)
	}

	return sdklog.NewLoggerProvider(
		sdklog.WithResource(res),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter)),
	), nil
}
