package main

import (
	"context"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"time"
)

func (a *App) initMetrics() {
	a.registry = prometheus.NewRegistry()
	a.latency = prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "markdown_notes_request_duration_seconds", Help: "HTTP latency by bounded route and status", Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5}}, []string{"method", "route", "status"})
	a.registry.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}), a.latency)
	a.registry.MustRegister(prometheus.NewCounterFunc(prometheus.CounterOpts{Name: "markdown_notes_http_requests_total", Help: "All HTTP requests"}, func() float64 { return float64(a.requests.Load()) }))
	a.registry.MustRegister(prometheus.NewCounterFunc(prometheus.CounterOpts{Name: "markdown_notes_http_errors_total", Help: "HTTP errors"}, func() float64 { return float64(a.errors.Load()) }))
	a.registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "markdown_notes_db_open_connections", Help: "PostgreSQL pool open connections"}, func() float64 { return float64(a.db.Stats().OpenConnections) }))
	a.registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "markdown_notes_db_in_use_connections", Help: "PostgreSQL pool busy connections"}, func() float64 { return float64(a.db.Stats().InUse) }))
	a.registry.MustRegister(prometheus.NewCounterFunc(prometheus.CounterOpts{Name: "markdown_notes_db_wait_total", Help: "PostgreSQL pool waits"}, func() float64 { return float64(a.db.Stats().WaitCount) }))
	a.registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "markdown_notes_database_up", Help: "PostgreSQL connectivity"}, func() float64 {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if a.db.PingContext(ctx) == nil {
			return 1
		}
		return 0
	}))
}
