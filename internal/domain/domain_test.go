package domain_test

import (
	"errors"
	"math/big"
	"testing"

	"fxquotes/internal/domain"
)

func TestParsePair(t *testing.T) {
	currencies, err := domain.NewCurrencies([]string{"USD", "EUR", "MXN"})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		in   string
		want error
	}{
		{"EUR/MXN", nil},
		{" eur/usd ", nil},
		{"EURMXN", domain.ErrInvalidPair},
		{"EUR/", domain.ErrInvalidPair},
		{"EUR/GBP", domain.ErrUnsupportedCurrency},
		{"USD/USD", domain.ErrSameCurrency},
	}
	for _, tc := range cases {
		if _, err := currencies.ParsePair(tc.in); !errors.Is(err, tc.want) {
			t.Errorf("ParsePair(%q) error = %v, want %v", tc.in, err, tc.want)
		}
	}
}

func TestCross(t *testing.T) {
	table := domain.RateTable{PerUnit: map[domain.Currency]*big.Rat{
		"EUR": big.NewRat(100, 1),
		"USD": big.NewRat(80, 1),
	}}
	got, err := table.Cross(domain.Pair{Base: "EUR", Quote: "USD"})
	if err != nil || got != "1.25000000" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := table.Cross(domain.Pair{Base: "EUR", Quote: "BYN"}); !errors.Is(err, domain.ErrRateUnavailable) {
		t.Fatalf("unexpected error %v", err)
	}
}
