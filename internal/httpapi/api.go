package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/kostya19-dev/shortlink/internal/link"
)

type HealthChecker interface {
	Ping(context.Context) error
}

type API struct {
	service       *link.Service
	healthChecker HealthChecker
	apiKey        string
	logger        *slog.Logger
}

func New(service *link.Service, healthChecker HealthChecker, apiKey string, logger *slog.Logger) http.Handler {
	api := &API{service: service, healthChecker: healthChecker, apiKey: apiKey, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", api.health)
	mux.HandleFunc("POST /api/v1/links", api.authorize(api.create))
	mux.HandleFunc("GET /api/v1/links/{code}", api.authorize(api.get))
	mux.HandleFunc("PATCH /api/v1/links/{code}", api.authorize(api.setEnabled))
	mux.HandleFunc("DELETE /api/v1/links/{code}", api.authorize(api.delete))
	mux.HandleFunc("GET /api/v1/links", api.authorize(api.list))
	mux.HandleFunc("GET /api/v1/links/{code}/stats", api.authorize(api.stats))
	mux.HandleFunc("GET /{code}", api.redirect)
	return api.middleware(mux)
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	if err := a.healthChecker.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database is unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
