package app

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mulyo-go/framework/config"
	"github.com/mulyo-go/framework/health"
	"github.com/mulyo-go/framework/logger"
	"github.com/mulyo-go/framework/middleware"
)

// App is the central Application Kernel managing router, DI services, and lifecycle.
type App struct {
	Router        *gin.Engine
	mu            sync.RWMutex
	services      map[string]interface{}
	shutdownHooks []func(context.Context) error
	rateLimiter   *middleware.RateLimiter
}

// New initializes configuration, logger, and a Gin Engine wrapped in an App kernel.
func New() *App {
	config.Load()

	logger.SetDir("storage/logs")
	if strings.EqualFold(config.Env("LOG_FORMAT", "text"), "json") {
		logger.SetFormat(logger.FormatJSON)
	}
	if config.Env("DEBUG", "false") == "true" {
		logger.SetLevel(logger.LevelDebug)
		gin.SetMode(gin.DebugMode)
	} else {
		logger.SetLevel(logger.LevelInfo)
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.RedirectTrailingSlash = false

	return &App{
		Router:   r,
		services: make(map[string]interface{}),
	}
}

// UseDefaultMiddleware attaches the standard Mulyo Go middleware stack.
func (a *App) UseDefaultMiddleware() *App {
	a.rateLimiter = middleware.NewRateLimiter(300, time.Minute)
	a.Router.Use(middleware.MaintenanceMode())
	a.Router.Use(middleware.SkipStaticMiddleware())
	a.Router.Use(middleware.RequestID())
	a.Router.Use(middleware.CORS())
	a.Router.Use(middleware.SecurityHeaders())
	a.Router.Use(middleware.CSRF())
	a.Router.Use(a.rateLimiter.Middleware())
	a.Router.Use(logger.RequestMiddleware())
	a.Router.Use(middleware.Recovery())
	return a
}

// RegisterHealth mounts /health/live and /health/ready endpoints.
func (a *App) RegisterHealth() *App {
	health.Register(a.Router)
	return a
}

// Bind registers a named service instance in the application container.
func (a *App) Bind(name string, instance interface{}) {
	a.mu.Lock()
	a.services[name] = instance
	a.mu.Unlock()
}

// Make retrieves a named service instance from the application container.
func (a *App) Make(name string) (interface{}, bool) {
	a.mu.RLock()
	v, ok := a.services[name]
	a.mu.RUnlock()
	return v, ok
}

// OnShutdown registers a hook executed during graceful Shutdown.
func (a *App) OnShutdown(fn func(context.Context) error) {
	if fn == nil {
		return
	}
	a.mu.Lock()
	a.shutdownHooks = append(a.shutdownHooks, fn)
	a.mu.Unlock()
}

// ServeHTTP implements http.Handler so *App can be used directly with httptest or http.Server.
func (a *App) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	a.Router.ServeHTTP(w, req)
}

// Serve starts the HTTP server and blocks until SIGINT/SIGTERM, then runs Shutdown.
func (a *App) Serve(addrOpt ...string) error {
	addr := ""
	if len(addrOpt) > 0 {
		addr = strings.TrimSpace(addrOpt[0])
	}
	if addr == "" {
		addr = config.AppPort()
	}
	if addr == "" {
		addr = "8080"
	}
	if !strings.HasPrefix(addr, ":") && !strings.Contains(addr, ":") {
		addr = ":" + addr
	}

	srv := &http.Server{Addr: addr, Handler: a.Router}
	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		_ = a.Shutdown(context.Background())
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	return a.Shutdown(shutdownCtx)
}

// Shutdown runs all registered shutdown hooks and closes framework resources cleanly.
func (a *App) Shutdown(ctx context.Context) error {
	a.mu.RLock()
	hooks := append([]func(context.Context) error(nil), a.shutdownHooks...)
	a.mu.RUnlock()

	var firstErr error
	for _, fn := range hooks {
		if err := fn(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	if a.rateLimiter != nil {
		a.rateLimiter.Close()
	}
	if mc, ok := config.Cache.(*config.MemoryCache); ok && mc != nil {
		mc.Close()
	}
	if sc, ok := config.SessionCache.(*config.MemoryCache); ok && sc != nil {
		sc.Close()
	}
	if config.RedisClient != nil {
		_ = config.RedisClient.Close()
	}
	if config.RedisSessionClient != nil {
		_ = config.RedisSessionClient.Close()
	}
	if config.RedisSecClient != nil {
		_ = config.RedisSecClient.Close()
	}
	if config.RedisCSRFClient != nil {
		_ = config.RedisCSRFClient.Close()
	}
	for _, db := range config.GetAllDBs() {
		if db != nil {
			if sqlDB, err := db.DB(); err == nil {
				_ = sqlDB.Close()
			}
		}
	}
	logger.Close()
	return firstErr
}
