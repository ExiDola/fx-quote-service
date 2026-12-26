package domain

import (
	"fmt"
	"strings"
)

type Currency string

type Pair struct {
	Base  Currency
	Quote Currency
}

func (p Pair) String() string {
	return string(p.Base) + "/" + string(p.Quote)
}

type Currencies struct {
	set map[Currency]struct{}
}

func NewCurrencies(codes []string) (Currencies, error) {
	set := make(map[Currency]struct{}, len(codes))
	for _, raw := range codes {
		code := strings.ToUpper(strings.TrimSpace(raw))
		if !isCode(code) {
			return Currencies{}, fmt.Errorf("invalid currency code %q", raw)
		}
		set[Currency(code)] = struct{}{}
	}
	if len(set) < 2 {
		return Currencies{}, fmt.Errorf("at least two currencies are required")
	}
	return Currencies{set: set}, nil
}

func (c Currencies) ParsePair(raw string) (Pair, error) {
	base, quote, ok := strings.Cut(strings.ToUpper(strings.TrimSpace(raw)), "/")
	if !ok || !isCode(base) || !isCode(quote) {
		return Pair{}, ErrInvalidPair
	}
	pair := Pair{Base: Currency(base), Quote: Currency(quote)}
	for _, code := range []Currency{pair.Base, pair.Quote} {
		if _, found := c.set[code]; !found {
			return Pair{}, fmt.Errorf("%w: %s", ErrUnsupportedCurrency, code)
		}
	}
	if pair.Base == pair.Quote {
		return Pair{}, ErrSameCurrency
	}
	return pair, nil
}

func isCode(s string) bool {
	if len(s) != 3 {
		return false
	}
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
