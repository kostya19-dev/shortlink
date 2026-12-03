package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/kostya19-dev/shortlink/internal/link"
)

func (s *Store) Stats(ctx context.Context, code string, period link.Period) (link.Stats, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return link.Stats{}, err
	}
	defer tx.Rollback(context.Background())
	var stats link.Stats
	err = tx.QueryRow(ctx, `
        SELECT l.code, count(c.id)
        FROM links l LEFT JOIN clicks c ON c.link_code = l.code
        WHERE l.code = $1 GROUP BY l.code`, code).Scan(&stats.Code, &stats.TotalClicks)
	if errors.Is(err, pgx.ErrNoRows) {
		return link.Stats{}, link.ErrNotFound
	}
	if err != nil {
		return link.Stats{}, err
	}
	rows, err := tx.Query(ctx, `
        SELECT to_char(occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD'), count(*)
        FROM clicks WHERE link_code = $1 AND occurred_at >= $2 AND occurred_at < $3
        GROUP BY 1 ORDER BY 1`, code, period.From, period.Until)
	if err != nil {
		return link.Stats{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var day link.Day
		if err := rows.Scan(&day.Date, &day.Clicks); err != nil {
			return link.Stats{}, err
		}
		stats.Days = append(stats.Days, day)
	}
	if err := rows.Err(); err != nil {
		return link.Stats{}, err
	}
	rows, err = tx.Query(ctx, `
        SELECT referrer, count(*)
        FROM clicks WHERE link_code = $1 AND occurred_at >= $2 AND occurred_at < $3
        GROUP BY referrer ORDER BY count(*) DESC, referrer LIMIT 10`, code, period.From, period.Until)
	if err != nil {
		return link.Stats{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var referrer link.Referrer
		if err := rows.Scan(&referrer.Host, &referrer.Clicks); err != nil {
			return link.Stats{}, err
		}
		stats.Referrers = append(stats.Referrers, referrer)
	}
	if err := rows.Err(); err != nil {
		return link.Stats{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return link.Stats{}, err
	}
	return stats, nil
}
