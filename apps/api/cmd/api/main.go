// Command api runs the dogovor.ai HTTP API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dogovor-ai/api/internal/config"
	"github.com/dogovor-ai/api/internal/db"
	"github.com/dogovor-ai/api/internal/server"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := migrate(); err != nil {
			log.Error("fatal", "err", err)
			os.Exit(1)
		}
		log.Info("migrations applied")
		return
	}
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// migrate is the one-shot server step: as the database owner (DATABASE_URL
// of that step) it applies the migrations and grants the API's role row
// access only (DB_APP_ROLE).
func migrate() error {
	cfg := config.Load()
	ctx := context.Background()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if cfg.DBAppRole == "" {
		return nil
	}
	if err := db.EnsureRole(ctx, pool, cfg.DBAppRole, os.Getenv("DB_APP_PASSWORD")); err != nil {
		return err
	}
	return db.GrantApp(ctx, pool, cfg.DBAppRole)
}

func run(log *slog.Logger) error {
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	open := db.Open
	if !cfg.DBMigrate {
		open = db.Connect
	}
	pool, err := open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	srv, err := server.New(cfg, pool, log)
	if err != nil {
		return err
	}
	go srv.RunCleanup(ctx)
	go srv.RunInactivity(ctx)
	go srv.RunTemplateRefresh(ctx)
	go srv.RunRequisitesCheck(ctx)
	mailDone := make(chan struct{})
	go func() { srv.RunMail(ctx); close(mailDone) }()
	base, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	httpSrv := newHTTPServer(cfg.Addr, srv.Router(), base)
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdown(httpSrv, srv.Stopping, cancelBase, 12*time.Second, 15*time.Second)
	}()
	log.Info("api listening", "addr", cfg.Addr, "llm", cfg.LLMProvider)
	if err := httpSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// ListenAndServe returns as soon as Shutdown starts: wait for running
	// requests, then for the emails being sent (the senders stopped taking
	// jobs at the signal; the rest stay queued in the database) before the
	// pool closes. Docker gives 40 s (stop_grace_period).
	<-shutdownDone
	select {
	case <-mailDone:
	case <-time.After(server.MailShutdownWait):
	}
	srv.Errors.Flush(5 * time.Second)
	return nil
}

// newHTTPServer limits slow headers and idle keep-alive connections only.
// No ReadTimeout: once it passes, net/http cancels the request context, and AI
// answers, contract checks and drafting run for up to a few minutes. No
// WriteTimeout for the same reason. Body sizes are limited per handler and by
// Caddy in front.
// Request contexts derive from base, so shutdown can cut them.
func newHTTPServer(addr string, h http.Handler, base context.Context) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return base },
	}
}

// shutdown stops taking requests and waits for running ones up to total.
// Shutdown itself does not cancel them: requests still running cutAfter the
// signal get their context cancelled (cancelBase), so they answer (the
// handler's 503 «Сервер перезапускается») while the database pool is open,
// rather than failing on a closed pool after the deadline. stopping marks
// the server first, so a cut request is told apart from a client leaving.
func shutdown(s *http.Server, stopping func(), cancelBase context.CancelFunc, cutAfter, total time.Duration) {
	stopping()
	cut := time.AfterFunc(cutAfter, cancelBase)
	defer cut.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), total)
	defer cancel()
	_ = s.Shutdown(ctx)
}
