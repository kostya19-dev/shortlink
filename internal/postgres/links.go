package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kostya19-dev/shortlink/internal/link"
)

const clickCount = "(SELECT count(*) FROM clicks WHERE link_code = links.code)"

func (s *Store) Create(ctx context.Context, code string, input link.Input) (link.Link, error) {
	var item link.Link
	err := s.pool.QueryRow(ctx, `
        INSERT INTO links (code, url, expires_at)
        SELECT $1, $2, $3::timestamptz
        WHERE $3::timestamptz IS NULL OR $3::timestamptz > statement_timestamp()
        RETURNING code, url, created_at, expires_at, enabled`, code, input.URL, input.ExpiresAt).
		Scan(&item.Code, &item.URL, &item.CreatedAt, &item.ExpiresAt, &item.Enabled)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "links_pkey" {
		return link.Link{}, link.ErrCodeTaken
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return link.Link{}, fmt.Errorf("%w: expires_at must be in the future", link.ErrInvalid)
	}
	return item, err
}

func (s *Store) List(ctx context.Context, page link.Page) ([]link.Link, error) {
	rows, err := s.pool.Query(ctx, `
        SELECT code, url, created_at, expires_at, enabled, `+clickCount+` FROM links
        WHERE $3::boolean IS NULL OR enabled = $3
        ORDER BY created_at DESC, code DESC LIMIT $1 OFFSET $2`, page.Limit, page.Offset, page.Enabled)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]link.Link, 0, page.Limit)
	for rows.Next() {
		var item link.Link
		if err := rows.Scan(&item.Code, &item.URL, &item.CreatedAt, &item.ExpiresAt, &item.Enabled, &item.Clicks); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) Resolve(ctx context.Context, code string, click *link.Click) (string, error) {
	var referrer string
	if click != nil {
		referrer = click.Referrer
	}
	var target string
	var expired, enabled bool
	err := s.pool.QueryRow(ctx, `
        WITH target AS (
            SELECT url, expires_at IS NOT NULL AND expires_at <= clock_timestamp() AS expired, enabled
            FROM links WHERE code = $1 FOR SHARE
        ), click AS (
            INSERT INTO clicks (link_code, referrer)
            SELECT $1, $2 FROM target WHERE $3::boolean AND enabled AND NOT expired
        )
        SELECT url, expired, enabled FROM target`, code, referrer, click != nil).Scan(&target, &expired, &enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", link.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if !enabled {
		return "", link.ErrDisabled
	}
	if expired {
		return "", link.ErrExpired
	}
	return target, nil
}

func (s *Store) SetEnabled(ctx context.Context, code string, enabled bool) (link.Link, error) {
	var item link.Link
	err := s.pool.QueryRow(ctx, `UPDATE links SET enabled=$2 WHERE code=$1
 RETURNING code,url,created_at,expires_at,enabled,`+clickCount, code, enabled).
		Scan(&item.Code, &item.URL, &item.CreatedAt, &item.ExpiresAt, &item.Enabled, &item.Clicks)
	if errors.Is(err, pgx.ErrNoRows) {
		return link.Link{}, link.ErrNotFound
	}
	return item, err
}

func (s *Store) Get(ctx context.Context, code string) (link.Link, error) {
	var item link.Link
	err := s.pool.QueryRow(ctx, "SELECT code, url, created_at, expires_at, enabled, "+clickCount+" FROM links WHERE code = $1", code).
		Scan(&item.Code, &item.URL, &item.CreatedAt, &item.ExpiresAt, &item.Enabled, &item.Clicks)
	if errors.Is(err, pgx.ErrNoRows) {
		return link.Link{}, link.ErrNotFound
	}
	return item, err
}

func (s *Store) Delete(ctx context.Context, code string) error {
	result, err := s.pool.Exec(ctx, "DELETE FROM links WHERE code = $1", code)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return link.ErrNotFound
	}
	return nil
}

func (s *Store) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	result, err := s.pool.Exec(ctx, "DELETE FROM links WHERE expires_at < $1", before)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}
