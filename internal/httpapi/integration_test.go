package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kostya19-dev/shortlink/internal/httpapi"
	"github.com/kostya19-dev/shortlink/internal/link"
	"github.com/kostya19-dev/shortlink/internal/postgres"
)

type environment struct {
	pool    *pgxpool.Pool
	store   *postgres.Store
	handler http.Handler
	key     string
	logger  *slog.Logger
}

func setup(t *testing.T) environment {
	return setupMigrations(t, "../../migrations")
}
func setupMigrations(t *testing.T, directory string) environment {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	base, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(base.Close)
	schema := fmt.Sprintf("shortlink_test_%d", time.Now().UnixNano())
	schemaSQL := pgx.Identifier{schema}.Sanitize()
	if _, err := base.Exec(ctx, "CREATE SCHEMA "+schemaSQL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := base.Exec(ctx, "DROP SCHEMA "+schemaSQL+" CASCADE"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	cfg.MaxConns = 16
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := postgres.New(pool)
	if err := store.Migrate(ctx, directory); err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("test-key", 4)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return environment{pool: pool, store: store, key: key, logger: logger, handler: httpapi.New(link.New(store, "https://short.example"), store, key, logger)}
}

func (e environment) request(method, path, key, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}
	recorder := httptest.NewRecorder()
	e.handler.ServeHTTP(recorder, request)
	return recorder
}

func expect(t *testing.T, response *httptest.ResponseRecorder, status int, target any) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status=%d want %d; body=%s", response.Code, status, response.Body.String())
	}
	if target != nil {
		if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
			t.Fatal(err)
		}
	}
}

func (e environment) create(t *testing.T) link.Link {
	t.Helper()
	var item link.Link
	expect(t, e.request("POST", "/api/v1/links", e.key, `{"url":"https://example.com/path?q=go#part"}`), 201, &item)
	return item
}

func TestLinkLifecycle(t *testing.T) {
	e := setup(t)
	expect(t, e.request("GET", "/healthz", "", ""), 200, nil)
	var empty struct {
		Items []link.Link `json:"items"`
	}
	expect(t, e.request("GET", "/api/v1/links", e.key, ""), 200, &empty)
	if empty.Items == nil || len(empty.Items) != 0 {
		t.Fatalf("empty list=%+v", empty)
	}
	item := e.create(t)
	if len(item.Code) != 11 || item.ShortURL != "https://short.example/"+item.Code || item.CreatedAt.IsZero() {
		t.Fatalf("link=%+v", item)
	}
	head := e.request("HEAD", "/"+item.Code, "", "")
	expect(t, head, 302, nil)
	response := e.request("GET", "/"+item.Code, "", "")
	expect(t, response, 302, nil)
	if response.Header().Get("Location") != item.URL || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("headers=%v", response.Header())
	}
	var stats link.Stats
	path := "/api/v1/links/" + item.Code + "/stats"
	expect(t, e.request("GET", path, e.key, ""), 200, &stats)
	if stats.TotalClicks != 1 || stats.PeriodClicks != 1 || len(stats.Days) != 30 {
		t.Fatalf("stats=%+v", stats)
	}
	e.handler = httpapi.New(link.New(postgres.New(e.pool), "https://short.example"), e.store, e.key, e.logger)
	expect(t, e.request("GET", "/"+item.Code, "", ""), 302, nil)
	expect(t, e.request("GET", path, e.key, ""), 200, &stats)
	if stats.TotalClicks != 2 {
		t.Fatalf("persisted clicks=%d", stats.TotalClicks)
	}
	expect(t, e.request("GET", "/doesnotexst", "", ""), 404, nil)
	expect(t, e.request("GET", "/bad", "", ""), 404, nil)
	expect(t, e.request("GET", "/api/v1/links/doesnotexst/stats", e.key, ""), 404, nil)
}

func TestAuthorizationAndValidation(t *testing.T) {
	e := setup(t)
	for _, request := range []struct{ method, path, body string }{
		{"POST", "/api/v1/links", `{"url":"https://example.com"}`},
		{"GET", "/api/v1/links", ""},
		{"GET", "/api/v1/links/abcdefghijk/stats", ""},
	} {
		for _, key := range []string{"", "wrong-key"} {
			expect(t, e.request(request.method, request.path, key, request.body), 401, nil)
		}
	}
	for _, body := range []string{
		`{}`, `null`, `[]`, `{`, `{"url":"javascript:alert(1)"}`,
		`{"url":"https://example.com","extra":true}`,
		`{"url":"https://example.com"} {}`,
		`{"url":"https://example.com","expires_at":"2000-01-01T00:00:00Z"}`,
		`{"url":"https://example.com","expires_at":"tomorrow"}`,
		`{"url":"https://example.com/` + strings.Repeat("x", 2048) + `"}`,
	} {
		expect(t, e.request("POST", "/api/v1/links", e.key, body), 400, nil)
	}
	expect(t, e.request("POST", "/api/v1/links", e.key, `{"url":"`+strings.Repeat("x", 9000)+`"}`), 413, nil)
	expect(t, e.request("POST", "/api/v1/links", e.key, ""), 415, nil)
	for _, query := range []string{"?limit=0", "?limit=101", "?offset=-1", "?offset=1000001", "?limit=bad"} {
		expect(t, e.request("GET", "/api/v1/links"+query, e.key, ""), 400, nil)
	}
	item := e.create(t)
	for _, query := range []string{
		"?from=bad", "?until=bad", "?from=2026-01-02&until=2026-01-01",
		"?from=2026-01-01&until=2026-01-01", "?from=2020-01-01&until=2026-01-01",
	} {
		expect(t, e.request("GET", "/api/v1/links/"+item.Code+"/stats"+query, e.key, ""), 400, nil)
	}
}

