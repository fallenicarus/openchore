package webhook

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

func complete(t *testing.T, env *testEnv, scheduleID, userID int64, day time.Time, status string) {
	t.Helper()
	if err := env.store.CompleteChore(context.Background(), &model.ChoreCompletion{
		ChoreScheduleID: scheduleID, CompletedBy: userID, Status: status, CompletionDate: day.Format(model.DateFormat),
	}); err != nil {
		t.Fatalf("CompleteChore: %v", err)
	}
}

func streakOf(t *testing.T, env *testEnv, userID int64) int {
	t.Helper()
	st, err := env.store.GetUserStreak(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	return st.CurrentStreak
}

// A missed day ends the streak after midnight without anyone ticking
// anything; a paused person keeps theirs.
func TestStreakChecker_MissedDayEndsStreak(t *testing.T) {
	env := setupTest(t)
	ctx := context.Background()
	parent := createParentUser(t, env, "Parent")
	kid := createChildUser(t, env, "Kid")
	paused := createChildUser(t, env, "Paused")
	now := time.Now()
	for _, u := range []int64{kid, paused} {
		_, sched := createChoreWithSchedule(t, env, parent, u, "required", int(now.Weekday()), nil, 0)
		complete(t, env, sched, u, now, model.StatusApproved)
	}
	sc := NewStreakChecker(env.store, env.dispatcher)
	sc.Check(ctx, now)
	if a, b := streakOf(t, env, kid), streakOf(t, env, paused); a != 1 || b != 1 {
		t.Fatalf("streaks after today: %d %d", a, b)
	}
	if _, err := env.db.Exec(`UPDATE users SET paused = 1 WHERE id = ?`, paused); err != nil {
		t.Fatal(err)
	}
	// Due again in a week: not done by the day after, so the run is over.
	sc.Check(ctx, now.AddDate(0, 0, 7))
	if got := streakOf(t, env, kid); got != 1 {
		t.Fatalf("streak on the unfinished day: %d", got)
	}
	sc.Check(ctx, now.AddDate(0, 0, 8))
	if got := streakOf(t, env, kid); got != 0 {
		t.Fatalf("streak after a missed day: %d, want 0", got)
	}
	if got := streakOf(t, env, paused); got != 1 {
		t.Fatalf("paused streak: %d, want 1", got)
	}
}

func TestStreakChecker_PaysAndAnnouncesMilestoneOnce(t *testing.T) {
	env := setupTest(t)
	ctx := context.Background()
	events := make(chan string, 10)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		events <- r.Header.Get("X-OpenChore-Event")
	}))
	defer ts.Close()
	createWebhook(t, env, ts.URL, "", EventStreakMilestone, true)
	parent := createParentUser(t, env, "Parent")
	kid := createChildUser(t, env, "Kid")
	now := time.Now()
	_, sched := createChoreWithSchedule(t, env, parent, kid, "core", int(now.Weekday()), nil, 0)
	complete(t, env, sched, kid, now, model.StatusApproved)
	if err := env.store.CreateStreakReward(ctx, &model.StreakReward{StreakDays: 1, BonusPoints: 15}); err != nil {
		t.Fatal(err)
	}
	NewStreakChecker(env.store, env.dispatcher).Check(ctx, now)
	NewStreakChecker(env.store, env.dispatcher).Check(ctx, now)
	if b, _ := env.store.GetPointBalance(ctx, kid); b != 15 {
		t.Fatalf("balance %d, want 15", b)
	}
	select {
	case e := <-events:
		if e != EventStreakMilestone {
			t.Fatalf("event %q", e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("streak.milestone not sent")
	}
	select {
	case <-events:
		t.Fatal("streak.milestone sent twice")
	case <-time.After(200 * time.Millisecond):
	}
}

// A rejected chore is a missed one: it costs the penalty and causes decay.
func TestRejectedChoreIsMissed(t *testing.T) {
	env := setupTest(t)
	ctx := context.Background()
	parent := createParentUser(t, env, "Parent")
	kid := createChildUser(t, env, "Kid")
	yesterday := time.Now().AddDate(0, 0, -1)
	_, sched := createChoreWithSchedule(t, env, parent, kid, "required", int(yesterday.Weekday()), nil, 5)
	complete(t, env, sched, kid, yesterday, model.StatusRejected)
	if err := env.store.AdminAdjustPoints(ctx, kid, 100, ""); err != nil {
		t.Fatal(err)
	}
	NewDecayChecker(env.store, env.dispatcher).check(ctx)
	if b, _ := env.store.GetPointBalance(ctx, kid); b != 95 {
		t.Fatalf("after the penalty check: %d, want 95", b)
	}
	if err := env.store.SetUserDecayConfig(ctx, &model.UserDecayConfig{UserID: kid, Enabled: true, DecayRate: 7, DecayIntervalHours: 24}); err != nil {
		t.Fatal(err)
	}
	NewPointsDecayChecker(env.store, env.dispatcher).check(ctx)
	if b, _ := env.store.GetPointBalance(ctx, kid); b != 88 {
		t.Fatalf("after decay: %d, want 88", b)
	}
}
