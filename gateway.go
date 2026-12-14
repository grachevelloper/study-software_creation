package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const maxMarkdown = 1024 * 1024
const maxBodyBytes = 7 * maxMarkdown // JSON may escape each Unicode byte.
type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string           { return e.message }
func fail(status int, message string) error { return &apiError{status, message} }

type endpoint func(http.ResponseWriter, *http.Request) error
type contextKey string

const userKey contextKey = "userId"

func (a *App) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /health/live", a.wrap(a.healthLive))
	m.HandleFunc("GET /health/ready", a.wrap(a.healthReady))
	m.HandleFunc("GET /healthz", a.wrap(a.healthReady))
	m.HandleFunc("GET /metrics", a.wrap(a.metrics))
	for _, prefix := range []string{"/api", "/api/v1"} {
		m.HandleFunc("GET "+prefix+"/insights/me", a.wrap(a.insightsEndpoint))
		m.HandleFunc("PATCH "+prefix+"/insights/consent", a.wrap(a.insightsEndpoint))
		m.HandleFunc("POST "+prefix+"/insights/events", a.wrap(a.recordEvent))
		m.HandleFunc("POST "+prefix+"/feedback", a.wrap(a.feedbackEndpoint))
		m.HandleFunc("PATCH "+prefix+"/feedback/{feedback}", a.wrap(a.feedbackEndpoint))
		m.HandleFunc("POST "+prefix+"/auth/register", a.wrap(a.register))
		m.HandleFunc("POST "+prefix+"/auth/login", a.wrap(a.login))
		m.HandleFunc("POST "+prefix+"/auth/refresh", a.wrap(a.refresh))
		m.HandleFunc("POST "+prefix+"/auth/logout", a.wrap(a.logout))
		for _, method := range []string{"GET", "PATCH", "DELETE"} {
			m.HandleFunc(method+" "+prefix+"/users/me", a.wrap(a.profile))
		}
		m.HandleFunc("GET "+prefix+"/notes", a.wrap(a.listNotes))
		m.HandleFunc("POST "+prefix+"/notes", a.wrap(a.createNote))
		for _, method := range []string{"GET", "PUT", "PATCH", "DELETE"} {
			m.HandleFunc(method+" "+prefix+"/notes/{id}", a.wrap(a.noteEndpoint))
		}
		m.HandleFunc("GET "+prefix+"/notes/{id}/versions", a.wrap(a.versions))
		m.HandleFunc("POST "+prefix+"/notes/{id}/versions/{version}/restore", a.wrap(a.restore))
		m.HandleFunc("GET "+prefix+"/notes/{id}/editors", a.wrap(a.editors))
		m.HandleFunc("POST "+prefix+"/notes/{id}/editors", a.wrap(a.editors))
		m.HandleFunc("DELETE "+prefix+"/notes/{id}/editors/{user}", a.wrap(a.editors))
		m.HandleFunc("GET "+prefix+"/notes/{id}/tokens", a.wrap(a.shareTokens))
		m.HandleFunc("POST "+prefix+"/notes/{id}/tokens", a.wrap(a.shareTokens))
		m.HandleFunc("DELETE "+prefix+"/notes/{id}/tokens/{tokenId}", a.wrap(a.shareTokens))
	}
	m.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 404, map[string]string{"error": "Маршрут не найден"})
	})
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" {
			http.NotFound(w, r)
			return
		}
		a.serveFrontend(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Dispatch this legacy path before ServeMux: its literal 'shared' segment
		// otherwise conflicts with /notes/{id}/versions in Go's route ordering.
		for _, prefix := range []string{"/api/notes/shared/", "/api/v1/notes/shared/"} {
			if strings.HasPrefix(r.URL.Path, prefix) {
				token := strings.TrimPrefix(r.URL.Path, prefix)
				if token == "" || strings.Contains(token, "/") {
					http.NotFound(w, r)
					return
				}
				if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodPut && r.Method != http.MethodPatch {
					w.Header().Set("Allow", "GET, HEAD, PUT, PATCH")
					w.WriteHeader(405)
					return
				}
				r.SetPathValue("token", token)
				r.Pattern = r.Method + " " + prefix + "{token}"
				a.wrap(a.sharedNote)(w, r)
				return
			}
		}
		m.ServeHTTP(w, r)
	})
}

