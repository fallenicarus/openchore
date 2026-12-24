package store

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

// SettingStreakBonusFrom is the day streak milestones started paying
// (migration 042). A milestone reached before it is never paid.
const SettingStreakBonusFrom = "streak_bonus_from"

// A streak is followed back at most maxStreakDays, or past this many days in
// a row with nothing due.
const (
	maxStreakDays = 3650
	maxFreeDays   = 365
)

// streakRun is the run of complete days that leads up to today. Days with no
// Must do or Every day chore, and no-penalty holidays with something missed,
// are skipped: they neither count nor break it.
type streakRun struct {
	days []streakDay // oldest first
	// after is the missed day (or the day before any chore) that bounds the
	// run. The first complete day can move when a schedule is deleted; this
	// is what tells one streak from the next.
	after string
}

type streakDay struct {
	date string
	// signedOff is false while one of the day's chores waits for a parent.
	// The day counts for the streak, but not yet for a bonus.
	signedOff bool
}

// dayState is how one day counts for a streak.
type dayState int

const (
	dayFree    dayState = iota // nothing due (or nothing held against them)
	dayBroken                  // something due wasn't done
	dayWaiting                 // all done, some still waiting for a parent
	dayDone                    // all done and signed off
)

func (s *Store) streakDayState(ctx context.Context, userID int64, day time.Time) (dayState, error) {
	chores, err := s.GetScheduledChoresForUser(ctx, userID, []string{day.Format(model.DateFormat)}, day)
	if err != nil {
		return dayFree, err
	}
	state := dayFree
	waived := false
	for _, c := range chores {
		if !model.CountsTowardDay(c.Category) {
			continue
		}
		if !c.IsDone() {
			if c.NoPenalties {
				waived = true
				continue
			}
			return dayBroken, nil
		}
		if !c.IsSignedOff() {
			state = dayWaiting
		} else if state == dayFree {
			state = dayDone
		}
	}
	if waived {
		// Missed on a no-penalty holiday: neither counts nor breaks.
		return dayFree, nil
	}
	return state, nil
}

// currentStreak walks back from today. Today itself may still be unfinished
// without ending the run.
func (s *Store) currentStreak(ctx context.Context, userID int64, today string) (streakRun, error) {
	var run streakRun
	now, err := time.Parse(model.DateFormat, today)
	if err != nil {
		return run, err
	}
	first, err := s.firstScheduleDate(ctx, userID)
	if err != nil || first == "" {
		return run, err
	}
	free := 0
	for i := 0; i < maxStreakDays && free < maxFreeDays; i++ {
		d := now.AddDate(0, 0, -i)
		date := d.Format(model.DateFormat)
		run.after = date
		if date < first {
			break
		}
		state, err := s.streakDayState(ctx, userID, d)
		if err != nil {
			return run, err
		}
		if state == dayFree {
			free++
			continue
		}
		free = 0
		if state == dayBroken {
			if i == 0 {
				continue // today isn't over yet
			}
			break
		}
		run.days = append(run.days, streakDay{date: date, signedOff: state == dayDone})
	}
	for i, j := 0, len(run.days)-1; i < j; i, j = i+1, j-1 {
		run.days[i], run.days[j] = run.days[j], run.days[i]
	}
	return run, nil
}

