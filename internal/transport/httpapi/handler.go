package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"fxquotes/internal/domain"
)

const maxRequestSize = 1024

type Service interface {
	RequestUpdate(ctx context.Context, pair, key string) (domain.Update, bool, error)
	GetByID(ctx context.Context, id string) (domain.Update, error)
	GetLatest(ctx context.Context, pair string) (domain.Update, error)
}

type Pinger interface {
	Ping(ctx context.Context) error
}

type handler struct {
	service Service
	db      Pinger
	log     *slog.Logger
}

type updateRequest struct {
	Pair string `json:"pair"`
}

type acceptedResponse struct {
	UpdateID string        `json:"update_id"`
	Status   domain.Status `json:"status"`
}

type quoteResponse struct {
	UpdateID  string        `json:"update_id"`
	Pair      string        `json:"pair"`
	Status    domain.Status `json:"status"`
	Price     *string       `json:"price,omitempty"`
	RateDate  string        `json:"rate_date,omitempty"`
	UpdatedAt *time.Time    `json:"updated_at,omitempty"`
	Error     *string       `json:"error,omitempty"`
}

func NewRouter(service Service, db Pinger, log *slog.Logger, timeout time.Duration) http.Handler {
	h := &handler{service: service, db: db, log: log}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /quotes/updates", h.requestUpdate)
	mux.HandleFunc("GET /quotes/updates/{id}", h.getByID)
	mux.HandleFunc("GET /quotes/latest", h.getLatest)
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /readyz", h.ready)

	return withLogging(log, withRecover(log, withTimeout(timeout, mux)))
}

func (h *handler) requestUpdate(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json")
		return
	}

	var req updateRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestSize))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&req)
	if err == nil {
		if extra := decoder.Decode(&struct{}{}); !errors.Is(extra, io.EOF) {
			err = errors.New("unexpected data after JSON object")
		}
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body is too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid JSON body")
		return
	}

	update, replayed, err := h.service.RequestUpdate(r.Context(), req.Pair, r.Header.Get("Idempotency-Key"))
	if err != nil {
		h.fail(w, r, err)
		return
	}

	if replayed {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	w.Header().Set("Location", "/quotes/updates/"+update.ID)
	writeJSON(w, http.StatusAccepted, acceptedResponse{UpdateID: update.ID, Status: update.Status})
}

func (h *handler) getByID(w http.ResponseWriter, r *http.Request) {
	update, err := h.service.GetByID(r.Context(), r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toResponse(update))
}

func (h *handler) getLatest(w http.ResponseWriter, r *http.Request) {
	update, err := h.service.GetLatest(r.Context(), r.URL.Query().Get("pair"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toResponse(update))
}

func (h *handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *handler) ready(w http.ResponseWriter, r *http.Request) {
	if err := h.db.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "database is unavailable")
		return
	}
	h.health(w, r)
}

func toResponse(u domain.Update) quoteResponse {
	resp := quoteResponse{UpdateID: u.ID, Pair: u.Pair.String(), Status: u.Status}
	switch u.Status {
	case domain.StatusDone:
		resp.Price = u.Price
		resp.UpdatedAt = &u.UpdatedAt
		if u.RateDate != nil {
			resp.RateDate = u.RateDate.Format(time.DateOnly)
		}
	case domain.StatusFailed:
		resp.UpdatedAt = &u.UpdatedAt
		resp.Error = u.Error
	}
	return resp
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
