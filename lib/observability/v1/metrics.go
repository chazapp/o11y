package observability

import "github.com/prometheus/client_golang/prometheus"

type Metrics struct {
	httpRequestsTotal   *prometheus.CounterVec
	httpRequestDuration *prometheus.HistogramVec
}

func setupPrometheusMetrics() (Metrics, *prometheus.Registry) {
	t := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Total number of HTTP requests by method, path and status.",
	}, []string{"method", "path", "status"})
	d := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "Duration of HTTP requests by method and path.",
		Buckets: []float64{.1, .25, 1, 2.5, 5, 10},
	}, []string{"method", "path"})

	reg := prometheus.NewRegistry()
	reg.MustRegister(t, d)
	metrics := Metrics{
		httpRequestsTotal:   t,
		httpRequestDuration: d,
	}
	return metrics, reg
}