func TestExpiryAndDuplicateCode(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	expiry := time.Now().UTC().Add(time.Hour)
	input := link.Input{URL: "https://example.com", ExpiresAt: &expiry}
	item, err := e.store.Create(ctx, "expiry_code", input)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.store.Create(ctx, item.Code, input)
	if !errors.Is(err, link.ErrCodeTaken) {
		t.Fatalf("duplicate err=%v", err)
	}
	expect(t, e.request("GET", "/"+item.Code, "", ""), 302, nil)
	_, err = e.pool.Exec(ctx, `UPDATE links SET created_at=now()-interval '2 days',expires_at=now()-interval '1 day' WHERE code=$1`, item.Code)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, e.request("GET", "/"+item.Code, "", ""), 410, nil)
	expect(t, e.request("HEAD", "/"+item.Code, "", ""), 410, nil)
	var stats link.Stats
	expect(t, e.request("GET", "/api/v1/links/"+item.Code+"/stats", e.key, ""), 200, &stats)
	if stats.TotalClicks != 1 {
		t.Fatalf("expired requests counted: %+v", stats)
	}
}

func TestConcurrentRedirects(t *testing.T) {
	e := setup(t)
	item := e.create(t)
	var wg sync.WaitGroup
	var failed atomic.Int64
	for range 64 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if e.request("GET", "/"+item.Code, "", "").Code != 302 {
				failed.Add(1)
			}
		}()
	}
	wg.Wait()
	if failed.Load() != 0 {
		t.Fatalf("failed requests=%d", failed.Load())
	}
	var stats link.Stats
	expect(t, e.request("GET", "/api/v1/links/"+item.Code+"/stats", e.key, ""), 200, &stats)
	if stats.TotalClicks != 64 || stats.PeriodClicks != 64 {
		t.Fatalf("stats=%+v", stats)
	}
}

func TestStatisticsUTCBoundaries(t *testing.T) {
	e := setup(t)
	item := e.create(t)
	for _, timestamp := range []string{
		"2026-10-09T23:59:59Z", "2026-10-10T00:00:00Z", "2026-10-11T02:59:59+03:00",
		"2026-10-12T12:00:00Z", "2026-10-13T00:00:00Z",
	} {
		at, err := time.Parse(time.RFC3339, timestamp)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = e.pool.Exec(context.Background(), "INSERT INTO clicks (link_code,occurred_at) VALUES ($1,$2)", item.Code, at); err != nil {
			t.Fatal(err)
		}
	}
	var stats link.Stats
	expect(t, e.request("GET", "/api/v1/links/"+item.Code+"/stats?from=2026-10-10&until=2026-10-13", e.key, ""), 200, &stats)
	if stats.TotalClicks != 5 || stats.PeriodClicks != 3 || len(stats.Days) != 3 || stats.Days[0].Clicks != 2 || stats.Days[1].Clicks != 0 || stats.Days[2].Clicks != 1 {
		t.Fatalf("stats=%+v", stats)
	}
}

func TestPagination(t *testing.T) {
	e := setup(t)
	for range 3 {
		e.create(t)
	}
	var first, second struct {
		Items []link.Link `json:"items"`
	}
	expect(t, e.request("GET", "/api/v1/links?limit=2", e.key, ""), 200, &first)
	expect(t, e.request("GET", "/api/v1/links?limit=2&offset=2", e.key, ""), 200, &second)
	if len(first.Items) != 2 || len(second.Items) != 1 || first.Items[0].Code == second.Items[0].Code || first.Items[1].Code == second.Items[0].Code {
		t.Fatalf("pages=%+v %+v", first, second)
	}
}

func TestMigrationsAreRepeatableAndChecked(t *testing.T) {
	e := setup(t)
	if err := e.store.Migrate(context.Background(), "../../migrations"); err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	data, err := os.ReadFile("../../migrations/001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "001_init.sql"), append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.store.Migrate(context.Background(), directory); err == nil || !strings.Contains(err.Error(), "has changed") {
		t.Fatalf("expected checksum error, got %v", err)
	}
}
