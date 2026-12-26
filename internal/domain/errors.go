package domain

import "errors"

var (
	ErrInvalidPair           = errors.New("pair must have format XXX/YYY")
	ErrUnsupportedCurrency   = errors.New("unsupported currency")
	ErrSameCurrency          = errors.New("base and quote currencies must differ")
	ErrInvalidID             = errors.New("invalid update id")
	ErrInvalidIdempotencyKey = errors.New("invalid idempotency key")
	ErrIdempotencyConflict   = errors.New("idempotency key already used with another pair")
	ErrNotFound              = errors.New("quote not found")
	ErrStaleJob              = errors.New("job is no longer owned by this worker")
	ErrRateUnavailable       = errors.New("rate is not available")
)
