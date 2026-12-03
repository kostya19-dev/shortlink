package httpapi_test

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kostya19-dev/shortlink/internal/link"
)

func TestGetLink(t *testing.T) {
	e := setup(t)
	item := e.create(t)
	path := "/api/v1/links/" + item.Code
	expect(t, e.request("GET", path, "", ""), 401, nil)
	var got link.Link
	expect(t, e.request("GET", path, e.key, ""), 200, &got)
	if got.Code != item.Code || got.URL != item.URL || got.ShortURL != item.ShortURL || !got.Enabled || !got.CreatedAt.Equal(item.CreatedAt) {
		t.Fatalf("got %+v, want %+v", got, item)
	}
	expect(t, e.request("PATCH", path, e.key, `{"enabled":false}`), 200, nil)
	expect(t, e.request("GET", path, e.key, ""), 200, &got)
	if got.Enabled {
		t.Fatal("disabled link reported as enabled")
	}
	expect(t, e.request("GET", "/api/v1/links/doesnotexst", e.key, ""), 404, nil)
	expect(t, e.request("GET", "/api/v1/links/bad", e.key, ""), 404, nil)
}

func TestDeleteLinkRemovesClicks(t *testing.T) {
	e := setup(t)
	item := e.create(t)
	other := e.create(t)
	expect(t, e.request("GET", "/"+item.Code, "", ""), 302, nil)
	expect(t, e.request("GET", "/"+other.Code, "", ""), 302, nil)
	path := "/api/v1/links/" + item.Code
	expect(t, e.request("DELETE", path, "", ""), 401, nil)
	expect(t, e.request("DELETE", path, e.key, ""), 204, nil)
	expect(t, e.request("DELETE", path, e.key, ""), 404, nil)
	expect(t, e.request("GET", "/"+item.Code, "", ""), 404, nil)
	expect(t, e.request("GET", path+"/stats", e.key, ""), 404, nil)
	var clicks int
	if err := e.pool.QueryRow(t.Context(), "SELECT count(*) FROM clicks").Scan(&clicks); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Fatalf("clicks left: %d", clicks)
	}
	expect(t, e.request("GET", "/"+other.Code, "", ""), 302, nil)
}

func TestListFilterByEnabled(t *testing.T) {
	e := setup(t)
	disabled := e.create(t)
	enabled := e.create(t)
	expect(t, e.request("PATCH", "/api/v1/links/"+disabled.Code, e.key, `{"enabled":false}`), 200, nil)
	for query, want := range map[string]string{"?enabled=true": enabled.Code, "?enabled=false": disabled.Code} {
		var listed struct {
			Items []link.Link `json:"items"`
		}
		expect(t, e.request("GET", "/api/v1/links"+query, e.key, ""), 200, &listed)
		if len(listed.Items) != 1 || listed.Items[0].Code != want {
			t.Fatalf("%s: %+v", query, listed.Items)
		}
	}
	expect(t, e.request("GET", "/api/v1/links?enabled=maybe", e.key, ""), 400, nil)
}

func TestLinksReportClickCount(t *testing.T) {
	e := setup(t)
	item := e.create(t)
	if item.Clicks != 0 {
		t.Fatalf("new link has clicks: %+v", item)
	}
	for range 3 {
		expect(t, e.request("GET", "/"+item.Code, "", ""), 302, nil)
	}
	expect(t, e.request("HEAD", "/"+item.Code, "", ""), 302, nil)
	path := "/api/v1/links/" + item.Code
	var got link.Link
	expect(t, e.request("GET", path, e.key, ""), 200, &got)
	var listed struct {
		Items []link.Link `json:"items"`
	}
	expect(t, e.request("GET", "/api/v1/links", e.key, ""), 200, &listed)
	var updated link.Link
	expect(t, e.request("PATCH", path, e.key, `{"enabled":false}`), 200, &updated)
	if got.Clicks != 3 || len(listed.Items) != 1 || listed.Items[0].Clicks != 3 || updated.Clicks != 3 {
		t.Fatalf("get=%d list=%+v patch=%d", got.Clicks, listed.Items, updated.Clicks)
	}
}

func TestRequestIDHeader(t *testing.T) {
	e := setup(t)
	generated := e.request("GET", "/healthz", "", "")
	if len(generated.Header().Get("X-Request-ID")) != 32 {
		t.Fatalf("generated id=%q", generated.Header().Get("X-Request-ID"))
	}
	request := httptest.NewRequest("GET", "/healthz", nil)
	request.Header.Set("X-Request-ID", "proxy-trace-7")
	response := httptest.NewRecorder()
	e.handler.ServeHTTP(response, request)
	if response.Header().Get("X-Request-ID") != "proxy-trace-7" {
		t.Fatalf("id=%q", response.Header().Get("X-Request-ID"))
	}
}

func TestPurgeExpiredLinks(t *testing.T) {
	e := setup(t)
	if _, err := e.pool.Exec(t.Context(), `
		INSERT INTO links (code, url, created_at, expires_at) VALUES
		('old_expired', 'https://example.com/a', now() - interval '60 days', now() - interval '40 days'),
		('new_expired', 'https://example.com/b', now() - interval '10 days', now() - interval '5 days')`); err != nil {
		t.Fatal(err)
	}
	active := e.create(t)
	service := link.New(e.store, "https://short.example")
	removed, err := service.PurgeExpired(t.Context(), 30*24*time.Hour)
	if err != nil || removed != 1 {
		t.Fatalf("removed=%d err=%v", removed, err)
	}
	expect(t, e.request("GET", "/old_expired", "", ""), 404, nil)
	expect(t, e.request("GET", "/new_expired", "", ""), 410, nil)
	expect(t, e.request("GET", "/"+active.Code, "", ""), 302, nil)
}
