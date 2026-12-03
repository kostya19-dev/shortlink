package httpapi_test

import (
	"net/http/httptest"
	"testing"

	"github.com/kostya19-dev/shortlink/internal/link"
)

func TestStatisticsByReferrer(t *testing.T) {
	e := setup(t)
	item := e.create(t)
	for _, referrer := range []string{"https://t.me/channel/1", "https://t.me/channel/2", "https://github.com/user?tab=1", ""} {
		request := httptest.NewRequest("GET", "/"+item.Code, nil)
		if referrer != "" {
			request.Header.Set("Referer", referrer)
		}
		response := httptest.NewRecorder()
		e.handler.ServeHTTP(response, request)
		expect(t, response, 302, nil)
	}
	var stats link.Stats
	expect(t, e.request("GET", "/api/v1/links/"+item.Code+"/stats", e.key, ""), 200, &stats)
	want := []link.Referrer{{Host: "t.me", Clicks: 2}, {Host: "", Clicks: 1}, {Host: "github.com", Clicks: 1}}
	if len(stats.Referrers) != len(want) {
		t.Fatalf("referrers=%+v", stats.Referrers)
	}
	for i := range want {
		if stats.Referrers[i] != want[i] {
			t.Fatalf("referrers=%+v, want %+v", stats.Referrers, want)
		}
	}

	empty := e.create(t)
	var emptyStats struct {
		Referrers []link.Referrer `json:"referrers"`
	}
	expect(t, e.request("GET", "/api/v1/links/"+empty.Code+"/stats", e.key, ""), 200, &emptyStats)
	if emptyStats.Referrers == nil || len(emptyStats.Referrers) != 0 {
		t.Fatalf("expected empty list, got %+v", emptyStats.Referrers)
	}
}

func TestStatisticsCSV(t *testing.T) {
	e := setup(t)
	item := e.create(t)
	expect(t, e.request("GET", "/"+item.Code, "", ""), 302, nil)
	path := "/api/v1/links/" + item.Code + "/stats?from=2026-01-01&until=2026-01-03&format=csv"
	response := e.request("GET", path, e.key, "")
	expect(t, response, 200, nil)
	if response.Header().Get("Content-Type") != "text/csv; charset=utf-8" ||
		response.Header().Get("Content-Disposition") != `attachment; filename="`+item.Code+`-stats.csv"` {
		t.Fatalf("headers=%v", response.Header())
	}
	if body := response.Body.String(); body != "date,clicks\n2026-01-01,0\n2026-01-02,0\n" {
		t.Fatalf("body=%q", body)
	}
	expect(t, e.request("GET", "/api/v1/links/"+item.Code+"/stats?format=xml", e.key, ""), 400, nil)
	expect(t, e.request("GET", "/api/v1/links/"+item.Code+"/stats?format=csv", "", ""), 401, nil)
}
