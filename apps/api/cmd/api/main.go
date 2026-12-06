// Command api runs the dogovor.ai HTTP API.
package main

import (
	"context"
	"errors"
	"log/slog"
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
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	srv, err := server.New(cfg, pool, log)
	if err != nil {
		return err
	}
	go srv.RunCleanup(ctx)
	go srv.RunTemplateRefresh(ctx)
	go srv.RunRequisitesCheck(ctx)
	mailDone := make(chan struct{})
	go func() { srv.RunMail(ctx); close(mailDone) }()
	httpSrv := newHTTPServer(cfg.Addr, srv.Router())
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		srv.Stopping()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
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
func newHTTPServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}
