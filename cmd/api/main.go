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

	"github.com/abs-rio09/DeskPilot/config"
	"github.com/abs-rio09/DeskPilot/internal/ai"
	"github.com/abs-rio09/DeskPilot/internal/handler"
	"github.com/abs-rio09/DeskPilot/internal/repository"
	"github.com/abs-rio09/DeskPilot/internal/service"
	"github.com/abs-rio09/DeskPilot/internal/shop"
	"github.com/abs-rio09/DeskPilot/internal/worker"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("API stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	f, now, err := config.Load()
	if err != nil {
		return err
	}
	db, err := repository.Open(ctx, config.Env("DATABASE_URL", "postgres://deskpilot:deskpilot@localhost:5432/deskpilot?sslmode=disable"), f.Orders)
	if err != nil {
		return err
	}
	defer db.Close()
	url := config.Env("SIMULATOR_URL", "http://127.0.0.1:9090")
	client := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	s := &service.Service{DB: db, AI: ai.Client{URL: url, HTTP: client}, Shop: shop.Client{URL: url, HTTP: client}, Now: now}
	if err := s.Recover(ctx); err != nil {
		return err
	}
	server := &http.Server{Addr: config.Env("ADDR", ":3000"), Handler: handler.New(s), ReadTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan struct{})
	go func() { worker.Run(ctx, s); close(done) }()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			slog.Error("shutdown", "error", err)
		}
	}()
	slog.Info("listening", "address", server.Addr)
	err = server.ListenAndServe()
	stop()
	<-done
	<-shutdownDone
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
