package worker_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"testing"
	"time"

	"fxquotes/internal/domain"
	"fxquotes/internal/worker"
)

type fakeRepo struct {
	attempts int
	result   string
}

func (f *fakeRepo) Claim(context.Context, int, time.Duration) ([]domain.Update, error) {
	return []domain.Update{{ID: "1", Pair: domain.Pair{Base: "EUR", Quote: "USD"}, Attempts: f.attempts}}, nil
}

func (f *fakeRepo) Complete(_ context.Context, _ string, _ int, price string, _ time.Time) error {
	f.result = "done " + price
	return nil
}

func (f *fakeRepo) Retry(context.Context, string, int, string, time.Duration) error {
	f.result = "retry"
	return nil
}

func (f *fakeRepo) Fail(context.Context, string, int, string) error {
	f.result = "failed"
	return nil
}

type fakeProvider struct{ err error }

func (f fakeProvider) Fetch(context.Context) (domain.RateTable, error) {
	return domain.RateTable{PerUnit: map[domain.Currency]*big.Rat{
		"EUR": big.NewRat(2, 1),
		"USD": big.NewRat(1, 1),
	}}, f.err
}

func TestProcessBatch(t *testing.T) {
	down := errors.New("down")
	cases := []struct {
		name     string
		attempts int
		err      error
		want     string
	}{
		{"success", 1, nil, "done 2.00000000"},
		{"retry", 1, down, "retry"},
		{"give up", 3, down, "failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeRepo{attempts: tc.attempts}
			w := worker.New(repo, fakeProvider{err: tc.err}, worker.Config{BatchSize: 10, MaxAttempts: 3},
				slog.New(slog.NewTextHandler(io.Discard, nil)))
			if _, err := w.ProcessBatch(context.Background()); err != nil {
				t.Fatal(err)
			}
			if repo.result != tc.want {
				t.Fatalf("got %q, want %q", repo.result, tc.want)
			}
		})
	}
}
