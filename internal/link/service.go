package link

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type Repository interface {
	SetEnabled(context.Context, string, bool) (Link, error)
	Create(context.Context, string, Input) (Link, error)
	Get(context.Context, string) (Link, error)
	Delete(context.Context, string) error
	DeleteExpired(context.Context, time.Time) (int64, error)
	List(context.Context, Page) ([]Link, error)
	Resolve(context.Context, string, *Click) (string, error)
	Stats(context.Context, string, Period) (Stats, error)
}

type Service struct {
	repo         Repository
	baseURL      string
	generateCode func() (string, error)
}

func New(repo Repository, baseURL string) *Service {
	return &Service{repo: repo, baseURL: strings.TrimRight(baseURL, "/"), generateCode: newCode}
}

func newCode() (string, error) {
	var data [8]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data[:]), nil
}

func ValidateURL(raw string) error {
	if len(raw) == 0 || len(raw) > 2048 || strings.ContainsFunc(raw, func(r rune) bool {
		return unicode.IsControl(r) || unicode.IsSpace(r) || r == '\\'
	}) {
		return fmt.Errorf("%w: URL must contain 1 to 2048 bytes without whitespace or backslashes", ErrInvalid)
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Hostname() == "" || parsed.User != nil || parsed.Opaque != "" {
		return fmt.Errorf("%w: an absolute HTTP or HTTPS URL without credentials is required", ErrInvalid)
	}
	if port := parsed.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return fmt.Errorf("%w: invalid URL port", ErrInvalid)
		}
	} else if strings.HasSuffix(parsed.Host, ":") {
		return fmt.Errorf("%w: invalid URL port", ErrInvalid)
	}
	return nil
}

func validCode(code string) bool {
	if len(code) != 11 {
		return false
	}
	for _, c := range code {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func (s *Service) Create(ctx context.Context, input Input) (Link, error) {
	if err := ValidateURL(input.URL); err != nil {
		return Link{}, err
	}
	if input.ExpiresAt != nil && (!input.ExpiresAt.After(time.Now()) || input.ExpiresAt.Year() > 9999) {
		return Link{}, fmt.Errorf("%w: expires_at must be in the future", ErrInvalid)
	}
	for range 5 {
		code, err := s.generateCode()
		if err != nil {
			return Link{}, fmt.Errorf("generate code: %w", err)
		}
		item, err := s.repo.Create(ctx, code, input)
		if errors.Is(err, ErrCodeTaken) {
			continue
		}
		if err != nil {
			return Link{}, err
		}
		item.ShortURL = s.baseURL + "/" + item.Code
		return item, nil
	}
	return Link{}, ErrCodeGeneration
}

func (s *Service) List(ctx context.Context, page Page) ([]Link, error) {
	if page.Limit < 1 || page.Limit > 100 || page.Offset < 0 || page.Offset > 1000000 {
		return nil, fmt.Errorf("%w: invalid pagination", ErrInvalid)
	}
	items, err := s.repo.List(ctx, page)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].ShortURL = s.baseURL + "/" + items[i].Code
	}
	return items, nil
}

// Resolve returns the target URL. A non-nil click is recorded in statistics.
func (s *Service) Resolve(ctx context.Context, code string, click *Click) (string, error) {
	if !validCode(code) {
		return "", ErrNotFound
	}
	if click != nil {
		click = &Click{Referrer: referrerHost(click.Referrer)}
	}
	return s.repo.Resolve(ctx, code, click)
}

// referrerHost keeps only the host of the Referer header: full URLs may carry
// personal data in paths and query strings.
func referrerHost(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	if len(host) > 253 {
		return ""
	}
	return host
}

func (s *Service) Stats(ctx context.Context, code string, period Period) (Stats, error) {
	if !validCode(code) {
		return Stats{}, ErrNotFound
	}
	if !period.Until.After(period.From) || period.Until.Sub(period.From) > 366*24*time.Hour {
		return Stats{}, fmt.Errorf("%w: date range must be between 1 and 366 days", ErrInvalid)
	}
	stats, err := s.repo.Stats(ctx, code, period)
	if err != nil {
		return Stats{}, err
	}
	counts := make(map[string]int64, len(stats.Days))
	for _, day := range stats.Days {
		counts[day.Date] = day.Clicks
	}
	stats.Code = code
	stats.From = period.From.Format(time.DateOnly)
	stats.Until = period.Until.Format(time.DateOnly)
	stats.Days = make([]Day, 0, int(period.Until.Sub(period.From)/(24*time.Hour)))
	for day := period.From; day.Before(period.Until); day = day.AddDate(0, 0, 1) {
		date := day.Format(time.DateOnly)
		stats.Days = append(stats.Days, Day{Date: date, Clicks: counts[date]})
		stats.PeriodClicks += counts[date]
	}
	if stats.Referrers == nil {
		stats.Referrers = []Referrer{}
	}
	return stats, nil
}

func (s *Service) SetEnabled(ctx context.Context, code string, enabled bool) (Link, error) {
	if !validCode(code) {
		return Link{}, ErrNotFound
	}
	item, err := s.repo.SetEnabled(ctx, code, enabled)
	if err != nil {
		return Link{}, err
	}
	item.ShortURL = s.baseURL + "/" + item.Code
	return item, nil
}

func (s *Service) Get(ctx context.Context, code string) (Link, error) {
	if !validCode(code) {
		return Link{}, ErrNotFound
	}
	item, err := s.repo.Get(ctx, code)
	if err != nil {
		return Link{}, err
	}
	item.ShortURL = s.baseURL + "/" + item.Code
	return item, nil
}

// Delete removes the link together with its click history.
func (s *Service) Delete(ctx context.Context, code string) error {
	if !validCode(code) {
		return ErrNotFound
	}
	return s.repo.Delete(ctx, code)
}

// PurgeExpired removes links that expired more than retention ago. Until then
// expired links keep answering 410 and their statistics stay available.
func (s *Service) PurgeExpired(ctx context.Context, retention time.Duration) (int64, error) {
	return s.repo.DeleteExpired(ctx, time.Now().Add(-retention))
}
