package main

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"github.com/prometheus/client_golang/prometheus"
	"log/slog"
	"markdown-notes/internal/insights"
	"net/http"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Config struct {
	DatabaseURL   string
	JWTSecret     string
	AccessTTL     time.Duration
	RefreshTTL    time.Duration
	SecureCookies bool
	TrustProxy    bool
	RateLimit     int
	AdminLogins   string
}

type bucket struct {
	count int
	until time.Time
}
type App struct {
	db        *sql.DB
	cfg       Config
	handler   http.Handler
	requests  atomic.Uint64
	errors    atomic.Uint64
	limiterMu sync.Mutex
	limits    map[string]bucket
	insights  *insights.Service
	registry  *prometheus.Registry
	latency   *prometheus.HistogramVec
}

func envString(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
func envInt(name string, fallback int) int {
	v, err := strconv.Atoi(os.Getenv(name))
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}
func defaultConfig() Config {
	return Config{DatabaseURL: os.Getenv("DATABASE_URL"), JWTSecret: os.Getenv("JWT_SECRET"),
		AccessTTL:     time.Duration(envInt("ACCESS_TTL_SECONDS", 900)) * time.Second,
		RefreshTTL:    time.Duration(envInt("REFRESH_TTL_SECONDS", 604800)) * time.Second,
		SecureCookies: os.Getenv("SECURE_COOKIES") == "true", TrustProxy: os.Getenv("TRUST_PROXY") == "true", RateLimit: envInt("RATE_LIMIT_PER_MINUTE", 120), AdminLogins: os.Getenv("ADMIN_LOGINS")}
}

func newApp(cfg Config) (*App, error) {
	if len(cfg.JWTSecret) < 32 {
		return nil, errors.New("JWT_SECRET must contain at least 32 bytes")
	}
	if cfg.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is required (PostgreSQL)")
	}
	if cfg.AccessTTL <= 0 || cfg.RefreshTTL <= 0 {
		return nil, errors.New("session TTL must be positive")
	}
	pgcfg, err := pgx.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, errors.New("invalid DATABASE_URL")
	}
	pgcfg.RuntimeParams["search_path"] = "auth,notes_data,public"
	pgcfg.RuntimeParams["timezone"] = "UTC"
	db := stdlib.OpenDB(*pgcfg)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	a := &App{db: db, cfg: cfg, limits: make(map[string]bucket)}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := a.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	a.handler = a.routes()
	a.insights = insights.New(insights.SQLRepository{DB: db})
	a.initMetrics()
	return a, nil
}
func (a *App) Close() error { return a.db.Close() }

func (a *App) migrate(ctx context.Context) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(73628410); CREATE TABLE IF NOT EXISTS public.schema_migrations(version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		var exists bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM public.schema_migrations WHERE version=$1)`, entry.Name()).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		data, err := migrations.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, string(data)); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO public.schema_migrations(version) VALUES($1)`, entry.Name()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (a *App) cleanup(ctx context.Context) error {
	// An hourly sweep after 23h keeps the physical deletion delay below 24h.
	_, err := a.db.ExecContext(ctx, `DELETE FROM notes WHERE expired_at < now() - interval '23 hours'; DELETE FROM sessions WHERE refresh_expires_at <= now(); DELETE FROM product.events WHERE created_at<now()-interval '90 days'`)
	return err
}
func (a *App) cleanupLoop(ctx context.Context) {
	timer := time.NewTicker(time.Hour)
	defer timer.Stop()
	for {
		if err := a.cleanup(ctx); err != nil && ctx.Err() == nil {
			slog.Error("cleanup failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}
