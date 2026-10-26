package httpapi_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/kostya19-dev/shortlink/internal/link"
)

func TestDisableAndRestoreLinkPreservesStats(t *testing.T) {
	e := setup(t)
	item := e.create(t)
	if !item.Enabled {
		t.Fatal("new link disabled")
	}
	path := "/api/v1/links/" + item.Code
	expect(t, e.request("GET", "/"+item.Code, "", ""), 302, nil)
	for range 2 {
		var updated link.Link
		expect(t, e.request("PATCH", path, e.key, `{"enabled":false}`), 200, &updated)
		if updated.Enabled || updated.ShortURL != item.ShortURL || updated.URL != item.URL {
			t.Fatalf("%+v", updated)
		}
	}
	for _, method := range []string{"GET", "HEAD"} {
		response := e.request(method, "/"+item.Code, "", "")
		expect(t, response, 410, nil)
		if response.Header().Get("Location") != "" || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(response.Header())
		}
	}
	var listed struct {
		Items []link.Link `json:"items"`
	}
	expect(t, e.request("GET", "/api/v1/links", e.key, ""), 200, &listed)
	if len(listed.Items) != 1 || listed.Items[0].Enabled {
		t.Fatalf("%+v", listed)
	}
	var stats link.Stats
	expect(t, e.request("GET", path+"/stats", e.key, ""), 200, &stats)
	if stats.TotalClicks != 1 {
		t.Fatalf("disabled clicks counted: %+v", stats)
	}
	expect(t, e.request("PATCH", path, e.key, `{"enabled":true}`), 200, &item)
	if !item.Enabled {
		t.Fatal("link did not resume")
	}
	expect(t, e.request("HEAD", "/"+item.Code, "", ""), 302, nil)
	expect(t, e.request("GET", "/"+item.Code, "", ""), 302, nil)
	expect(t, e.request("GET", path+"/stats", e.key, ""), 200, &stats)
	if stats.TotalClicks != 2 {
		t.Fatalf("stats lost: %+v", stats)
	}
}
func TestLinkToggleValidationAndAuthorization(t *testing.T) {
	e := setup(t)
	item := e.create(t)
	path := "/api/v1/links/" + item.Code
	for _, key := range []string{"", "wrong"} {
		expect(t, e.request("PATCH", path, key, `{"enabled":false}`), 401, nil)
	}
	for _, body := range []string{`{}`, `null`, `{"enabled":null}`, `{"enabled":"false"}`, `{"enabled":false,"url":"https://other.example"}`, `{"enabled":false} {}`} {
		expect(t, e.request("PATCH", path, e.key, body), 400, nil)
	}
	expect(t, e.request("PATCH", "/api/v1/links/bad", e.key, `{"enabled":false}`), 404, nil)
	expect(t, e.request("PATCH", "/api/v1/links/abcdefghijk", e.key, `{"enabled":false}`), 404, nil)
	expect(t, e.request("GET", "/"+item.Code, "", ""), 302, nil)
}
func TestRestoringLinkDoesNotExtendExpiry(t *testing.T) {
	e := setup(t)
	item := e.create(t)
	path := "/api/v1/links/" + item.Code
	expect(t, e.request("PATCH", path, e.key, `{"enabled":false}`), 200, nil)
	_, err := e.pool.Exec(context.Background(), `UPDATE links SET created_at=now()-interval '2 days',expires_at=now()-interval '1 day' WHERE code=$1`, item.Code)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, e.request("PATCH", path, e.key, `{"enabled":true}`), 200, nil)
	response := e.request("GET", "/"+item.Code, "", "")
	expect(t, response, 410, nil)
	if !strings.Contains(response.Body.String(), `"expired"`) {
		t.Fatal(response.Body.String())
	}
}
func TestDisableDuringConcurrentRedirects(t *testing.T) {
	e := setup(t)
	item := e.create(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	var redirected atomic.Int64
	for range 64 {
		wg.Go(func() {
			<-start
			code := e.request("GET", "/"+item.Code, "", "").Code
			if code == 302 {
				redirected.Add(1)
			} else if code != 410 {
				t.Errorf("status=%d", code)
			}
		})
	}
	close(start)
	expect(t, e.request("PATCH", "/api/v1/links/"+item.Code, e.key, `{"enabled":false}`), 200, nil)
	wg.Wait()
	for range 8 {
		expect(t, e.request("GET", "/"+item.Code, "", ""), 410, nil)
	}
	var stats link.Stats
	expect(t, e.request("GET", "/api/v1/links/"+item.Code+"/stats", e.key, ""), 200, &stats)
	if stats.TotalClicks != redirected.Load() {
		t.Fatalf("clicks=%d redirects=%d", stats.TotalClicks, redirected.Load())
	}
}
func TestEnabledMigrationPreservesExistingLinks(t *testing.T) {
	directory := t.TempDir()
	data, err := os.ReadFile("../../migrations/001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(directory, "001_init.sql"), data, 0600); err != nil {
		t.Fatal(err)
	}
	e := setupMigrations(t, directory)
	ctx := context.Background()
	if _, err = e.pool.Exec(ctx, `INSERT INTO links(code,url) VALUES('legacy_code','https://example.com'); INSERT INTO clicks(link_code) VALUES('legacy_code')`); err != nil {
		t.Fatal(err)
	}
	if err = e.store.Migrate(ctx, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	if err = e.store.Migrate(ctx, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	var listing struct {
		Items []link.Link `json:"items"`
	}
	expect(t, e.request("GET", "/api/v1/links", e.key, ""), 200, &listing)
	if len(listing.Items) != 1 || !listing.Items[0].Enabled || listing.Items[0].Code != "legacy_code" {
		t.Fatalf("%+v", listing)
	}
	var stats link.Stats
	expect(t, e.request("GET", "/api/v1/links/legacy_code/stats", e.key, ""), 200, &stats)
	if stats.TotalClicks != 1 {
		t.Fatal(stats)
	}
	expect(t, e.request("PATCH", "/api/v1/links/legacy_code", e.key, `{"enabled":false}`), 200, nil)
	expect(t, e.request("GET", "/legacy_code", "", ""), 410, nil)
}
