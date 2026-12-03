package link

import (
	"errors"
	"time"
)

var (
	ErrInvalid        = errors.New("invalid input")
	ErrNotFound       = errors.New("link not found")
	ErrDisabled       = errors.New("link is disabled")
	ErrExpired        = errors.New("link has expired")
	ErrCodeTaken      = errors.New("code already exists")
	ErrCodeGeneration = errors.New("could not generate a unique code")
)

type Link struct {
	Enabled   bool       `json:"enabled"`
	Code      string     `json:"code"`
	URL       string     `json:"url"`
	Clicks    int64      `json:"clicks"`
	ShortURL  string     `json:"short_url"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type Input struct {
	URL       string     `json:"url"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type Page struct {
	Limit  int
	Offset int
	// Enabled limits the list to enabled or disabled links when set.
	Enabled *bool
}

type Period struct {
	From  time.Time
	Until time.Time
}

// Click describes a counted redirect.
type Click struct {
	Referrer string
}

type Referrer struct {
	Host   string `json:"host"`
	Clicks int64  `json:"clicks"`
}

type Day struct {
	Date   string `json:"date"`
	Clicks int64  `json:"clicks"`
}

type Stats struct {
	Code         string `json:"code"`
	From         string `json:"from"`
	Until        string `json:"until"`
	TotalClicks  int64  `json:"total_clicks"`
	PeriodClicks int64  `json:"period_clicks"`
	Days         []Day  `json:"days"`
	// Referrers lists the top referring hosts for the period; an empty host
	// means a direct visit.
	Referrers []Referrer `json:"referrers"`
}