// firstScheduleDate is a day no chore of this person was due before, or ""
// if they have none.
func (s *Store) firstScheduleDate(ctx context.Context, userID int64) (string, error) {
	var first sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT MIN(MIN(date(created_at, 'localtime'),
		                COALESCE(date(start_date), '9999-12-31'),
		                COALESCE(date(specific_date), '9999-12-31'),
		                COALESCE(date(recurrence_start), '9999-12-31')))
		 FROM chore_schedules WHERE assigned_to = ?`, userID).Scan(&first)
	return first.String, err
}

// RecalculateStreak recounts a person's streak as of today, which must be
// the real current day also when an earlier day's chore changed. A paused
// person's streak is left as it is.
func (s *Store) RecalculateStreak(ctx context.Context, userID int64, today string) error {
	_, err := s.recountStreak(ctx, userID, today)
	return err
}

// recountStreak recounts and saves the streak, and returns the run (empty
// for a paused person).
func (s *Store) recountStreak(ctx context.Context, userID int64, today string) (streakRun, error) {
	var paused bool
	if err := s.db.QueryRowContext(ctx, `SELECT paused FROM users WHERE id = ?`, userID).Scan(&paused); err != nil {
		if err == sql.ErrNoRows {
			err = nil
		}
		return streakRun{}, err
	}
	if paused {
		return streakRun{}, nil
	}
	run, err := s.currentStreak(ctx, userID, today)
	if err != nil {
		return run, err
	}
	n := len(run.days)
	var start, last *string
	if n > 0 {
		start, last = &run.days[0].date, &run.days[n-1].date
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO user_streaks (user_id, current_streak, longest_streak, streak_start_date, last_completed_date, updated_at)
		 VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(user_id) DO UPDATE SET
			current_streak = excluded.current_streak,
			longest_streak = MAX(user_streaks.longest_streak, excluded.longest_streak),
			streak_start_date = excluded.streak_start_date,
			last_completed_date = excluded.last_completed_date,
			updated_at = CURRENT_TIMESTAMP`,
		userID, n, n, start, last)
	return run, err
}

// --- Milestone bonuses ---
//
// A milestone pays once per streak, as a streak_bonus row whose idempotency
// key names the streak by its first day: streak_bonus:<user>:<start>:<days>.
// Un-ticking a chore the milestone relied on reverses the row; the re-tick
// then pays again under "…:again:<n>". A bonus a parent undid stays undone.

const streakTakenBackNote = "Streak undone"

func streakBonusKey(userID int64, start string, days int) string {
	return fmt.Sprintf("streak_bonus:%d:%s:%d", userID, start, days)
}

type paidStreakBonus struct {
	id     int64
	start  string
	days   int
	amount int
	paidAt time.Time
	// live: not reversed. takenBack: reversed because the streak was undone,
	// so it may be paid again.
	live, takenBack bool
}

