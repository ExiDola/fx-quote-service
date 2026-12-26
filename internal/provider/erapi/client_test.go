package erapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"fxquotes/internal/domain"
	"fxquotes/internal/provider/erapi"
)

const body = `{"result":"success","time_last_update_unix":1798156800,"base_code":"USD","rates":{"USD":1,"MXN":20,"EUR":0.8}}`

func server(status int, response string, calls *int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*calls++
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
}

func TestFetchCalculatesAndCaches(t *testing.T) {
	calls := 0
	srv := server(http.StatusOK, body, &calls)
	defer srv.Close()
	client := erapi.NewClient(srv.URL, time.Second)

	for range 2 {
		table, err := client.Fetch(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		got, err := table.Cross(domain.Pair{Base: "EUR", Quote: "MXN"})
		if err != nil || got != "25.00000000" {
			t.Fatalf("got %q, %v", got, err)
		}
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestFetchErrors(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
	}{
		"status": {http.StatusTooManyRequests, ""},
		"json":   {http.StatusOK, "{"},
		"result": {http.StatusOK, `{"result":"error"}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			calls := 0
			srv := server(tc.status, tc.body, &calls)
			defer srv.Close()
			if _, err := erapi.NewClient(srv.URL, time.Second).Fetch(context.Background()); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
