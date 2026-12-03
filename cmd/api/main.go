package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kostya19-dev/shortlink/internal/config"
	"github.com/kostya19-dev/shortlink/internal/httpapi"
	"github.com/kostya19-dev/shortlink/internal/link"
	"github.com/kostya19-dev/shortlink/internal/postgres"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("application stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return errors.New("invalid DATABASE_URL")
	}
	poolConfig.MaxConns = cfg.DBMaxConns
	pool, err := pgxpool.NewWithConfig(startup, poolConfig)
	if err != nil {
		return err
	}
	defer pool.Close()
	store := postgres.New(pool)
	if err := store.Ping(startup); err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	if err := store.Migrate(startup, cfg.MigrationsDir); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		return err
	}
	defer listener.Close()
	service := link.New(store, cfg.BaseURL)
	server := &http.Server{
		Handler:           httpapi.New(service, store, cfg.APIKey, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	background, cancelBackground := context.WithCancel(ctx)
	var jobs sync.WaitGroup
	if cfg.ExpiredRetention > 0 {
		jobs.Go(func() { purgeExpired(background, service, cfg.ExpiredRetention, logger) })
	}
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("server started", "address", listener.Addr().String())
		serverErrors <- server.Serve(listener)
	}()
	select {
	case err = <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	case <-ctx.Done():
	}
	cancelBackground()
	jobs.Wait()
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if shutdownErr := server.Shutdown(shutdown); shutdownErr != nil {
		server.Close()
		if err == nil {
			err = shutdownErr
		}
	}
	logger.Info("server stopped")
	return err
}

func purgeExpired(ctx context.Context, service *link.Service, retention time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		removed, err := service.PurgeExpired(ctx, retention)
		if err != nil && ctx.Err() == nil {
			logger.Error("purge expired links", "error", err)
		} else if removed > 0 {
			logger.Info("expired links removed", "count", removed)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
