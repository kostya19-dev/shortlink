package httpapi_test

import (
	"testing"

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
