package webhook

import (
	"context"
	"log"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

// StreakChecker recounts everyone's streak at startup and once after each
// midnight, so a missed day shows without waiting for the next tick.
type StreakChecker struct {
	store      *store.Store
	dispatcher *Dispatcher
	interval   time.Duration
	lastDay    string
}

func NewStreakChecker(s *store.Store, d *Dispatcher) *StreakChecker {
	return &StreakChecker{store: s, dispatcher: d, interval: time.Minute}
}

func (sc *StreakChecker) Start(ctx context.Context) {
	ticker := time.NewTicker(sc.interval)
	defer ticker.Stop()
	for {
		sc.Check(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Check recounts the streaks if the day has changed since the last time.
// Paused people keep the streak they had (store.RecalculateStreak).
func (sc *StreakChecker) Check(ctx context.Context, now time.Time) {
	today := now.Format(model.DateFormat)
	if today == sc.lastDay {
		return
	}
	users, err := sc.store.ListUsers(ctx)
	if err != nil {
		log.Printf("streak-checker: failed to list users: %v", err)
		return
	}
	for _, u := range users {
		RefreshStreak(ctx, sc.store, sc.dispatcher, u.ID, now)
	}
	sc.lastDay = today
}

// RefreshStreak recounts one person's streak, pays the milestones it reached
// and announces them.
func RefreshStreak(ctx context.Context, s *store.Store, d *Dispatcher, userID int64, now time.Time) {
	paid, err := s.PayStreakBonuses(ctx, userID, now.Format(model.DateFormat))
	if err != nil {
		log.Printf("error recounting streak for user %d: %v", userID, err)
	}
	if len(paid) == 0 {
		return
	}
	name := ""
	if u, _ := s.GetUser(ctx, userID); u != nil {
		name = u.Name
	}
	for _, b := range paid {
		d.Fire(EventStreakMilestone, map[string]any{
			"user_id":      userID,
			"user_name":    name,
			"streak_days":  b.Reward.StreakDays,
			"bonus_points": b.Reward.BonusPoints,
			"label":        b.Reward.Label,
			"date":         b.Date,
		})
	}
}
