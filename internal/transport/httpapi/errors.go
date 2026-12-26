package httpapi

import (
	"errors"
	"net/http"

	"fxquotes/internal/domain"
)

type errorResponse struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	switch {
	case errors.Is(err, domain.ErrInvalidPair):
		status, code = http.StatusBadRequest, "invalid_pair"
	case errors.Is(err, domain.ErrUnsupportedCurrency):
		status, code = http.StatusBadRequest, "unsupported_currency"
	case errors.Is(err, domain.ErrSameCurrency):
		status, code = http.StatusBadRequest, "same_currency"
	case errors.Is(err, domain.ErrInvalidID):
		status, code = http.StatusBadRequest, "invalid_id"
	case errors.Is(err, domain.ErrInvalidIdempotencyKey):
		status, code = http.StatusBadRequest, "invalid_idempotency_key"
	case errors.Is(err, domain.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, domain.ErrIdempotencyConflict):
		status, code = http.StatusUnprocessableEntity, "idempotency_conflict"
	}

	message := err.Error()
	if status == http.StatusInternalServerError {
		h.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		message = "internal server error"
	}
	writeError(w, status, code, message)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: errorBody{Code: code, Message: message}})
}
