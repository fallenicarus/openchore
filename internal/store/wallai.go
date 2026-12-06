package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/liftedkilt/openchore/internal/model"
)

// PutWallDaily saves (or replaces) one day's text of a kind.
func (s *Store) PutWallDaily(ctx context.Context, kind, subject, day, payload, source string, tokens int) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO wall_daily (kind, subject, day, payload, source, tokens) VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(kind, subject, day) DO UPDATE SET payload = excluded.payload, source = excluded.source, tokens = excluded.tokens, created_at = CURRENT_TIMESTAMP`,
		kind, subject, day, payload, source, tokens)
	return err
}

// GetWallDaily returns a day's text; ok is false when none was written.
func (s *Store) GetWallDaily(ctx context.Context, kind, subject, day string) (row model.WallDailyRow, ok bool, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT payload, source, tokens, created_at FROM wall_daily WHERE kind = ? AND subject = ? AND day = ?`,
		kind, subject, day).Scan(&row.Payload, &row.Source, &row.Tokens, &row.CreatedAt)
	if err == sql.ErrNoRows {
		return row, false, nil
	}
	return row, err == nil, err
}

// DeleteWallDaily removes one day's text (a failed rewrite must not leave
// yesterday's behind).
func (s *Store) DeleteWallDaily(ctx context.Context, kind, subject, day string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM wall_daily WHERE kind = ? AND subject = ? AND day = ?`, kind, subject, day)
	return err
}

// DeleteWallKindDay removes every subject's text of a kind for a day.
func (s *Store) DeleteWallKindDay(ctx context.Context, kind, day string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM wall_daily WHERE kind = ? AND day = ?`, kind, day)
	return err
}

// PruneWallDaily drops text from before the given day.
func (s *Store) PruneWallDaily(ctx context.Context, before string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM wall_daily WHERE day < ?`, before)
	return err
}

func wallItem(item string) string { return strings.ToLower(strings.TrimSpace(item)) }

// AddWallHistory records that an item was shown. It reports false when it
// had been shown before.
func (s *Store) AddWallHistory(ctx context.Context, kind, item, day string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO wall_history (kind, item, used_on) VALUES (?, ?, ?)`, kind, wallItem(item), day)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// WallHistoryHas reports whether an item was shown before.
func (s *Store) WallHistoryHas(ctx context.Context, kind, item string) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM wall_history WHERE kind = ? AND item = ?`, kind, wallItem(item)).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// RecentWallHistory is the latest items shown, newest first.
func (s *Store) RecentWallHistory(ctx context.Context, kind string, n int) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT item FROM wall_history WHERE kind = ? ORDER BY used_on DESC, rowid DESC LIMIT ?`, kind, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var it string
		if err := rows.Scan(&it); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ClearWallHistory forgets what was shown of a kind (the bundled list ran out).
func (s *Store) ClearWallHistory(ctx context.Context, kind string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM wall_history WHERE kind = ?`, kind)
	return err
}