func (s *Store) paidStreakBonuses(ctx context.Context, userID int64) ([]paidStreakBonus, error) {
	prefix := fmt.Sprintf("streak_bonus:%d:", userID)
	rows, err := s.db.QueryContext(ctx,
		`SELECT pt.id, pt.amount, pt.created_at, pt.idempotency_key, r.note
		 FROM point_transactions pt
		 LEFT JOIN point_transactions r ON r.reverses_id = pt.id
		 WHERE pt.user_id = ? AND pt.reason = ? AND pt.reverses_id IS NULL
		   AND substr(pt.idempotency_key, 1, ?) = ?
		 ORDER BY pt.id`,
		userID, model.ReasonStreakBonus, len(prefix), prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []paidStreakBonus
	for rows.Next() {
		var p paidStreakBonus
		var key string
		var reversal sql.NullString
		if err := rows.Scan(&p.id, &p.amount, &p.paidAt, &key, &reversal); err != nil {
			return nil, err
		}
		parts := strings.Split(strings.TrimPrefix(key, prefix), ":")
		if len(parts) < 2 {
			continue
		}
		p.start = parts[0]
		if p.days, err = strconv.Atoi(parts[1]); err != nil {
			continue
		}
		p.live = !reversal.Valid
		p.takenBack = reversal.Valid && reversal.String == streakTakenBackNote
		out = append(out, p)
	}
	return out, rows.Err()
}

// PayStreakBonuses recounts the streak and pays the milestones it has
// reached that aren't paid yet. Every day up to the milestone must be signed
// off, and the milestone's day must not lie before bonuses went live or the
// milestone was added. It returns what was paid now.
func (s *Store) PayStreakBonuses(ctx context.Context, userID int64, today string) ([]model.StreakBonus, error) {
	run, err := s.recountStreak(ctx, userID, today)
	if err != nil || len(run.days) == 0 {
		return nil, err
	}
	rewards, err := s.ListStreakRewards(ctx)
	if err != nil || len(rewards) == 0 {
		return nil, err
	}
	from, err := s.GetSetting(ctx, SettingStreakBonusFrom)
	if err != nil {
		return nil, err
	}
	paid, err := s.paidStreakBonuses(ctx, userID)
	if err != nil {
		return nil, err
	}
	signedOff := 0
	for signedOff < len(run.days) && run.days[signedOff].signedOff {
		signedOff++
	}
	start := run.days[0].date

	var out []model.StreakBonus
	for _, rw := range rewards {
		if rw.StreakDays > signedOff {
			break // sorted by length
		}
		reached := run.days[rw.StreakDays-1].date
		if reached < from || reached < rw.CreatedOn {
			continue
		}
		// Paid for this streak before? Its first day may have been another
		// then, if a gap before it has been filled or a chore was deleted.
		again, done := 0, false
		for _, p := range paid {
			if p.days != rw.StreakDays || p.start <= run.after {
				continue
			}
			if !p.takenBack {
				done = true
				break
			}
			if p.start == start {
				again++
			}
		}
		if done {
			continue
		}
		key := streakBonusKey(userID, start, rw.StreakDays)
		if again > 0 {
			key = fmt.Sprintf("%s:again:%d", key, again)
		}
		note := rw.Label
		if note == "" {
			note = fmt.Sprintf("%d days in a row", rw.StreakDays)
		}
		res, err := s.db.ExecContext(ctx,
			`INSERT OR IGNORE INTO point_transactions (user_id, amount, reason, note, idempotency_key)
			 VALUES (?, ?, ?, ?, ?)`,
			userID, rw.BonusPoints, model.ReasonStreakBonus, note, key)
		if err != nil {
			return out, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			out = append(out, model.StreakBonus{UserID: userID, Reward: rw, Date: reached})
		}
	}
	return out, nil
}

// TakeBackStreakBonuses recounts the streak after a chore on date was
// un-ticked, and reverses the milestones that relied on it. Milestones
// reached before that day, or paid before the chore was scheduled (since),
// and streaks that simply ended keep their bonus.
func (s *Store) TakeBackStreakBonuses(ctx context.Context, userID int64, today, date string, since time.Time) error {
	if _, err := s.recountStreak(ctx, userID, today); err != nil {
		return err
	}
	paid, err := s.paidStreakBonuses(ctx, userID)
	if err != nil {
		return err
	}
	for _, p := range paid {
		if !p.live || p.start > date || p.paidAt.Before(since.Truncate(time.Second)) {
			continue
		}
		stands, err := s.streakReaches(ctx, userID, p.start, p.days, today)
		if err != nil {
			return err
		}
		if stands {
			continue
		}
		if err := s.takeBackStreakBonus(ctx, userID, p); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) takeBackStreakBonus(ctx context.Context, userID int64, p paidStreakBonus) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO point_transactions (user_id, amount, reason, note, reverses_id) VALUES (?, ?, ?, ?, ?)`,
		userID, -p.amount, model.ReasonStreakBonus, streakTakenBackNote, p.id)
	if err != nil && isUniqueConstraintErr(err) {
		return nil
	}
	return err
}

// MergeStreakBonuses follows a re-tick of an earlier day. While that day was
// un-ticked, the days after it counted as a streak of their own and may have
// been paid a milestone the whole streak had already earned; the later one
// is taken back.
func (s *Store) MergeStreakBonuses(ctx context.Context, userID int64, today, date string) error {
	run, err := s.currentStreak(ctx, userID, today)
	if err != nil || len(run.days) == 0 || run.days[0].date > date {
		return err
	}
	paid, err := s.paidStreakBonuses(ctx, userID)
	if err != nil {
		return err
	}
	earned := map[int]bool{} // milestones paid for a start up to the re-ticked day
	for _, p := range paid {
		if p.live && p.start > run.after && p.start <= date {
			earned[p.days] = true
		}
	}
	for _, p := range paid {
		if p.live && p.start > date && earned[p.days] {
			if err := s.takeBackStreakBonus(ctx, userID, p); err != nil {
				return err
			}
		}
	}
	return nil
}

// streakReaches reports whether the run starting on start is still at least
// n complete days long.
func (s *Store) streakReaches(ctx context.Context, userID int64, start string, n int, today string) (bool, error) {
	d, err := time.Parse(model.DateFormat, start)
	if err != nil {
		return false, err
	}
	for got := 0; d.Format(model.DateFormat) <= today; d = d.AddDate(0, 0, 1) {
		state, err := s.streakDayState(ctx, userID, d)
		if err != nil {
			return false, err
		}
		switch state {
		case dayBroken:
			return false, nil
		case dayWaiting, dayDone:
			if got++; got >= n {
				return true, nil
			}
		}
	}
	return false, nil
}
