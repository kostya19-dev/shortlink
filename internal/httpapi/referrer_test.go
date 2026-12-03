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
