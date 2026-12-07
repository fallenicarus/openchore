package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

const sqlTimeFormat = "2006-01-02 15:04:05"

// bonusKeyPrefix marks the daily-target bonus rows (reason behaviour).
const bonusKeyPrefix = "behaviour_bonus:"

// FamilyDay is the family's calendar day containing now: from local midnight
// (the server's time zone, TZ) to the next. start and end are in the form
// created_at is stored in (UTC), so they compare with datetime(created_at).
func FamilyDay(now time.Time) (start, end, date string) {
	l := now.In(time.Local)
	s := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.Local)
	e := time.Date(l.Year(), l.Month(), l.Day()+1, 0, 0, 0, 0, time.Local)
	return s.UTC().Format(sqlTimeFormat), e.UTC().Format(sqlTimeFormat), s.Format(model.DateFormat)
}

func bonusKey(userID int64, date string) string {
	return fmt.Sprintf("%s%d:%s", bonusKeyPrefix, userID, date)
}

func defaultGoal(userID int64) model.BehaviourGoal {
	return model.BehaviourGoal{UserID: userID, WallMode: model.WallBadgeHidden}
}

// GetBehaviourGoal is one person's goal, or the defaults (everything off).
func (s *Store) GetBehaviourGoal(ctx context.Context, userID int64) (model.BehaviourGoal, error) {
	g := defaultGoal(userID)
	err := s.db.QueryRowContext(ctx,
		`SELECT target, bonus, include_chores, wall_mode FROM behaviour_goals WHERE user_id = ?`, userID).
		Scan(&g.Target, &g.Bonus, &g.IncludeChores, &g.WallMode)
	if err == sql.ErrNoRows {
		return g, nil
	}
	return g, err
}

