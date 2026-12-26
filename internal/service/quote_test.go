package service_test

import (
	"context"
	"errors"
	"testing"

	"fxquotes/internal/domain"
	"fxquotes/internal/service"
)

type fakeRepo struct {
	service.Repository
	created  int
	replayed bool
}

func (f *fakeRepo) Create(_ context.Context, pair domain.Pair) (domain.Update, error) {
	f.created++
	return domain.Update{ID: "1", Pair: pair}, nil
}

func (f *fakeRepo) CreateIdempotent(_ context.Context, _ string, pair domain.Pair) (domain.Update, bool, error) {
	return domain.Update{ID: "1", Pair: pair}, f.replayed, nil
}

type fakeNotifier struct{ calls int }

func (f *fakeNotifier) Notify() { f.calls++ }

func newService(t *testing.T, repo service.Repository, n service.Notifier) *service.Quotes {
	t.Helper()
	currencies, err := domain.NewCurrencies([]string{"USD", "EUR"})
	if err != nil {
		t.Fatal(err)
	}
	return service.NewQuotes(repo, n, currencies)
}

func TestRequestUpdateNotifiesWorker(t *testing.T) {
	repo, notifier := &fakeRepo{}, &fakeNotifier{}
	if _, _, err := newService(t, repo, notifier).RequestUpdate(context.Background(), "EUR/USD", ""); err != nil {
		t.Fatal(err)
	}
	if repo.created != 1 || notifier.calls != 1 {
		t.Fatalf("created=%d notified=%d", repo.created, notifier.calls)
	}
}

func TestRequestUpdateReplayDoesNotNotify(t *testing.T) {
	notifier := &fakeNotifier{}
	_, replayed, err := newService(t, &fakeRepo{replayed: true}, notifier).RequestUpdate(context.Background(), "EUR/USD", "key-1")
	if err != nil || !replayed || notifier.calls != 0 {
		t.Fatalf("replayed=%v notified=%d err=%v", replayed, notifier.calls, err)
	}
}

func TestValidation(t *testing.T) {
	svc := newService(t, &fakeRepo{}, &fakeNotifier{})
	if _, _, err := svc.RequestUpdate(context.Background(), "EUR/USD", "bad key"); !errors.Is(err, domain.ErrInvalidIdempotencyKey) {
		t.Errorf("unexpected error %v", err)
	}
	if _, err := svc.GetByID(context.Background(), "123"); !errors.Is(err, domain.ErrInvalidID) {
		t.Errorf("unexpected error %v", err)
	}
}
