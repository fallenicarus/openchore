package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

const calendarFeedColumns = `id, label, color, user_id, url, enabled, last_ok_at, last_error`

func (s *Store) ListCalendarFeeds(ctx context.Context) ([]model.CalendarFeed, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+calendarFeedColumns+` FROM calendar_feeds ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	feeds := []model.CalendarFeed{}
	for rows.Next() {
		var f model.CalendarFeed
		if err := rows.Scan(&f.ID, &f.Label, &f.Color, &f.UserID, &f.URL, &f.Enabled, &f.LastOKAt, &f.LastError); err != nil {
			return nil, err
		}
		feeds = append(feeds, f)
	}
	return feeds, rows.Err()
}

// GetCalendarFeed returns nil when there is no such feed.
func (s *Store) GetCalendarFeed(ctx context.Context, id int64) (*model.CalendarFeed, error) {
	var f model.CalendarFeed
	err := s.db.QueryRowContext(ctx, `SELECT `+calendarFeedColumns+` FROM calendar_feeds WHERE id = ?`, id).
		Scan(&f.ID, &f.Label, &f.Color, &f.UserID, &f.URL, &f.Enabled, &f.LastOKAt, &f.LastError)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (s *Store) CreateCalendarFeed(ctx context.Context, f *model.CalendarFeed) error {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO calendar_feeds (label, color, user_id, url, enabled) VALUES (?, ?, ?, ?, ?)`,
		f.Label, f.Color, f.UserID, f.URL, f.Enabled)
	if err != nil {
		return err
	}
	f.ID, err = res.LastInsertId()
	return err
}

// UpdateCalendarFeed saves a feed. resetCache drops what was read from it,
// for when its address changed.
func (s *Store) UpdateCalendarFeed(ctx context.Context, f *model.CalendarFeed, resetCache bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`UPDATE calendar_feeds SET label = ?, color = ?, user_id = ?, url = ?, enabled = ? WHERE id = ?`,
		f.Label, f.Color, f.UserID, f.URL, f.Enabled, f.ID); err != nil {
		return err
	}
	if resetCache {
		if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_events WHERE feed_id = ?`, f.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE calendar_feeds SET last_ok_at = NULL, last_error = '' WHERE id = ?`, f.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteCalendarFeed(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM calendar_feeds WHERE id = ?`, id)
	return err
}

// SaveCalendarEvents replaces a feed's cached events after a good read. It
// does nothing if the feed's address changed while it was being read.
func (s *Store) SaveCalendarEvents(ctx context.Context, feedID int64, url string, events []model.CalendarEvent, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE calendar_feeds SET last_ok_at = ?, last_error = '' WHERE id = ? AND url = ?`, at.UTC(), feedID, url)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_events WHERE feed_id = ?`, feedID); err != nil {
		return err
	}
	for _, e := range events {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO calendar_events (feed_id, title, all_day, start_at, end_at, start_date, end_date) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			feedID, e.Title, e.AllDay, e.Start, e.End, e.StartDate, e.EndDate); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetCalendarError records a failed read; the cached events stay.
func (s *Store) SetCalendarError(ctx context.Context, feedID int64, url, msg string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE calendar_feeds SET last_error = ? WHERE id = ? AND url = ?`, msg, feedID, url)
	return err
}

// ListCalendarEvents returns the events of enabled feeds that touch the days
// from..to (YYYY-MM-DD, inclusive): by day, all-day ones first.
func (s *Store) ListCalendarEvents(ctx context.Context, from, to string) ([]model.CalendarEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.title, e.all_day, e.start_at, e.end_at, e.start_date, e.end_date, f.color, f.user_id
		FROM calendar_events e JOIN calendar_feeds f ON f.id = e.feed_id
		WHERE f.enabled = 1 AND e.start_date <= ? AND e.end_date >= ?
		ORDER BY e.start_date, e.all_day DESC, e.start_at, e.title`, to, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []model.CalendarEvent{}
	for rows.Next() {
		var e model.CalendarEvent
		if err := rows.Scan(&e.Title, &e.AllDay, &e.Start, &e.End, &e.StartDate, &e.EndDate, &e.Color, &e.UserID); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

// ListCalendarViewers says, for everyone, whether their screen shows the
// calendar: parents do and children don't unless set otherwise.
func (s *Store) ListCalendarViewers(ctx context.Context) ([]model.CalendarViewer, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, COALESCE(v.visible, u.role = 'admin')
		FROM users u LEFT JOIN calendar_viewers v ON v.user_id = u.id
		ORDER BY u.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.CalendarViewer{}
	for rows.Next() {
		var v model.CalendarViewer
		if err := rows.Scan(&v.UserID, &v.Visible); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) CalendarVisible(ctx context.Context, userID int64) (bool, error) {
	var visible bool
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(v.visible, u.role = 'admin')
		FROM users u LEFT JOIN calendar_viewers v ON v.user_id = u.id
		WHERE u.id = ?`, userID).Scan(&visible)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return visible, err
}

func (s *Store) SetCalendarVisible(ctx context.Context, userID int64, visible bool) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO calendar_viewers (user_id, visible) VALUES (?, ?) ON CONFLICT(user_id) DO UPDATE SET visible = excluded.visible`,
		userID, visible)
	return err
}
