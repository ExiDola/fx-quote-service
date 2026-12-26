package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"fxquotes/internal/config"
	"fxquotes/internal/domain"
	"fxquotes/internal/provider/erapi"
	"fxquotes/internal/repository/postgres"
	"fxquotes/internal/service"
	"fxquotes/internal/transport/httpapi"
	"fxquotes/internal/worker"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("service stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	currencies, err := domain.NewCurrencies(cfg.Currencies)
	if err != nil {
		return fmt.Errorf("load currencies: %w", err)
	}

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("create pool: %w", err)
	}
	defer pool.Close()

	startCtx, cancelStart := context.WithTimeout(ctx, 30*time.Second)
	defer cancelStart()
	if err := postgres.Migrate(startCtx, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	repo := postgres.NewRepository(pool)
	rates := erapi.NewClient(cfg.RatesURL, cfg.RatesTimeout)
	updater := worker.New(repo, rates, worker.Config{
		Interval:    cfg.WorkerInterval,
		BatchSize:   cfg.WorkerBatch,
		MaxAttempts: cfg.MaxAttempts,
		LockTimeout: cfg.LockTimeout,
		RetryDelay:  cfg.RetryDelay,
	}, log)
	quotes := service.NewQuotes(repo, updater, currencies)

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.NewRouter(quotes, pool, log, cfg.RequestTimeout),
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       time.Minute,
	}

	workerCtx, stopWorker := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { updater.Run(workerCtx) })
	defer func() {
		stopWorker()
		wg.Wait()
	}()

	serverErr := make(chan error, 1)
	go func() {
		log.Info("http server started", "addr", cfg.HTTPAddr)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