// ListBehaviourGoals is everyone's goal, defaults filled in.
func (s *Store) ListBehaviourGoals(ctx context.Context) ([]model.BehaviourGoal, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, COALESCE(g.target, 0), COALESCE(g.bonus, 0), COALESCE(g.include_chores, 0), COALESCE(g.wall_mode, 'hidden')
		FROM users u LEFT JOIN behaviour_goals g ON g.user_id = u.id ORDER BY u.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.BehaviourGoal{}
	for rows.Next() {
		var g model.BehaviourGoal
		if err := rows.Scan(&g.UserID, &g.Target, &g.Bonus, &g.IncludeChores, &g.WallMode); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// BehaviourGoalChange: the fields that are set change; the others stay.
type BehaviourGoalChange struct {
	Target        *int
	Bonus         *int
	IncludeChores *bool
	WallMode      *string
}

// SetBehaviourGoal saves the given fields in one statement.
func (s *Store) SetBehaviourGoal(ctx context.Context, userID int64, c BehaviourGoalChange) (model.BehaviourGoal, error) {
	nullInt := func(v *int) sql.NullInt64 {
		if v == nil {
			return sql.NullInt64{}
		}
		return sql.NullInt64{Int64: int64(*v), Valid: true}
	}
	var mode sql.NullString
	if c.WallMode != nil {
		mode = sql.NullString{String: *c.WallMode, Valid: true}
	}
	g := model.BehaviourGoal{UserID: userID}
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO behaviour_goals (user_id, target, bonus, include_chores, wall_mode)
		VALUES (?, COALESCE(?, 0), COALESCE(?, 0), COALESCE(?, 0), COALESCE(?, 'hidden'))
		ON CONFLICT(user_id) DO UPDATE SET
			target = COALESCE(?, target),
			bonus = COALESCE(?, bonus),
			include_chores = COALESCE(?, include_chores),
			wall_mode = COALESCE(?, wall_mode)
		RETURNING target, bonus, include_chores, wall_mode`,
		userID, nullInt(c.Target), nullInt(c.Bonus), nullBool(c.IncludeChores), mode,
		nullInt(c.Target), nullInt(c.Bonus), nullBool(c.IncludeChores), mode,
	).Scan(&g.Target, &g.Bonus, &g.IncludeChores, &g.WallMode)
	return g, err
}

// behaviourRowsToday: today's visible behaviour rows (undone ones left out),
// split into the person's behaviours and the bonus row, if any.
func (s *Store) behaviourRowsToday(ctx context.Context, userID int64, now time.Time) (rows []model.PointTransaction, bonus *model.PointTransaction, err error) {
	start, end, _ := FamilyDay(now)
	r, err := s.db.QueryContext(ctx,
		`SELECT pt.id, pt.amount, pt.note, pt.idempotency_key
		 FROM point_transactions pt
		 WHERE pt.user_id = ? AND pt.reason = ?
		   AND datetime(pt.created_at) >= ? AND datetime(pt.created_at) < ?
		   AND `+visibleTxnFilter+`
		 ORDER BY pt.id`, userID, model.ReasonBehaviour, start, end)
	if err != nil {
		return nil, nil, err
	}
	defer r.Close()
	for r.Next() {
		var t model.PointTransaction
		var key sql.NullString
		if err := r.Scan(&t.ID, &t.Amount, &t.Note, &key); err != nil {
			return nil, nil, err
		}
		if key.Valid && strings.HasPrefix(key.String, bonusKeyPrefix) {
			t := t
			bonus = &t
			continue
		}
		rows = append(rows, t)
	}
	return rows, bonus, r.Err()
}

// choreNetToday: chore points earned or lost today (undone chores left out).
func (s *Store) choreNetToday(ctx context.Context, userID int64, now time.Time) (int, error) {
	start, end, _ := FamilyDay(now)
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(pt.amount), 0) FROM point_transactions pt
		 WHERE pt.user_id = ? AND pt.reason IN (?, ?, ?)
		   AND datetime(pt.created_at) >= ? AND datetime(pt.created_at) < ?
		   AND `+visibleTxnFilter,
		userID, model.ReasonChoreComplete, model.ReasonExpiryPenalty, model.ReasonMissedChore, start, end).Scan(&n)
	return n, err
}

// behaviourName is the behaviour's name from a ledger note ("name" or "name — detail").
func behaviourName(note string) string {
	name, _, _ := strings.Cut(note, " — ")
	return name
}

// BehaviourDay is a person's behaviour day so far, and what their target
// is measured on.
func (s *Store) BehaviourDay(ctx context.Context, userID int64, now time.Time) (model.BehaviourToday, error) {
	_, _, date := FamilyDay(now)
	out := model.BehaviourToday{Date: date, Log: []model.BehaviourLogEntry{}}
	g, err := s.GetBehaviourGoal(ctx, userID)
	if err != nil {
		return out, err
	}
	rows, bonus, err := s.behaviourRowsToday(ctx, userID, now)
	if err != nil {
		return out, err
	}
	index := map[string]int{}
	for _, r := range rows {
		if r.Amount > 0 {
			out.Positive += r.Amount
		} else {
			out.Negative += r.Amount
		}
		name := behaviourName(r.Note)
		i, ok := index[name]
		if !ok {
			i = len(out.Log)
			index[name] = i
			out.Log = append(out.Log, model.BehaviourLogEntry{Name: name})
		}
		out.Log[i].Count++
		out.Log[i].Points += r.Amount
	}
	out.Net = out.Positive + out.Negative
	out.Counted = out.Net
	out.IncludeChores = g.IncludeChores
	if g.IncludeChores {
		c, err := s.choreNetToday(ctx, userID, now)
		if err != nil {
			return out, err
		}
		out.Counted += c
	}
	out.Target, out.Bonus = g.Target, g.Bonus
	out.BonusPaid = bonus != nil
	return out, nil
}

// AwardBonusIfReached pays today's bonus when the person is at or over their
// target. It pays once a day: the row's idempotency key is unique per person
// and day, so concurrent or repeated calls (and a bonus a parent took back)
// never pay twice. It reports whether it paid now.
func (s *Store) AwardBonusIfReached(ctx context.Context, userID int64, now time.Time) (bool, error) {
	g, err := s.GetBehaviourGoal(ctx, userID)
	if err != nil || g.Target <= 0 || g.Bonus <= 0 {
		return false, err
	}
	day, err := s.BehaviourDay(ctx, userID, now)
	if err != nil || day.Counted < g.Target {
		return false, err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO point_transactions (user_id, amount, reason, note, idempotency_key)
		 VALUES (?, ?, ?, ?, ?)`,
		userID, g.Bonus, model.ReasonBehaviour, "Daily target bonus", bonusKey(userID, day.Date))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// BonusStatusFor says whether a bonus was paid today and the person is now
// under target, so a parent can choose to keep or take it back.
func (s *Store) BonusStatusFor(ctx context.Context, userID int64, now time.Time) (model.BonusStatus, error) {
	day, err := s.BehaviourDay(ctx, userID, now)
	st := model.BonusStatus{Date: day.Date, Target: day.Target, Counted: day.Counted, Paid: day.BonusPaid}
	if err != nil {
		return st, err
	}
	if !day.BonusPaid {
		return st, nil
	}
	_, bonus, err := s.behaviourRowsToday(ctx, userID, now)
	if err != nil || bonus == nil {
		return st, err
	}
	st.BonusTxnID, st.BonusAmount = bonus.ID, bonus.Amount
	st.BelowTarget = st.Target > 0 && st.Counted < st.Target
	return st, nil
}

// BehaviourBadges: the numbers the wall shows, only for people a parent
// chose Net or Positives for and who are listed on the wall.
func (s *Store) BehaviourBadges(ctx context.Context, now time.Time) ([]model.BehaviourBadge, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT g.user_id, g.wall_mode FROM behaviour_goals g
		 LEFT JOIN wall_prefs w ON w.user_id = g.user_id
		 WHERE g.wall_mode IN ('net', 'positive') AND COALESCE(w.show_on_wall, 1) = 1
		 ORDER BY g.user_id`)
	if err != nil {
		return nil, err
	}
	type pick struct {
		id   int64
		mode string
	}
	var picks []pick
	for rows.Next() {
		var p pick
		if err := rows.Scan(&p.id, &p.mode); err != nil {
			rows.Close()
			return nil, err
		}
		picks = append(picks, p)
	}
	rows.Close()
	out := []model.BehaviourBadge{}
	for _, p := range picks {
		day, err := s.BehaviourDay(ctx, p.id, now)
		if err != nil {
			return nil, err
		}
		v := day.Net
		if p.mode == model.WallBadgePositive {
			v = day.Positive
		}
		out = append(out, model.BehaviourBadge{UserID: p.id, Mode: p.mode, Value: v})
	}
	return out, nil
}

// UsersWithTarget are the people whose bonus the worker should watch.
func (s *Store) UsersWithTarget(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id FROM behaviour_goals WHERE target > 0 AND bonus > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
