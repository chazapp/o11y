package observability

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
)

type ObservabilityMiddlewareOptions struct {
	ServiceName  string
	LogFormat    string
	OTelExporter bool
}

type OMFuncOption func(*ObservabilityMiddlewareOptions)

func WithServiceName(s string) OMFuncOption {
	return func(c *ObservabilityMiddlewareOptions) {
		c.ServiceName = s
	}
}

func WithLogFormat(s string) OMFuncOption {
	return func(c *ObservabilityMiddlewareOptions) {
		c.LogFormat = s
	}
}

func WithOTelExporter(b bool) OMFuncOption {
	return func(c *ObservabilityMiddlewareOptions) {
		c.OTelExporter = b
	}
}

func NewObservabilityMiddleware(ctx context.Context, opts ...OMFuncOption) (func(*gin.Context), func(context.Context) error, error) {
	cfg := ObservabilityMiddlewareOptions{
		LogFormat:    "logfmt",
		OTelExporter: false,
	}

	for _, opt := range opts {
		opt(&cfg)
	}

	if cfg.ServiceName == "" {
		return nil, nil, fmt.Errorf("service name is mandatory")
	}

	shutdown, err := setupOTelSDK(ctx)
	if err != nil {
		return nil, nil, errors.Join(shutdown(ctx))
	}
	tracer := otel.Tracer("github.com/chazapp/o11y/libs/observability/")

	middleware := func(c *gin.Context) {
		startTime := time.Now()
		_, span := tracer.Start(c.Request.Context(), fmt.Sprintf("%s %s", c.Request.Method, c.FullPath()))

		c.Next()
		span.End()
		_ = time.Since(startTime) // Do something with Prometheus here

	}

	return middleware, shutdown, nil
}
