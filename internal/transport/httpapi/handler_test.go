package httpapi_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fxquotes/internal/domain"
	"fxquotes/internal/transport/httpapi"
)

type fakeService struct{ err error }

func (f fakeService) RequestUpdate(context.Context, string, string) (domain.Update, bool, error) {
	return domain.Update{ID: "id", Status: domain.StatusPending}, false, f.err
}

func (f fakeService) GetByID(context.Context, string) (domain.Update, error) {
	return domain.Update{ID: "id", Status: domain.StatusPending}, f.err
}

func (f fakeService) GetLatest(context.Context, string) (domain.Update, error) {
	return domain.Update{ID: "id", Status: domain.StatusDone}, f.err
}

func (f fakeService) Ping(context.Context) error { return f.err }

func TestStatusCodes(t *testing.T) {
	const post, updates, valid = http.MethodPost, "/quotes/updates", `{"pair":"EUR/USD"}`
	cases := []struct {
		name, method, path, body, contentType string
		err                                   error
		want                                  int
	}{
		{"accepted", post, updates, valid, "application/json", nil, 202},
		{"content type", post, updates, valid, "text/plain", nil, 415},
		{"bad json", post, updates, `{`, "application/json", nil, 400},
		{"unknown field", post, updates, `{"x":1}`, "application/json", nil, 400},
		{"too large", post, updates, `{"pair":"` + strings.Repeat("a", 2000) + `"}`, "application/json", nil, 413},
		{"conflict", post, updates, valid, "application/json", domain.ErrIdempotencyConflict, 422},
		{"by id", "GET", updates + "/id", "", "", nil, 200},
		{"not found", "GET", "/quotes/latest?pair=EUR/USD", "", "", domain.ErrNotFound, 404},
		{"internal", "GET", updates + "/id", "", "", errors.New("boom"), 500},
		{"method", "DELETE", updates, "", "", nil, 405},
		{"not ready", "GET", "/readyz", "", "", errors.New("down"), 503},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := fakeService{err: tc.err}
			router := httpapi.NewRouter(svc, svc, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Second)
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d, body %s", rec.Code, tc.want, rec.Body)
			}
		})
	}
}
