package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

var (
	ErrHolidayNotFound = errors.New("holiday not found")
	ErrHolidayOver     = errors.New("that holiday is over")
)

// HolidayOverlapError: someone would be in two holidays on the same day.
type HolidayOverlapError struct{ Name string }

func (e *HolidayOverlapError) Error() string {
	return fmt.Sprintf("these days overlap with %q for the same people", e.Name)
}

// holidayDay is what a holiday does to one person's day.
type holidayDay struct {
	name        string // "" when no holiday applies
	noPenalties bool
	swap        bool // the weekly chores come from another day
	id          int64
	weekday     int // the day whose weekly chores are due
	// keepTicked: a holiday changes, or may just have changed, which weekly
	// chores this day has. Chores ticked before that still belong to it.
	keepTicked bool
}

type holidaySpan struct {
	id                     int64
	name, start, end       string
	useDay                 string
	noPenalties, cancelled bool
}

// holidaySpans are a person's holidays that touch from..to, including one
// that ended the day before.
func (s *Store) holidaySpans(ctx context.Context, userID int64, from, to string) ([]holidaySpan, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT h.id, h.name, h.start_date, h.end_date, h.use_day, h.no_penalties, h.cancelled
		FROM holidays h
		WHERE h.start_date <= ? AND date(h.end_date, '+1 day') >= ?
		  AND (h.everyone = 1 OR EXISTS (SELECT 1 FROM holiday_users hu WHERE hu.holiday_id = h.id AND hu.user_id = ?))`,
		to, from, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []holidaySpan
	for rows.Next() {
		var h holidaySpan
		if err := rows.Scan(&h.id, &h.name, &h.start, &h.end, &h.useDay, &h.noPenalties, &h.cancelled); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func holidayFor(spans []holidaySpan, day time.Time) holidayDay {
	date := day.Format(model.DateFormat)
	out := holidayDay{weekday: int(day.Weekday())}
	for _, h := range spans {
		if date < h.start {
			continue
		}
		if h.cancelled || date > h.end {
			if date <= nextDay(h.end) {
				out.keepTicked = true
			}
			continue
		}
		out.keepTicked = true
		out.id, out.name, out.noPenalties = h.id, h.name, h.noPenalties
		if wd := day.Weekday(); wd != time.Saturday && wd != time.Sunday {
			out.swap = true
			out.weekday = int(time.Saturday)
			if h.useDay == model.HolidaySunday {
				out.weekday = int(time.Sunday)
			}
		}
	}
	return out
}

func nextDay(date string) string {
	t, err := time.Parse(model.DateFormat, date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, 1).Format(model.DateFormat)
}

// dropTicked leaves out a weekly chore that is due because of a holiday
// change when the same chore was already ticked that day under its earlier
// schedule, so nobody has to do it (or is paid for it) twice.
func dropTicked(chores []model.ScheduledChore, ticked map[int64]bool) []model.ScheduledChore {
	if len(ticked) == 0 {
		return chores
	}
	drop := map[int64]bool{} // schedule ids
	for _, k := range chores {
		if !ticked[k.ScheduleID] {
			continue
		}
		// One for one: the same time of day if there is one.
		var pick int64
		for _, c := range chores {
			if c.ChoreID != k.ChoreID || c.Completed || ticked[c.ScheduleID] || drop[c.ScheduleID] {
				continue
			}
			if deref(c.AvailableAt) == deref(k.AvailableAt) {
				pick = c.ScheduleID
				break
			}
			if pick == 0 {
				pick = c.ScheduleID
			}
		}
		if pick != 0 {
			drop[pick] = true
		}
	}
	kept := chores[:0]
	for _, c := range chores {
		if !drop[c.ScheduleID] {
			kept = append(kept, c)
		}
	}
	return kept
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// waivePenalties takes the costs of a missed or late chore off, for a day in
// a "No penalties" holiday. A chore that locks after its due time still does.
func waivePenalties(sc *model.ScheduledChore) {
	sc.NoPenalties = true
	sc.MissedPenaltyValue = 0
	sc.ExpiryPenaltyValue = 0
	if sc.ExpiryPenalty != model.ExpiryBlock {
		sc.Expired = false
	}
}

// PenaltiesWaived reports whether a person's day is in a holiday with
// penalties off.
func (s *Store) PenaltiesWaived(ctx context.Context, userID int64, date string) (bool, error) {
	day, err := time.Parse(model.DateFormat, date)
	if err != nil {
		return false, err
	}
	spans, err := s.holidaySpans(ctx, userID, date, date)
	if err != nil {
		return false, err
	}
	return holidayFor(spans, day).noPenalties, nil
}

// ListHolidays returns the holidays that aren't over before from.
func (s *Store) ListHolidays(ctx context.Context, from string) ([]model.Holiday, error) {
	return s.queryHolidays(ctx, `WHERE cancelled = 0 AND end_date >= ? ORDER BY start_date, id`, from)
}

func (s *Store) GetHoliday(ctx context.Context, id int64) (*model.Holiday, error) {
	hs, err := s.queryHolidays(ctx, `WHERE cancelled = 0 AND id = ?`, id)
	if err != nil || len(hs) == 0 {
		return nil, err
	}
	return &hs[0], nil
}

func (s *Store) queryHolidays(ctx context.Context, where string, args ...any) ([]model.Holiday, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, start_date, end_date, use_day, no_penalties, everyone FROM holidays `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Holiday{}
	for rows.Next() {
		var h model.Holiday
		if err := rows.Scan(&h.ID, &h.Name, &h.StartDate, &h.EndDate, &h.UseDay, &h.NoPenalties, &h.Everyone); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close() // single connection: free it for the lists below
	for i := range out {
		if out[i].UserIDs, err = s.holidayIDs(ctx, `SELECT user_id FROM holiday_users WHERE holiday_id = ? ORDER BY user_id`, out[i].ID); err != nil {
			return nil, err
		}
		if out[i].SkipChoreIDs, err = s.holidayIDs(ctx, `SELECT chore_id FROM holiday_skipped_chores WHERE holiday_id = ? ORDER BY chore_id`, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) holidayIDs(ctx context.Context, q string, id int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, q, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SaveHoliday adds a holiday (ID 0) or replaces one, and sets its new ID.
// Finished days keep the holiday they had: replacing one that has begun
// closes it (closeHolidayTx) and starts the new version today.
func (s *Store) SaveHoliday(ctx context.Context, h *model.Holiday, today string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if h.ID != 0 {
		if err := closeHolidayTx(ctx, tx, h.ID, today); err != nil {
			return err
		}
		h.StartDate = max(h.StartDate, today)
	}

	res, err := tx.ExecContext(ctx,
		`INSERT INTO holidays (name, start_date, end_date, use_day, no_penalties, everyone) VALUES (?, ?, ?, ?, ?, ?)`,
		h.Name, h.StartDate, h.EndDate, h.UseDay, h.NoPenalties, h.Everyone)
	if err != nil {
		return err
	}
	if h.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	if !h.Everyone {
		for _, uid := range h.UserIDs {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO holiday_users (holiday_id, user_id) VALUES (?, ?)`, h.ID, uid); err != nil {
				return err
			}
		}
	}
	for _, cid := range h.SkipChoreIDs {
		// A chore deleted meanwhile is simply left out.
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO holiday_skipped_chores (holiday_id, chore_id) SELECT ?, id FROM chores WHERE id = ?`, h.ID, cid); err != nil {
			return err
		}
	}

	var other string
	err = tx.QueryRowContext(ctx, `
		SELECT o.name FROM holidays o JOIN holidays n ON n.id = ?
		WHERE o.id != n.id AND o.cancelled = 0 AND o.start_date <= n.end_date AND o.end_date >= n.start_date
		  AND (o.everyone = 1 OR n.everyone = 1 OR EXISTS (
			SELECT 1 FROM holiday_users a JOIN holiday_users b ON b.user_id = a.user_id
			WHERE a.holiday_id = o.id AND b.holiday_id = n.id))
		LIMIT 1`, h.ID).Scan(&other)
	if err == nil {
		return &HolidayOverlapError{Name: other}
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return tx.Commit()
}

// EndHoliday stops a holiday: one still to come is removed, one that has
// begun no longer applies from today on.
func (s *Store) EndHoliday(ctx context.Context, id int64, today string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := closeHolidayTx(ctx, tx, id, today); err != nil {
		return err
	}
	return tx.Commit()
}

func closeHolidayTx(ctx context.Context, tx *sql.Tx, id int64, today string) error {
	var start, end string
	err := tx.QueryRowContext(ctx, `SELECT start_date, end_date FROM holidays WHERE id = ? AND cancelled = 0`, id).Scan(&start, &end)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrHolidayNotFound
	}
	if err != nil {
		return err
	}
	switch {
	case end < today:
		return ErrHolidayOver
	case start > today:
		_, err = tx.ExecContext(ctx, `DELETE FROM holidays WHERE id = ?`, id)
	case start == today:
		_, err = tx.ExecContext(ctx, `UPDATE holidays SET cancelled = 1, end_date = start_date WHERE id = ?`, id)
	default:
		_, err = tx.ExecContext(ctx, `UPDATE holidays SET end_date = date(?, '-1 day') WHERE id = ?`, today, id)
	}
	return err
}
