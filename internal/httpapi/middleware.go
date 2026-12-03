package httpapi

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
	"time"
)

func (a *API) authorize(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") ||
			subtle.ConstantTimeCompare([]byte(parts[1]), []byte(a.apiKey)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized", "valid API key is required")
			return
		}
		next(w, r)
	}
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (w *responseWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *responseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func (a *API) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		id := requestID(r)
		r = r.WithContext(context.WithValue(ctx, requestIDKey{}, id))
		writer := &responseWriter{ResponseWriter: w}
		writer.Header().Set("X-Request-ID", id)
		writer.Header().Set("Cache-Control", "no-store")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		defer func() {
			if value := recover(); value != nil {
				a.logger.Error("handler panic", "error", value, "request_id", id)
				if writer.status == 0 {
					writeError(writer, http.StatusInternalServerError, "internal_error", "internal server error")
				}
			}
			a.logger.Info("request", "method", r.Method, "path", r.URL.Path,
				"status", writer.status, "duration", time.Since(started), "request_id", id)
		}()
		next.ServeHTTP(writer, r)
	})
}
