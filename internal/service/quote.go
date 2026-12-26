package service

import (
	"context"
	"regexp"

	"fxquotes/internal/domain"
)

type Repository interface {
	Create(ctx context.Context, pair domain.Pair) (domain.Update, error)
	CreateIdempotent(ctx context.Context, key string, pair domain.Pair) (domain.Update, bool, error)
	GetByID(ctx context.Context, id string) (domain.Update, error)
	GetLatest(ctx context.Context, pair domain.Pair) (domain.Update, error)
}

type Notifier interface {
	Notify()
}

var (
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	keyPattern  = regexp.MustCompile(`^[\x21-\x7E]{1,128}$`)
)

type Quotes struct {
	repo       Repository
	notifier   Notifier
	currencies domain.Currencies
}

func NewQuotes(repo Repository, notifier Notifier, currencies domain.Currencies) *Quotes {
	return &Quotes{repo: repo, notifier: notifier, currencies: currencies}
}

func (s *Quotes) RequestUpdate(ctx context.Context, rawPair, key string) (domain.Update, bool, error) {
	pair, err := s.currencies.ParsePair(rawPair)
	if err != nil {
		return domain.Update{}, false, err
	}

	var (
		update   domain.Update
		replayed bool
	)
	switch {
	case key == "":
		update, err = s.repo.Create(ctx, pair)
	case keyPattern.MatchString(key):
		update, replayed, err = s.repo.CreateIdempotent(ctx, key, pair)
	default:
		err = domain.ErrInvalidIdempotencyKey
	}
	if err != nil {
		return domain.Update{}, false, err
	}

	if !replayed {
		s.notifier.Notify()
	}
	return update, replayed, nil
}

func (s *Quotes) GetByID(ctx context.Context, id string) (domain.Update, error) {
	if !uuidPattern.MatchString(id) {
		return domain.Update{}, domain.ErrInvalidID
	}
	return s.repo.GetByID(ctx, id)
}

func (s *Quotes) GetLatest(ctx context.Context, rawPair string) (domain.Update, error) {
	pair, err := s.currencies.ParsePair(rawPair)
	if err != nil {
		return domain.Update{}, err
	}
	return s.repo.GetLatest(ctx, pair)
}
