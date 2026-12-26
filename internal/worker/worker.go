package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"fxquotes/internal/domain"
)

type Repository interface {
	Claim(ctx context.Context, limit int, lockTimeout time.Duration) ([]domain.Update, error)
	Complete(ctx context.Context, id string, attempt int, price string, rateDate time.Time) error
	Retry(ctx context.Context, id string, attempt int, reason string, delay time.Duration) error
	Fail(ctx context.Context, id string, attempt int, reason string) error
}

type Provider interface {
	Fetch(ctx context.Context) (domain.RateTable, error)
}

type Config struct {
	Interval    time.Duration
	BatchSize   int
	MaxAttempts int
	LockTimeout time.Duration
	RetryDelay  time.Duration
}

type Worker struct {
	repo     Repository
	provider Provider
	cfg      Config
	log      *slog.Logger
	wake     chan struct{}
}

func New(repo Repository, provider Provider, cfg Config, log *slog.Logger) *Worker {
	return &Worker{repo: repo, provider: provider, cfg: cfg, log: log, wake: make(chan struct{}, 1)}
}

func (w *Worker) Notify() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-w.wake:
		}
		w.drain(ctx)
	}
}

func (w *Worker) drain(ctx context.Context) {
	for ctx.Err() == nil {
		batchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), w.cfg.LockTimeout/2)
		n, err := w.ProcessBatch(batchCtx)
		cancel()
		if err != nil {
			w.log.Error("process batch", "error", err)
			return
		}
		if n < w.cfg.BatchSize {
			return
		}
	}
}

func (w *Worker) ProcessBatch(ctx context.Context) (int, error) {
	updates, err := w.repo.Claim(ctx, w.cfg.BatchSize, w.cfg.LockTimeout)
	if err != nil || len(updates) == 0 {
		return 0, err
	}

	table, fetchErr := w.provider.Fetch(ctx)
	if fetchErr != nil {
		w.log.Error("fetch rates", "error", fetchErr)
	}

	for _, u := range updates {
		if err := w.apply(ctx, u, table, fetchErr); err != nil {
			level := slog.LevelError
			if errors.Is(err, domain.ErrStaleJob) {
				level = slog.LevelWarn
			}
			w.log.Log(ctx, level, "save update result", "update_id", u.ID, "error", err)
		}
	}
	return len(updates), nil
}

func (w *Worker) apply(ctx context.Context, u domain.Update, table domain.RateTable, fetchErr error) error {
	if fetchErr != nil {
		const reason = "rate provider unavailable"
		if u.Attempts >= w.cfg.MaxAttempts {
			return w.repo.Fail(ctx, u.ID, u.Attempts, reason)
		}
		return w.repo.Retry(ctx, u.ID, u.Attempts, reason, w.cfg.RetryDelay*time.Duration(u.Attempts))
	}

	price, err := table.Cross(u.Pair)
	if err != nil {
		return w.repo.Fail(ctx, u.ID, u.Attempts, err.Error())
	}
	return w.repo.Complete(ctx, u.ID, u.Attempts, price, table.Date)
}
