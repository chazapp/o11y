package observability

import (
	"context"
	"fmt"
	"net/http"
	"net/http/pprof"
	"slices"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
	"go.opentelemetry.io/otel/trace"
)

type ObservabilityMiddlewareOptions struct {
	LogFormat string
	SkipPaths []string
	OpsPort   int
}

type OMFuncOption func(*ObservabilityMiddlewareOptions)

func WithLogFormat(s string) OMFuncOption {
	return func(c *ObservabilityMiddlewareOptions) {
		c.LogFormat = s
	}
}

func WithOpsPort(p int) OMFuncOption {
	return func(c *ObservabilityMiddlewareOptions) {
		c.OpsPort = p
	}
}

func WithSkipPaths(ss []string) OMFuncOption {
	return func(c *ObservabilityMiddlewareOptions) {
		c.SkipPaths = ss
	}
}

func runOpsHTTPServer(port int, reg *prometheus.Registry) func(context.Context) error {
	opsEngine := gin.New()
	opsEngine.GET("/metrics", gin.WrapH(promhttp.HandlerFor(reg, promhttp.HandlerOpts{
		EnableOpenMetrics: true,
	})))
	opsEngine.GET("/debug/pprof", gin.WrapF(pprof.Index))
	opsEngine.GET("/debug/pprof/cmdline", gin.WrapF(pprof.Index))
	opsEngine.GET("/debug/pprof/profile", gin.WrapF(pprof.Profile))
	opsEngine.GET("/debug/pprof/symbol", gin.WrapF(pprof.Symbol))
	opsEngine.GET("/debug/pprof/trace", gin.WrapF(pprof.Trace))

	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: opsEngine.Handler(),
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Msgf("ops serverlisten: %s\n", err)
		}

	}()
	return srv.Shutdown
}

func NewObservabilityMiddleware(ctx context.Context, opts ...OMFuncOption) (func(*gin.Context), []func(context.Context) error, error) {
	cfg := ObservabilityMiddlewareOptions{
		LogFormat: "logfmt",
		OpsPort:   4444,
	}

	for _, opt := range opts {
		opt(&cfg)
	}

	logger, err := setupLogger(cfg.LogFormat)
	if err != nil {
		return nil, nil, err
	}

	shutdownFuncs := []func(context.Context) error{}
	shutdownTraceProvider, err := setupOTelSDK(ctx)
	shutdownFuncs = append(shutdownFuncs, shutdownTraceProvider)
	if err != nil {
		return nil, shutdownFuncs, err
	}
	m, reg := setupPrometheusMetrics()
	shutdownOpsServer := runOpsHTTPServer(cfg.OpsPort, reg)
	shutdownFuncs = append(shutdownFuncs, shutdownOpsServer)

	tracer := otel.Tracer("github.com/chazapp/o11y/libs/observability/")
	middleware := func(c *gin.Context) {
		var event *zerolog.Event
		startTime := time.Now()
		path := c.FullPath()
		if path == "" {
			path = "unmatched"
		}
		if slices.Contains(cfg.SkipPaths, path) {
			c.Next()
			return
		}
		ctx := otel.GetTextMapPropagator().Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))
		ctx, span := tracer.Start(
			ctx, fmt.Sprintf("%s %s", c.Request.Method, path),
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(
				semconv.HTTPRequestMethodKey.String(c.Request.Method),
				semconv.HTTPRoute(path),
			))
		defer span.End()
		c.Request = c.Request.WithContext(ctx)

		c.Next()

		status := c.Writer.Status()
		bodyBytes := max(c.Writer.Size(), 0)
		span.SetAttributes(semconv.HTTPResponseStatusCode(status))
		span.SetAttributes(semconv.HTTPResponseBodySize(bodyBytes))
		span.SetAttributes(semconv.HTTPRoute(path))
		switch {
		case status >= 500:
			event = logger.Error()
			for _, err := range c.Errors {
				span.RecordError(err.Err)
			}
			event = event.Strs("errors", c.Errors.Errors())
			span.SetStatus(codes.Error, http.StatusText(status))
		case status >= 400:
			event = logger.Warn()
			if status == 404 {
				event.Str("route", c.Request.URL.Path)
				span.SetAttributes(semconv.URLPath(c.Request.URL.Path))
			}
		default:
			event = logger.Info()
		}

		elapsed := time.Since(startTime)
		event.
			Str("method", c.Request.Method).Str("path", path).Int("status", status).
			Dur("duration", elapsed).Int("body_bytes", bodyBytes).Str("client_ip", c.ClientIP()).Str("user_agent", c.Request.UserAgent()).
			Str("trace_id", span.SpanContext().TraceID().String()).Str("span_id", span.SpanContext().SpanID().String()).
			Msg("http_request")
		exemplars := prometheus.Labels{"span_id": span.SpanContext().SpanID().String(), "trace_id": span.SpanContext().TraceID().String()}
		m.httpRequestsTotal.With(prometheus.Labels{"method": c.Request.Method, "path": path, "status": strconv.Itoa(status)}).(prometheus.ExemplarAdder).AddWithExemplar(1, exemplars)
		m.httpRequestDuration.With(prometheus.Labels{"method": c.Request.Method, "path": path}).(prometheus.ExemplarObserver).ObserveWithExemplar(elapsed.Seconds(), exemplars)
	}

	return middleware, shutdownFuncs, nil
}
