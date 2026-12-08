// Package bonus pays the daily behaviour-target bonus for people whose target
// counts chore points: those points arrive when a chore is ticked, not when a
// behaviour is given, so a short worker watches for the target being reached.
// The bonus is paid once a day (its idempotency key is unique per person and
// day), however many times this runs.
package bonus

import (
	"context"
	"log"
	"time"

	"github.com/liftedkilt/openchore/internal/store"
)

// Interval is how often the worker looks.
const Interval = time.Minute

// graceAfterMidnight: for this long after midnight the worker also checks
// yesterday, so points from just before midnight still pay their day's bonus.
const graceAfterMidnight = 10 * time.Minute

// Run checks every Interval until ctx is done.
func Run(ctx context.Context, s *store.Store) {
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		Check(ctx, s, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Check pays any bonus that is due at now.
func Check(ctx context.Context, s *store.Store, now time.Time) {
	ids, err := s.UsersWithTarget(ctx)
	if err != nil {
		log.Printf("behaviour bonus: %v", err)
		return
	}
	l := now.In(time.Local)
	midnight := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.Local)
	days := []time.Time{now}
	if now.Sub(midnight) < graceAfterMidnight {
		days = append(days, midnight.Add(-time.Minute))
	}
	for _, id := range ids {
		for _, d := range days {
			if _, err := s.AwardBonusIfReached(ctx, id, d); err != nil {
				log.Printf("behaviour bonus for user %d: %v", id, err)
			}
		}
	}
}
