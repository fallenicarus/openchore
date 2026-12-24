package webhook

import (
	"context"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

// A chore missed yesterday on a holiday: nothing is charged with "No
// penalties" on, the usual is with it off.
func TestHolidayMissedChoreCosts(t *testing.T) {
	for name, noPenalties := range map[string]bool{"no penalties": true, "penalties on": false} {
		t.Run(name, func(t *testing.T) {
			env := setupTest(t)
			ctx := context.Background()
			parent := createParentUser(t, env, "Parent")
			kid := createChildUser(t, env, "Kid")
			now := time.Now()
			yesterday := now.AddDate(0, 0, -1).Format(model.DateFormat)
			// Due yesterday whichever weekday that was: the holiday uses Saturday's.
			for d := range 7 {
				createChoreWithSchedule(t, env, parent, kid, "required", d, nil, 5)
			}
			h := &model.Holiday{Name: "Break", StartDate: yesterday, EndDate: yesterday, UseDay: model.HolidaySaturday, Everyone: true, NoPenalties: noPenalties}
			if err := env.store.SaveHoliday(ctx, h, yesterday); err != nil {
				t.Fatal(err)
			}
			if err := env.store.AdminAdjustPoints(ctx, kid, 100, "start"); err != nil {
				t.Fatal(err)
			}
			if _, err := env.db.Exec(`INSERT INTO user_decay_config (user_id, enabled, decay_rate, decay_interval_hours) VALUES (?, 1, 7, 24)`, kid); err != nil {
				t.Fatal(err)
			}
			NewDecayChecker(env.store, env.dispatcher).check(ctx)
			NewPointsDecayChecker(env.store, env.dispatcher).CheckNow(ctx)
			want := 100 - 5 - 7
			if noPenalties {
				want = 100
			}
			if got, err := env.store.GetPointBalance(ctx, kid); err != nil || got != want {
				t.Errorf("balance %d, want %d (%v)", got, want, err)
			}
		})
	}
}
