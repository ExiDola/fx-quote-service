package erapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"sync"
	"time"

	"fxquotes/internal/domain"
)

const (
	maxBodySize = 1 << 20
	cacheTTL    = 10 * time.Minute
)

type Client struct {
	url  string
	http *http.Client

	mu        sync.Mutex
	cached    domain.RateTable
	expiresAt time.Time
}

func NewClient(url string, timeout time.Duration) *Client {
	return &Client{url: url, http: &http.Client{Timeout: timeout}}
}

type response struct {
	Result    string                 `json:"result"`
	UpdatedAt int64                  `json:"time_last_update_unix"`
	BaseCode  string                 `json:"base_code"`
	Rates     map[string]json.Number `json:"rates"`
}

func (c *Client) Fetch(ctx context.Context) (domain.RateTable, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if time.Now().Before(c.expiresAt) {
		return c.cached, nil
	}

	table, err := c.request(ctx)
	if err != nil {
		return domain.RateTable{}, err
	}
	c.cached, c.expiresAt = table, time.Now().Add(cacheTTL)
	return table, nil
}

func (c *Client) request(ctx context.Context) (domain.RateTable, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return domain.RateTable{}, fmt.Errorf("build request: %w", err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return domain.RateTable{}, fmt.Errorf("request rates: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return domain.RateTable{}, fmt.Errorf("rates api returned status %d", resp.StatusCode)
	}
	return parse(io.LimitReader(resp.Body, maxBodySize))
}

func parse(r io.Reader) (domain.RateTable, error) {
	var doc response
	if err := json.NewDecoder(r).Decode(&doc); err != nil {
		return domain.RateTable{}, fmt.Errorf("decode rates response: %w", err)
	}
	if doc.Result != "success" || doc.BaseCode == "" || len(doc.Rates) == 0 {
		return domain.RateTable{}, fmt.Errorf("rates api returned no data")
	}

	table := domain.RateTable{
		Date:    time.Unix(doc.UpdatedAt, 0).UTC(),
		PerUnit: make(map[domain.Currency]*big.Rat, len(doc.Rates)),
	}
	for code, raw := range doc.Rates {
		rate, ok := new(big.Rat).SetString(raw.String())
		if !ok || rate.Sign() <= 0 {
			return domain.RateTable{}, fmt.Errorf("invalid rate for %s", code)
		}
		table.PerUnit[domain.Currency(code)] = rate.Inv(rate)
	}
	return table, nil
}
