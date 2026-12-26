package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr        string
	DatabaseURL     string
	Currencies      []string
	RatesURL        string
	RatesTimeout    time.Duration
	RequestTimeout  time.Duration
	ShutdownTimeout time.Duration
	WorkerInterval  time.Duration
	WorkerBatch     int
	MaxAttempts     int
	LockTimeout     time.Duration
	RetryDelay      time.Duration
}

func Load() (Config, error) {
	var errs []error

	duration := func(key string, fallback time.Duration) time.Duration {
		value, err := time.ParseDuration(env(key, fallback.String()))
		if err != nil || value <= 0 {
			errs = append(errs, fmt.Errorf("%s must be a positive duration", key))
		}
		return value
	}
	number := func(key string, fallback int) int {
		value, err := strconv.Atoi(env(key, strconv.Itoa(fallback)))
		if err != nil || value <= 0 {
			errs = append(errs, fmt.Errorf("%s must be a positive integer", key))
		}
		return value
	}

	cfg := Config{
		HTTPAddr:        env("HTTP_ADDR", ":8080"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		Currencies:      strings.Split(env("SUPPORTED_CURRENCIES", "USD,EUR,MXN,CNY,BYN"), ","),
		RatesURL:        env("RATES_URL", "https://open.er-api.com/v6/latest/USD"),
		RatesTimeout:    duration("RATES_TIMEOUT", 5*time.Second),
		RequestTimeout:  duration("REQUEST_TIMEOUT", 3*time.Second),
		ShutdownTimeout: duration("SHUTDOWN_TIMEOUT", 15*time.Second),
		WorkerInterval:  duration("WORKER_INTERVAL", time.Second),
		WorkerBatch:     number("WORKER_BATCH_SIZE", 100),
		MaxAttempts:     number("WORKER_MAX_ATTEMPTS", 3),
		LockTimeout:     duration("WORKER_LOCK_TIMEOUT", time.Minute),
		RetryDelay:      duration("WORKER_RETRY_DELAY", 5*time.Second),
	}
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	return cfg, errors.Join(errs...)
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
