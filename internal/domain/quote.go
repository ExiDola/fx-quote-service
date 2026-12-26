package domain

import (
	"fmt"
	"math/big"
	"time"
)

type Status string

const (
	StatusPending    Status = "pending"
	StatusProcessing Status = "processing"
	StatusDone       Status = "done"
	StatusFailed     Status = "failed"
)

type Update struct {
	ID        string
	Pair      Pair
	Status    Status
	Price     *string
	RateDate  *time.Time
	Error     *string
	Attempts  int
	CreatedAt time.Time
	UpdatedAt time.Time
}

type RateTable struct {
	Date    time.Time
	PerUnit map[Currency]*big.Rat
}

func (t RateTable) Cross(p Pair) (string, error) {
	base, baseOK := t.PerUnit[p.Base]
	quote, quoteOK := t.PerUnit[p.Quote]
	if !baseOK || !quoteOK || quote.Sign() == 0 {
		return "", fmt.Errorf("%w: %s", ErrRateUnavailable, p)
	}
	return new(big.Rat).Quo(base, quote).FloatString(8), nil
}
