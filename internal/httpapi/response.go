package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/kostya19-dev/shortlink/internal/link"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err = decoder.Decode(target)
	if err == nil {
		err = decoder.Decode(&struct{}{})
		if err == io.EOF {
			return true
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body exceeds 8 KiB")
	} else {
		writeError(w, http.StatusBadRequest, "invalid_json", "expected one JSON object without unknown fields")
	}
	return false
}

func (a *API) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, link.ErrInvalid):
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, link.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, link.ErrDisabled):
		writeError(w, http.StatusGone, "disabled", err.Error())
	case errors.Is(err, link.ErrExpired):
		writeError(w, http.StatusGone, "expired", err.Error())
	case errors.Is(err, link.ErrCodeGeneration), errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "try again later")
	default:
		a.logger.ErrorContext(r.Context(), "request failed", "error", err, "request_id", r.Context().Value(requestIDKey{}))
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func writeStatsCSV(w http.ResponseWriter, stats link.Stats) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+stats.Code+`-stats.csv"`)
	writer := csv.NewWriter(w)
	writer.Write([]string{"date", "clicks"})
	for _, day := range stats.Days {
		writer.Write([]string{day.Date, strconv.FormatInt(day.Clicks, 10)})
	}
	writer.Flush()
}
