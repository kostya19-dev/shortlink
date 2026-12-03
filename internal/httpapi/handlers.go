package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/kostya19-dev/shortlink/internal/link"
)

func (a *API) create(w http.ResponseWriter, r *http.Request) {
	var input link.Input
	if !readJSON(w, r, &input) {
		return
	}
	item, err := a.service.Create(r.Context(), input)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Location", item.ShortURL)
	writeJSON(w, http.StatusCreated, item)
}

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	page := link.Page{Limit: 20}
	var err error
	if raw := r.URL.Query().Get("limit"); raw != "" {
		page.Limit, err = strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_pagination", "limit must be an integer")
			return
		}
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		page.Offset, err = strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_pagination", "offset must be an integer")
			return
		}
	}
	if raw := r.URL.Query().Get("enabled"); raw != "" {
		enabled, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_filter", "enabled must be true or false")
			return
		}
		page.Enabled = &enabled
	}
	items, err := a.service.List(r.Context(), page)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "limit": page.Limit, "offset": page.Offset})
}

func (a *API) redirect(w http.ResponseWriter, r *http.Request) {
	var click *link.Click
	if r.Method == http.MethodGet {
		click = &link.Click{Referrer: r.Referer()}
	}
	target, err := a.service.Resolve(r.Context(), r.PathValue("code"), click)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (a *API) stats(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format != "" && format != "json" && format != "csv" {
		writeError(w, http.StatusBadRequest, "invalid_format", "format must be json or csv")
		return
	}
	until := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1)
	var err error
	if raw := r.URL.Query().Get("until"); raw != "" {
		until, err = time.Parse(time.DateOnly, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_period", "until must be a UTC date in YYYY-MM-DD format (exclusive)")
			return
		}
	}
	from := until.AddDate(0, 0, -30)
	if raw := r.URL.Query().Get("from"); raw != "" {
		from, err = time.Parse(time.DateOnly, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_period", "from must be a UTC date in YYYY-MM-DD format (inclusive)")
			return
		}
	}
	stats, err := a.service.Stats(r.Context(), r.PathValue("code"), link.Period{From: from, Until: until})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if format == "csv" {
		writeStatsCSV(w, stats)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (a *API) setEnabled(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.Enabled == nil {
		a.fail(w, r, link.ErrInvalid)
		return
	}
	item, err := a.service.SetEnabled(r.Context(), r.PathValue("code"), *input.Enabled)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (a *API) get(w http.ResponseWriter, r *http.Request) {
	item, err := a.service.Get(r.Context(), r.PathValue("code"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (a *API) delete(w http.ResponseWriter, r *http.Request) {
	if err := a.service.Delete(r.Context(), r.PathValue("code")); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
