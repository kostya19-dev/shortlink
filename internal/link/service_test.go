package link

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestValidateURL(t *testing.T) {
	for _, raw := range []string{
		"https://example.com", "http://localhost:8080/path?q=value#fragment",
		"https://example.com/a%20b", "http://[::1]:8080/", "https://example.com/?next=%2Fpath",
	} {
		if err := ValidateURL(raw); err != nil {
			t.Errorf("%q: %v", raw, err)
		}
	}
	for _, raw := range []string{
		"", "/relative", "//example.com", "javascript:alert(1)", "ftp://example.com",
		"https://", "https://user:password@example.com", "https://example.com/a b",
		"https://example.com/\nLocation: evil", "https://example.com\\evil",
		"https://example.com:%s", "https://example.com:0", "https://example.com:65536", "https://example.com:", "https://example.com/" + strings.Repeat("a", 2048),
	} {
		if err := ValidateURL(raw); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: expected invalid URL, got %v", raw, err)
		}
	}
}

type createRepository struct {
	Repository
	create func(context.Context, string, Input) (Link, error)
}

func (r createRepository) Create(ctx context.Context, code string, input Input) (Link, error) {
	return r.create(ctx, code, input)
}

func TestCreateRetriesCollision(t *testing.T) {
	calls := 0
	repo := createRepository{create: func(ctx context.Context, code string, input Input) (Link, error) {
		calls++
		if calls == 1 {
			return Link{}, ErrCodeTaken
		}
		if code != "second_code" {
			t.Fatalf("code = %q", code)
		}
		return Link{Code: code, URL: input.URL}, nil
	}}
	service := New(repo, "https://short.example")
	generated := 0
	service.generateCode = func() (string, error) {
		generated++
		if generated == 1 {
			return "first__code", nil
		}
		return "second_code", nil
	}
	item, err := service.Create(context.Background(), Input{URL: "https://example.com"})
	if err != nil || calls != 2 || item.ShortURL != "https://short.example/second_code" {
		t.Fatalf("item=%+v calls=%d err=%v", item, calls, err)
	}
}

func TestCreateCollisionLimitAndStorageErrors(t *testing.T) {
	storageErr := errors.New("storage unavailable")
	for _, test := range []struct {
		name    string
		failure error
		want    error
		calls   int
	}{
		{"collision limit", ErrCodeTaken, ErrCodeGeneration, 5},
		{"storage error", storageErr, storageErr, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			repo := createRepository{create: func(context.Context, string, Input) (Link, error) { calls++; return Link{}, test.failure }}
			_, err := New(repo, "https://short.example").Create(context.Background(), Input{URL: "https://example.com"})
			if !errors.Is(err, test.want) || calls != test.calls {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestCreateRejectsExpiredInput(t *testing.T) {
	past := time.Now().Add(-time.Minute)
	_, err := New(nil, "https://short.example").Create(context.Background(), Input{URL: "https://example.com", ExpiresAt: &past})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("err=%v", err)
	}
}

func TestReferrerHost(t *testing.T) {
	for raw, want := range map[string]string{
		"https://News.Example.com/article?id=1": "news.example.com",
		"http://localhost:3000/":                "localhost",
		"":                                      "",
		"android-app://com.example":             "",
		"not a url":                             "",
	} {
		if got := referrerHost(raw); got != want {
			t.Errorf("%q: got %q, want %q", raw, got, want)
		}
	}
}