func (a *App) serveFrontend(w http.ResponseWriter, r *http.Request) {
	root := envString("FRONTEND_DIR", "frontend/dist")
	path := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(filepath.Clean("/"+r.URL.Path), string(filepath.Separator))))
	if stat, err := os.Stat(path); err == nil && !stat.IsDir() {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeFile(w, r, path)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/assets/") {
		http.NotFound(w, r)
		return
	}
	index := filepath.Join(root, "index.html")
	if _, err := os.Stat(index); err != nil {
		http.Error(w, "Build frontend: cd frontend && npm ci && npm run build", http.StatusServiceUnavailable)
		return
	}
	http.ServeFile(w, r, index)
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (w *recorder) WriteHeader(status int) { w.status = status; w.ResponseWriter.WriteHeader(status) }
func (w *recorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(b)
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	a.requests.Add(1)
	id := randomID()
	if a.cfg.TrustProxy {
		if candidate := r.Header.Get("X-Request-ID"); len(candidate) == 32 {
			if _, err := hex.DecodeString(candidate); err == nil {
				id = candidate
			}
		}
	}
	w.Header().Set("X-Request-ID", id)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' https:; style-src 'self'; script-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("Cache-Control", "no-store")
	wr := &recorder{ResponseWriter: w}
	defer func() {
		if a.latency != nil {
			a.latency.WithLabelValues(r.Method, r.Pattern, strconv.Itoa(wr.status)).Observe(time.Since(start).Seconds())
		}
		if wr.status >= 400 {
			a.errors.Add(1)
		}
		// Patterns never contain a share token, credentials or note contents.
		slog.Info("http", "requestId", id, "method", r.Method, "route", r.Pattern, "status", wr.status, "durationMs", time.Since(start).Milliseconds(), "userId", r.Context().Value(userKey))
	}()
	if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" {
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host || (u.Scheme != "http" && u.Scheme != "https") {
				writeJSON(wr, 403, map[string]string{"error": "Недопустимый источник запроса"})
				return
			}
		}
		if a.rateLimited(r) {
			wr.Header().Set("Retry-After", "60")
			writeJSON(wr, 429, map[string]string{"error": "Слишком много запросов. Повторите через минуту"})
			return
		}
	}
	r.Body = http.MaxBytesReader(wr, r.Body, maxBodyBytes)
	a.handler.ServeHTTP(wr, r)
}

func (a *App) rateLimited(r *http.Request) bool {
	if a.cfg.RateLimit <= 0 {
		return false
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if a.cfg.TrustProxy {
		if ip := r.Header.Get("X-Real-IP"); net.ParseIP(ip) != nil {
			host = ip
		}
	}
	category := "write"
	if strings.Contains(r.URL.Path, "/insights/events") {
		category = "analytics"
	}
	if strings.Contains(r.URL.Path, "/auth/") {
		category = "auth"
	}
	key := host + ":" + category
	a.limiterMu.Lock()
	defer a.limiterMu.Unlock()
	now := time.Now()
	for k, v := range a.limits {
		if now.After(v.until) {
			delete(a.limits, k)
		}
	}
	b := a.limits[key]
	if b.until.IsZero() {
		b.until = now.Add(time.Minute)
	}
	b.count++
	a.limits[key] = b
	limit := a.cfg.RateLimit
	if category == "auth" {
		limit = max(10, limit)
	}
	return b.count > limit
}

func (a *App) wrap(fn endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			var ae *apiError
			var pg *pgconn.PgError
			status, message := 503, "Сервис временно недоступен. Повторите запрос"
			if errors.As(err, &ae) {
				status, message = ae.status, ae.message
			} else if errors.As(err, &pg) && pg.Code == "23505" {
				status, message = 409, "Объект уже существует"
			} else {
				slog.Error("request failed", "requestId", w.Header().Get("X-Request-ID"), "errorType", fmt.Sprintf("%T", err))
			}
			writeJSON(w, status, map[string]any{"error": message, "status": status, "requestId": w.Header().Get("X-Request-ID")})
		}
	}
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if value != nil {
		_ = json.NewEncoder(w).Encode(value)
	}
}
func readJSON(r *http.Request, value any) error {
	data, err := io.ReadAll(r.Body)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return fail(413, "Превышен размер запроса")
	}
	if err != nil {
		return fail(400, "Не удалось прочитать запрос")
	}
	trimmed := strings.TrimSpace(string(data))
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return fail(400, "Ожидался JSON-объект")
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err = dec.Decode(value); err != nil {
		return fail(400, "Некорректный JSON или неизвестные поля")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return fail(400, "Ожидался один JSON-объект")
	}
	return nil
}
func randomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
func (a *App) healthLive(w http.ResponseWriter, _ *http.Request) error {
	writeJSON(w, 200, map[string]string{"status": "ok"})
	return nil
}
func (a *App) healthReady(w http.ResponseWriter, r *http.Request) error {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.db.PingContext(ctx); err != nil {
		return fail(503, "База данных недоступна")
	}
	return a.healthLive(w, r)
}
func (a *App) metrics(w http.ResponseWriter, r *http.Request) error {
	promhttp.HandlerFor(a.registry, promhttp.HandlerOpts{}).ServeHTTP(w, r)
	return nil
}
