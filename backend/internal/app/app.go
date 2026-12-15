// Package app wires configuration, dependencies and the HTTP server together.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/config"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/middleware"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/modules/downloads"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/modules/installations"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/modules/models"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/modules/system"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/apierror"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/httpx"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/version"
)

// Pinger is satisfied by *pgxpool.Pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps are the external dependencies of the API. A nil field disables the
// related health check (used by unit tests).
type Deps struct {
	DB     Pinger // critical: without PostgreSQL the API cannot serve data
	Redis  Pinger // non-critical: queue/events unavailable → degraded
	Worker Pinger // non-critical, only when the worker runs in this process
	Engine Pinger // non-critical: AI features unavailable → degraded

	// EngineInfo reports the engine's devices for /system/engine (*engine.Client).
	EngineInfo system.EngineReporter
	// Resources feeds /system/resources and the SSE stream (*sysmon.Sampler).
	// Without it neither route is mounted.
	Resources system.ResourceFeed
	// Activity lists the persistent system event log for /system/activity
	// (*dbgen.Queries). Without it the route is not mounted.
	Activity system.ActivityLister
	// Events forwards bus events to the SSE stream (*events.Bus). Optional.
	Events system.EventSubscriber
	// Models reads the model catalog for /models (*dbgen.Queries). Without it
	// the routes are not mounted.
	Models models.Store
	// ModelHub compares catalog versions with the Hugging Face Hub for
	// POST /models/{key}/hub-check. Without it the route is not mounted.
	ModelHub models.HubChecker
	// Downloads manages model downloads (*download.Service). Without it the
	// /downloads routes are not mounted.
	Downloads downloads.Service
	// Installations manages model installations (*install.Service). Without
	// it the /installations routes are not mounted.
	Installations installations.Service
}

// PingFunc adapts a function to Pinger.
type PingFunc func(ctx context.Context) error

// Ping implements Pinger.
func (f PingFunc) Ping(ctx context.Context) error { return f(ctx) }

// App is the API application.
type App struct {
	cfg    config.Config
	logger *slog.Logger
	server *http.Server
	deps   Deps
	// shuttingDown is closed when graceful shutdown starts, ending SSE streams
	// (Shutdown does not cancel the contexts of long-lived requests).
	shuttingDown chan struct{}
}

// New builds the application and its HTTP handler.
func New(cfg config.Config, logger *slog.Logger, deps Deps) *App {
	var checks []system.Check
	if deps.DB != nil {
		checks = append(checks, system.Check{Name: "postgres", Critical: true, Run: deps.DB.Ping})
	}
	if deps.Redis != nil {
		checks = append(checks, system.Check{Name: "redis", Critical: false, Run: deps.Redis.Ping})
	}
	if deps.Worker != nil {
		checks = append(checks, system.Check{Name: "worker", Critical: false, Run: deps.Worker.Ping})
	}
	if deps.Engine != nil {
		checks = append(checks, system.Check{Name: "engine", Critical: false, Run: deps.Engine.Ping})
	}
	health := system.NewService(version.Version, version.Commit, time.Now(), checks...).WithLogger(logger)

	a := &App{cfg: cfg, logger: logger, deps: deps, shuttingDown: make(chan struct{})}
	a.server = &http.Server{
		Handler:           a.router(health),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
		// ReadTimeout/WriteTimeout are intentionally unset: large audio
		// uploads and long-lived SSE streams need per-route control.
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	var once sync.Once
	a.server.RegisterOnShutdown(func() { once.Do(func() { close(a.shuttingDown) }) })
	return a
}

// Handler returns the root HTTP handler (useful for tests).
func (a *App) Handler() http.Handler { return a.server.Handler }

func (a *App) router(health *system.Service) http.Handler {
	r := chi.NewRouter()
	r.Use(
		middleware.RequestID,
		middleware.AccessLog(a.logger),
		middleware.Recoverer(a.logger),
		middleware.SecurityHeaders,
		middleware.CORS(a.cfg.API.WebOrigins),
	)

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, a.logger, apierror.NotFound("İstenen kaynak bulunamadı."))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, a.logger, apierror.New(http.StatusMethodNotAllowed,
			apierror.CodeMethodNotAllowed, "Bu kaynak için HTTP metodu desteklenmiyor."))
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Route("/system", system.NewHandler(health, a.deps.Resources, a.deps.EngineInfo, a.logger).WithActivity(a.deps.Activity).Routes)
		var dl *downloads.Handler
		if a.deps.Downloads != nil {
			dl = downloads.NewHandler(a.deps.Downloads, a.logger)
			r.Route("/downloads", dl.Routes)
		}
		var ih *installations.Handler
		if a.deps.Installations != nil {
			ih = installations.NewHandler(a.deps.Installations, a.logger)
			r.Route("/installations", ih.Routes)
		}
		if a.deps.Models != nil {
			mh := models.NewHandler(a.deps.Models, a.logger).WithHubChecker(a.deps.ModelHub)
			if dl != nil {
				mh = mh.WithDownloadStart(dl.Start)
			}
			if ih != nil {
				mh = mh.WithInstallStart(ih.Start)
			}
			r.Route("/models", mh.Routes)
		}
		if a.deps.Resources != nil {
			r.Method(http.MethodGet, "/events",
				system.NewStream(a.deps.Resources, a.deps.Events, a.logger, a.shuttingDown))
		}
	})
	return r
}

// Run serves on ln until ctx is cancelled, then shuts down gracefully within
// the configured timeout.
func (a *App) Run(ctx context.Context, ln net.Listener) error {
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- a.server.Serve(ln)
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("HTTP sunucusu durdu: %w", err)
	case <-ctx.Done():
	}

	a.logger.InfoContext(ctx, "kapatma sinyali alındı, açık istekler bekleniyor",
		slog.Duration("timeout", a.cfg.API.ShutdownTimeout))

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.cfg.API.ShutdownTimeout)
	defer cancel()
	if err := a.server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("sunucu zamanında kapatılamadı: %w", err)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("HTTP sunucusu durdu: %w", err)
	}
	a.logger.InfoContext(shutdownCtx, "API kapatıldı")
	return nil
}
