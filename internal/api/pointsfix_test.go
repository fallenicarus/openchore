package api_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

// Regression tests for the points and streak fixes.

func dayStr(offset int) string {
	return time.Now().AddDate(0, 0, offset).Format(model.DateFormat)
}

// addDaily creates a chore that is due every day since well before today and
// returns its schedule id. extra goes on the schedule, chore on the chore.
func addDaily(t *testing.T, env *testEnv, kidID int, category string, points int, chore, extra map[string]any) int64 {
	t.Helper()
	body := map[string]any{"title": category + " chore", "category": category, "points_value": points}
	for k, v := range chore {
		body[k] = v
	}
	var c map[string]any
	decodeBody(t, env.expectStatus(t, "POST", "/api/chores", body, adminHeaders(), http.StatusCreated), &c)
	sched := map[string]any{
		"assigned_to": kidID, "recurrence_interval": 1, "recurrence_start": dayStr(-60), "start_date": dayStr(-60),
	}
	for k, v := range extra {
		sched[k] = v
	}
	var s map[string]any
	decodeBody(t, env.expectStatus(t, "POST", fmt.Sprintf("/api/chores/%d/schedules", int(c["id"].(float64))), sched, adminHeaders(), http.StatusCreated), &s)
	return int64(s["id"].(float64))
}

func tick(t *testing.T, env *testEnv, schedule int64, date string, headers map[string]string) int64 {
	t.Helper()
	var c map[string]any
	decodeBody(t, env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", schedule),
		map[string]any{"completion_date": date}, headers, http.StatusCreated), &c)
	return int64(c["id"].(float64))
}

func untick(t *testing.T, env *testEnv, schedule int64, date string, headers map[string]string) {
	t.Helper()
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/schedules/%d/complete?date=%s", schedule, date), nil, headers, http.StatusNoContent)
}

func approve(t *testing.T, env *testEnv, completion int64) {
	t.Helper()
	env.expectStatus(t, "POST", fmt.Sprintf("/api/completions/%d/approve", completion), nil, adminHeaders(), http.StatusNoContent)
}

func reject(t *testing.T, env *testEnv, completion int64) {
	t.Helper()
	env.expectStatus(t, "POST", fmt.Sprintf("/api/completions/%d/reject", completion), nil, adminHeaders(), http.StatusNoContent)
}

func wantBalance(t *testing.T, env *testEnv, kidID, want int, when string) {
	t.Helper()
	pv := getPoints(t, env, kidID)
	if pv.Balance != want {
		t.Fatalf("%s: balance %d, want %d (history %v)", when, pv.Balance, want, pv.reasons())
	}
	// The history the family sees must add up to the balance.
	sum := 0
	for _, tx := range pv.Transactions {
		sum += int(tx["amount"].(float64))
	}
	if sum != want {
		t.Fatalf("%s: history adds up to %d, want %d (%v)", when, sum, want, pv.reasons())
	}
}

func wantStreak(t *testing.T, env *testEnv, kidID, want int, when string) {
	t.Helper()
	var st map[string]any
	decodeBody(t, env.expectStatus(t, "GET", fmt.Sprintf("/api/users/%d/streak", kidID), nil, adminHeaders(), http.StatusOK), &st)
	if got := int(st["current_streak"].(float64)); got != want {
		t.Fatalf("%s: streak %d, want %d", when, got, want)
	}
}

func kidSetup(t *testing.T) (*testEnv, int) {
	t.Helper()
	ensureAfterMidnight(t)
	env := setupTest(t)
	env.createAdmin(t)
	return env, env.createChild(t, "Kid")
}

// doneDays records approved completions straight in the database, as if they
// had been ticked on the day.
func doneDays(t *testing.T, env *testEnv, schedule int64, kidID int, offsets ...int) {
	t.Helper()
	for _, o := range offsets {
		if _, err := env.db.Exec(`INSERT INTO chore_completions (chore_schedule_id, completed_by, status, completion_date) VALUES (?, ?, 'approved', ?)`,
			schedule, kidID, dayStr(o)); err != nil {
			t.Fatal(err)
		}
	}
}

func milestone(t *testing.T, env *testEnv, days, points int) {
	t.Helper()
	env.expectStatus(t, "POST", "/api/admin/streak-rewards", map[string]any{
		"streak_days": days, "bonus_points": points, "label": "run",
	}, adminHeaders(), http.StatusCreated)
}

// milestonesSince pretends the bonuses went live, and the milestones were
// added, this many days ago.
func milestonesSince(t *testing.T, env *testEnv, offset int) {
	t.Helper()
	if _, err := env.db.Exec(`UPDATE app_settings SET value = ? WHERE key = 'streak_bonus_from'`, dayStr(offset)); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`UPDATE streak_rewards SET created_at = ?`, dayStr(offset)+" 12:00:00"); err != nil {
		t.Fatal(err)
	}
}

// Item 1: someone with chores, redemptions and history can be deleted, and
// what they leave behind stays usable for everyone else.
func TestDeletePersonWithHistory(t *testing.T) {
	env, kid := kidSetup(t)
	sib := env.createChild(t, "Sib")
	own := addDaily(t, env, kid, "required", 10, nil, nil)
	tick(t, env, own, dayStr(0), childHeaders(kid))
	seedPoints(t, env, kid, 50)
	var rw map[string]any
	decodeBody(t, env.expectStatus(t, "POST", "/api/rewards", map[string]any{"name": "Film", "cost": 20}, adminHeaders(), http.StatusCreated), &rw)
	env.expectStatus(t, "POST", fmt.Sprintf("/api/rewards/%d/redeem", int(rw["id"].(float64))), nil, childHeaders(kid), http.StatusCreated)

	// A first-come chore the kid took: the sibling's copy names them.
	sibSched := addDaily(t, env, sib, "required", 5, nil, nil)
	if _, err := env.db.Exec(`INSERT INTO chore_completions (chore_schedule_id, completed_by, status, completion_date) VALUES (?, ?, 'approved', ?)`, sibSched, kid, dayStr(0)); err != nil {
		t.Fatal(err)
	}

	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/users/%d", kid), nil, adminHeaders(), http.StatusNoContent)

	var chores []model.ScheduledChore
	decodeBody(t, env.expectStatus(t, "GET", fmt.Sprintf("/api/users/%d/chores?view=daily&date=%s", sib, dayStr(0)), nil, adminHeaders(), http.StatusOK), &chores)
	if len(chores) != 1 || !chores[0].Completed {
		t.Fatalf("sibling's first-come copy no longer done: %+v", chores)
	}
	wantBalance(t, env, sib, 0, "sibling isn't paid for it")
	noForeignKeyErrors(t, env)
}

func noForeignKeyErrors(t *testing.T, env *testEnv) {
	t.Helper()
	rows, err := env.db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("dangling references left behind")
	}
}

// Item 1: what a parent set up outlives their profile.
func TestDeleteParentKeepsChoresAndRewards(t *testing.T) {
	env, kid := kidSetup(t)
	res, err := env.db.Exec(`INSERT INTO users (name, avatar_url, role) VALUES ('Other', '', 'admin')`)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	other := int(id)
	env.expectStatus(t, "POST", "/api/chores", map[string]any{"title": "Dishes", "category": "core"}, sessionHeaders(other), http.StatusCreated)
	env.expectStatus(t, "POST", "/api/rewards", map[string]any{"name": "Film", "cost": 20}, sessionHeaders(other), http.StatusCreated)
	sched := addDaily(t, env, kid, "required", 5, map[string]any{"requires_approval": true}, nil)
	cc := tick(t, env, sched, dayStr(0), childHeaders(kid))
	env.expectStatus(t, "POST", fmt.Sprintf("/api/completions/%d/approve", cc), nil, sessionHeaders(other), http.StatusNoContent)

	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/users/%d", other), nil, adminHeaders(), http.StatusNoContent)
	for _, table := range []string{"chores", "rewards"} {
		var n int
		if err := env.db.QueryRow(`SELECT COUNT(*) FROM ` + table + ` WHERE created_by = 1`).Scan(&n); err != nil || n == 0 {
			t.Fatalf("%s not handed over: %d %v", table, n, err)
		}
	}
	wantBalance(t, env, kid, 5, "approved chore keeps its points")
	noForeignKeyErrors(t, env)
}

// Item 2: a milestone reached pays once, un-ticking takes it back, a re-tick
// returns it.
func TestStreakBonusPaidOncePerStreak(t *testing.T) {
	env, kid := kidSetup(t)
	sched := addDaily(t, env, kid, "required", 0, nil, nil)
	doneDays(t, env, sched, kid, -2, -1)
	milestone(t, env, 3, 20)

	tick(t, env, sched, dayStr(0), childHeaders(kid))
	wantStreak(t, env, kid, 3, "third day")
	wantBalance(t, env, kid, 20, "third day")

	untick(t, env, sched, dayStr(0), childHeaders(kid))
	wantBalance(t, env, kid, 0, "un-ticked")
	tick(t, env, sched, dayStr(0), childHeaders(kid))
	wantBalance(t, env, kid, 20, "re-ticked")
	untick(t, env, sched, dayStr(0), childHeaders(kid))
	tick(t, env, sched, dayStr(0), childHeaders(kid))
	wantBalance(t, env, kid, 20, "re-ticked twice")

	// A bonus a parent undoes stays undone.
	bonus := getPoints(t, env, kid).newest(model.ReasonStreakBonus)
	env.expectStatus(t, "POST", undoURL(bonus), nil, adminHeaders(), http.StatusNoContent)
	untick(t, env, sched, dayStr(0), childHeaders(kid))
	tick(t, env, sched, dayStr(0), childHeaders(kid))
	wantBalance(t, env, kid, 0, "parent took it back")
}

// Item 2: milestones passed before the update, or before the milestone was
// added, aren't paid.
func TestStreakBonusNotForPastDays(t *testing.T) {
	env, kid := kidSetup(t)
	sched := addDaily(t, env, kid, "required", 0, nil, nil)
	doneDays(t, env, sched, kid, -5, -4, -3, -2, -1)
	milestone(t, env, 3, 20)
	milestone(t, env, 6, 50)
	tick(t, env, sched, dayStr(0), childHeaders(kid))
	wantStreak(t, env, kid, 6, "sixth day")
	wantBalance(t, env, kid, 50, "only the milestone reached today")
}

// Item 2: a chore still waiting holds the bonus, not the streak.
func TestStreakBonusWaitsForApproval(t *testing.T) {
	env, kid := kidSetup(t)
	sched := addDaily(t, env, kid, "required", 0, map[string]any{"requires_approval": true}, nil)
	doneDays(t, env, sched, kid, -1)
	milestone(t, env, 2, 20)
	cc := tick(t, env, sched, dayStr(0), childHeaders(kid))
	approveFirst := getPoints(t, env, kid).Balance
	if approveFirst != 0 {
		t.Fatalf("paid %d before approval", approveFirst)
	}
	approve(t, env, cc)
	wantStreak(t, env, kid, 2, "approved")
	wantBalance(t, env, kid, 20, "approved")
}

// Item 2: missing a later day ends the streak but keeps the bonus, and
// filling the gap doesn't pay the same milestone twice.
func TestStreakBonusSurvivesALaterMiss(t *testing.T) {
	env, kid := kidSetup(t)
	sched := addDaily(t, env, kid, "required", 0, nil, nil)
	milestone(t, env, 2, 20)
	milestonesSince(t, env, -30)
	doneDays(t, env, sched, kid, -6)
	tick(t, env, sched, dayStr(-5), adminHeaders()) // -6, -5: not the current run
	doneDays(t, env, sched, kid, -3, -2)
	tick(t, env, sched, dayStr(-1), adminHeaders())
	wantStreak(t, env, kid, 3, "after the gap")
	wantBalance(t, env, kid, 20, "current run paid")
	tick(t, env, sched, dayStr(-4), adminHeaders())
	wantStreak(t, env, kid, 6, "gap filled")
	wantBalance(t, env, kid, 20, "same milestone not paid again")
	untick(t, env, sched, dayStr(-1), adminHeaders())
	wantBalance(t, env, kid, 20, "a later day doesn't matter")
}

var lateSched = map[string]any{"due_by": "00:01", "expiry_penalty": "no_points"}
var finedSched = map[string]any{"due_by": "00:01", "expiry_penalty": "penalty", "expiry_penalty_value": 5}

// Item 3: un-ticking and re-ticking a late chore doesn't turn it into full
// points.
func TestLateChoreRetickStaysLate(t *testing.T) {
	for _, category := range []string{"required", "core", "bonus"} {
		for _, tc := range []struct {
			sched map[string]any
			want  int
		}{{lateSched, 0}, {finedSched, -5}} {
			t.Run(fmt.Sprintf("%s %v", category, tc.sched["expiry_penalty"]), func(t *testing.T) {
				env, kid := kidSetup(t)
				s := addDaily(t, env, kid, category, 10, nil, tc.sched)
				for i := 0; i < 3; i++ {
					tick(t, env, s, dayStr(0), childHeaders(kid))
					wantBalance(t, env, kid, tc.want, "ticked late")
					untick(t, env, s, dayStr(0), childHeaders(kid))
					wantBalance(t, env, kid, 0, "un-ticked")
				}
			})
		}
	}
}

// Item 3: a Must do finished later opens the gate, but not for late chores.
func TestLateChoreNotPaidWhenGateOpens(t *testing.T) {
	env, kid := kidSetup(t)
	must := addDaily(t, env, kid, "required", 1, nil, nil)
	late := addDaily(t, env, kid, "core", 10, nil, lateSched)
	fined := addDaily(t, env, kid, "bonus", 10, nil, finedSched)
	tick(t, env, late, dayStr(0), childHeaders(kid))
	tick(t, env, fined, dayStr(0), childHeaders(kid))
	tick(t, env, must, dayStr(0), childHeaders(kid))
	wantBalance(t, env, kid, 1-5, "gate opened")
}

// Item 4: approving a late chore follows the late rule. What counts is when
// it was ticked.
func TestApprovalFollowsLateRule(t *testing.T) {
	env, kid := kidSetup(t)
	needs := map[string]any{"requires_approval": true}
	late := addDaily(t, env, kid, "required", 10, needs, lateSched)
	fined := addDaily(t, env, kid, "required", 10, needs, finedSched)
	approve(t, env, tick(t, env, late, dayStr(0), childHeaders(kid)))
	wantBalance(t, env, kid, 0, "late, no points")
	approve(t, env, tick(t, env, fined, dayStr(0), childHeaders(kid)))
	wantBalance(t, env, kid, -5, "late, penalty")

	// Ticked in time, approved after the deadline.
	onTime := addDaily(t, env, kid, "required", 10, needs, nil)
	cc := tick(t, env, onTime, dayStr(0), childHeaders(kid))
	if _, err := env.db.Exec(`UPDATE chore_schedules SET due_by = '00:01', expiry_penalty = 'no_points' WHERE id = ?`, onTime); err != nil {
		t.Fatal(err)
	}
	approve(t, env, cc)
	wantBalance(t, env, kid, 5, "ticked in time")
}

// Items 5 and 15: a Must do un-ticked takes back what it unlocked, and a
// re-tick returns it, also for a chore ticked in between.
func TestGateClosesAndReopens(t *testing.T) {
	env, kid := kidSetup(t)
	must := addDaily(t, env, kid, "required", 1, nil, nil)
	core := addDaily(t, env, kid, "core", 10, nil, nil)
	bonus := addDaily(t, env, kid, "bonus", 100, nil, nil)
	h := childHeaders(kid)
	tick(t, env, must, dayStr(0), h)
	tick(t, env, core, dayStr(0), h)
	tick(t, env, bonus, dayStr(0), h)
	wantBalance(t, env, kid, 111, "all done")
	for i := 0; i < 2; i++ {
		untick(t, env, must, dayStr(0), h)
		wantBalance(t, env, kid, 0, "Must do un-ticked")
		tick(t, env, must, dayStr(0), h)
		wantBalance(t, env, kid, 111, "Must do re-ticked")
	}
	untick(t, env, core, dayStr(0), h)
	wantBalance(t, env, kid, 1, "Every day un-ticked")

	// Item 5: ticked while the gate is closed.
	untick(t, env, must, dayStr(0), h)
	tick(t, env, core, dayStr(0), h)
	wantBalance(t, env, kid, 0, "gate closed")
	tick(t, env, must, dayStr(0), h)
	wantBalance(t, env, kid, 111, "gate open again")

	// Un-ticking a chore whose points were already taken back.
	untick(t, env, must, dayStr(0), h)
	untick(t, env, core, dayStr(0), h)
	untick(t, env, bonus, dayStr(0), h)
	wantBalance(t, env, kid, 0, "all un-ticked")
}

// Item 15: points saved into a goal come back out, and go in again.
func TestGateTakesBackAutoSavings(t *testing.T) {
	env, kid := kidSetup(t)
	must := addDaily(t, env, kid, "required", 0, nil, nil)
	core := addDaily(t, env, kid, "core", 10, nil, nil)
	var rw map[string]any
	decodeBody(t, env.expectStatus(t, "POST", "/api/rewards", map[string]any{"name": "Bike", "cost": 100}, adminHeaders(), http.StatusCreated), &rw)
	if _, err := env.db.Exec(`INSERT INTO reward_commitments (user_id, reward_id, target_cost, auto_contribute_percent) VALUES (?, ?, 100, 50)`, kid, int(rw["id"].(float64))); err != nil {
		t.Fatal(err)
	}
	h := childHeaders(kid)
	tick(t, env, must, dayStr(0), h)
	tick(t, env, core, dayStr(0), h)
	check := func(balance, saved int, when string) {
		t.Helper()
		wantBalance(t, env, kid, balance, when)
		if pv := getPoints(t, env, kid); pv.Committed != saved {
			t.Fatalf("%s: saved %d, want %d", when, pv.Committed, saved)
		}
	}
	check(5, 5, "ticked")
	for i := 0; i < 2; i++ {
		untick(t, env, must, dayStr(0), h)
		check(0, 0, "Must do un-ticked")
		tick(t, env, must, dayStr(0), h)
		check(5, 5, "Must do re-ticked")
		untick(t, env, core, dayStr(0), h)
		check(0, 0, "Every day un-ticked")
		tick(t, env, core, dayStr(0), h)
		check(5, 5, "Every day re-ticked")
	}
}

// Item 15: a Must do added after the points were paid doesn't take them.
func TestNewMustDoKeepsPaidPoints(t *testing.T) {
	env, kid := kidSetup(t)
	core := addDaily(t, env, kid, "core", 10, nil, nil)
	tick(t, env, core, dayStr(0), childHeaders(kid))
	addDaily(t, env, kid, "required", 1, nil, nil)
	other := addDaily(t, env, kid, "required", 2, nil, nil)
	tick(t, env, other, dayStr(0), childHeaders(kid))
	wantBalance(t, env, kid, 12, "one of two new Must dos done")
}

// Item 6: a parent ticking a chore the kid had un-ticked while it waited
// approves it with its points.
func TestParentRetickOfPendingPays(t *testing.T) {
	for _, category := range []string{"required", "core", "bonus", "optional"} {
		t.Run(category, func(t *testing.T) {
			env, kid := kidSetup(t)
			s := addDaily(t, env, kid, category, 10, map[string]any{"requires_approval": true}, nil)
			tick(t, env, s, dayStr(0), childHeaders(kid))
			untick(t, env, s, dayStr(0), childHeaders(kid))
			tick(t, env, s, dayStr(0), adminHeaders())
			wantBalance(t, env, kid, 10, "parent ticked it")
		})
	}
}

// Item 7: changing an earlier day counts the streak up to today.
func TestStreakAfterChangingAnEarlierDay(t *testing.T) {
	env, kid := kidSetup(t)
	sched := addDaily(t, env, kid, "required", 0, nil, nil)
	doneDays(t, env, sched, kid, -4, -3, -1)
	tick(t, env, sched, dayStr(0), childHeaders(kid))
	wantStreak(t, env, kid, 2, "gap two days ago")
	tick(t, env, sched, dayStr(-2), adminHeaders())
	wantStreak(t, env, kid, 5, "late tick")
	untick(t, env, sched, dayStr(-3), adminHeaders())
	wantStreak(t, env, kid, 3, "earlier day un-ticked")
	env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/excuse", sched), map[string]any{"date": dayStr(-3)}, adminHeaders(), http.StatusCreated)
	wantStreak(t, env, kid, 5, "earlier day excused")
}

// Item 9: a rejected chore isn't done.
func TestRejectedChoreBreaksStreak(t *testing.T) {
	env, kid := kidSetup(t)
	sched := addDaily(t, env, kid, "required", 0, map[string]any{"requires_approval": true}, nil)
	doneDays(t, env, sched, kid, -1)
	cc := tick(t, env, sched, dayStr(0), childHeaders(kid))
	wantStreak(t, env, kid, 2, "waiting")
	reject(t, env, cc)
	wantStreak(t, env, kid, 1, "rejected")
}

// Item 10: undoing a direct purchase leaves an older redeemed goal alone.
func TestUndoDirectPurchaseLeavesOldGoalAlone(t *testing.T) {
	env, kid := kidSetup(t)
	seedPoints(t, env, kid, 100)
	r := &model.Reward{Name: "Film", Cost: 20, Active: true, CreatedBy: 1}
	ctx := context.Background()
	if err := env.store.CreateReward(ctx, r); err != nil {
		t.Fatal(err)
	}
	res, err := env.db.Exec(`INSERT INTO reward_commitments (user_id, reward_id, target_cost) VALUES (?, ?, 20)`, kid, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	goal, _ := res.LastInsertId()
	if _, err := env.db.Exec(`INSERT INTO point_transactions (user_id, amount, reason, reference_id) VALUES (?, -20, 'commit_to_goal', ?)`, kid, goal); err != nil {
		t.Fatal(err)
	}
	fromGoal, err := env.store.RedeemReward(ctx, int64(kid), r.ID)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := env.store.RedeemReward(ctx, int64(kid), r.ID)
	if err != nil {
		t.Fatal(err)
	}
	status := func() (s string) {
		env.db.QueryRow(`SELECT status FROM reward_commitments WHERE id = ?`, goal).Scan(&s)
		return
	}
	undo := func(id int64) {
		t.Helper()
		env.expectStatus(t, "DELETE", fmt.Sprintf("/api/redemptions/%d", id), nil, adminHeaders(), http.StatusNoContent)
	}
	undo(direct.ID)
	if s := status(); s != model.CommitmentRedeemed {
		t.Fatalf("direct undo made the old goal %s", s)
	}
	wantBalance(t, env, kid, 80, "direct purchase refunded")
	undo(fromGoal.ID)
	if s := status(); s != model.CommitmentActive {
		t.Fatalf("goal undo left the goal %s", s)
	}
	if pv := getPoints(t, env, kid); pv.Balance != 80 || pv.Committed != 20 {
		t.Fatalf("goal purchase undone: balance %d saved %d", pv.Balance, pv.Committed)
	}
}

// Item 15 on a first-come chore: a sibling's copy opens and closes gates too.
func TestFirstComeChoreGatesForSibling(t *testing.T) {
	env, kid := kidSetup(t)
	sib := env.createChild(t, "Sib")
	var c map[string]any
	decodeBody(t, env.expectStatus(t, "POST", "/api/chores", map[string]any{"title": "Bins", "category": "required", "points_value": 3}, adminHeaders(), http.StatusCreated), &c)
	var ids []int64
	for _, u := range []int{kid, sib} {
		res, err := env.db.Exec(`INSERT INTO chore_schedules (chore_id, assigned_to, assignment_type, fcfs_group_id, specific_date) VALUES (?, ?, 'fcfs', 'g1', ?)`, int(c["id"].(float64)), u, dayStr(0))
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		ids = append(ids, id)
	}
	core := addDaily(t, env, sib, "core", 10, nil, nil)
	tick(t, env, core, dayStr(0), childHeaders(sib))
	wantBalance(t, env, sib, 0, "gate closed")
	for i := 0; i < 2; i++ {
		tick(t, env, ids[0], dayStr(0), childHeaders(kid))
		wantBalance(t, env, sib, 10, "sibling's Must do done for them")
		wantBalance(t, env, kid, 3, "finisher paid")
		wantStreak(t, env, sib, 1, "sibling's day complete")
		untick(t, env, ids[0], dayStr(0), childHeaders(kid))
		wantBalance(t, env, sib, 0, "undone again")
		wantBalance(t, env, kid, 0, "finisher undone")
		wantStreak(t, env, sib, 0, "sibling's day open again")
	}
}

// Item 3: re-ticking the next day, which goes to a parent, stays late.
func TestLateChoreRetickedNextDayStaysLate(t *testing.T) {
	env, kid := kidSetup(t)
	s := addDaily(t, env, kid, "required", 10, nil, lateSched)
	if _, err := env.db.Exec(`INSERT INTO chore_completions (chore_schedule_id, completed_by, status, completion_date, late_tick, uncompleted_at) VALUES (?, ?, 'approved', ?, 1, CURRENT_TIMESTAMP)`, s, kid, dayStr(-1)); err != nil {
		t.Fatal(err)
	}
	approve(t, env, tick(t, env, s, dayStr(-1), childHeaders(kid)))
	wantBalance(t, env, kid, 0, "still late")
}

// Item 8: the streak is held while someone is paused.
func TestPausedStreakHolds(t *testing.T) {
	env, kid := kidSetup(t)
	addDaily(t, env, kid, "required", 0, nil, nil)
	if _, err := env.db.Exec(`INSERT INTO user_streaks (user_id, current_streak, longest_streak) VALUES (?, 4, 4)`, kid); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`UPDATE users SET paused = 1 WHERE id = ?`, kid); err != nil {
		t.Fatal(err)
	}
	if err := env.store.RecalculateStreak(context.Background(), int64(kid), dayStr(0)); err != nil {
		t.Fatal(err)
	}
	wantStreak(t, env, kid, 4, "paused")
}

// Items 2 and 15: un-ticking a chore that unlocked nothing takes nothing.
func TestUntickOfUnrelatedChoreTakesNothing(t *testing.T) {
	env, kid := kidSetup(t)
	core := addDaily(t, env, kid, "core", 10, nil, nil)
	opt := addDaily(t, env, kid, "optional", 0, nil, nil)
	milestone(t, env, 1, 20)
	h := childHeaders(kid)
	tick(t, env, core, dayStr(0), h)
	wantBalance(t, env, kid, 30, "day done")
	// Paid a while ago, before the parent adds two more Must dos.
	if _, err := env.db.Exec(`UPDATE point_transactions SET created_at = datetime('now', '-1 hour')`); err != nil {
		t.Fatal(err)
	}
	must := addDaily(t, env, kid, "required", 0, nil, nil)
	waits := addDaily(t, env, kid, "required", 0, map[string]any{"requires_approval": true}, nil)
	for _, s := range []int64{opt, must, waits} {
		tick(t, env, s, dayStr(0), h)
		untick(t, env, s, dayStr(0), h)
		wantBalance(t, env, kid, 30, "un-ticked something that unlocked nothing")
	}
}

// Item 2: a streak split by an un-tick and joined by the re-tick has each
// milestone once.
func TestStreakBonusAfterSplitAndMerge(t *testing.T) {
	env, kid := kidSetup(t)
	sched := addDaily(t, env, kid, "required", 0, nil, nil)
	milestone(t, env, 2, 20)
	milestonesSince(t, env, -30)
	doneDays(t, env, sched, kid, -4, -3, -2, -1)
	tick(t, env, sched, dayStr(0), adminHeaders())
	wantBalance(t, env, kid, 20, "five days")
	untick(t, env, sched, dayStr(-2), adminHeaders())
	if _, err := env.store.PayStreakBonuses(context.Background(), int64(kid), dayStr(0)); err != nil { // the midnight recount
		t.Fatal(err)
	}
	wantBalance(t, env, kid, 40, "two streaks of two")
	tick(t, env, sched, dayStr(-2), adminHeaders())
	wantStreak(t, env, kid, 5, "joined again")
	wantBalance(t, env, kid, 20, "joined again")
}

// Item 2: deleting the only chore of a streak's first day doesn't make it a
// new streak.
func TestStreakBonusAfterScheduleDeleted(t *testing.T) {
	env, kid := kidSetup(t)
	addDaily(t, env, kid, "bonus", 0, nil, nil)
	first := addDaily(t, env, kid, "required", 0, nil, map[string]any{"end_date": dayStr(-2)})
	sched := addDaily(t, env, kid, "required", 0, nil, map[string]any{"start_date": dayStr(-1)})
	milestone(t, env, 2, 20)
	milestonesSince(t, env, -30)
	doneDays(t, env, first, kid, -2)
	doneDays(t, env, sched, kid, -1)
	tick(t, env, sched, dayStr(0), childHeaders(kid))
	wantBalance(t, env, kid, 20, "three days")
	if _, err := env.db.Exec(`DELETE FROM chore_schedules WHERE id = ?`, first); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.PayStreakBonuses(context.Background(), int64(kid), dayStr(0)); err != nil {
		t.Fatal(err)
	}
	wantBalance(t, env, kid, 20, "first day gone")
}

// Items 3 and 4: a rejected late try, and a first-come one, stay late when
// tried again another day.
func TestLateChoreStaysLateAfterItsRowIsCleared(t *testing.T) {
	env, kid := kidSetup(t)
	needs := addDaily(t, env, kid, "required", 10, map[string]any{"requires_approval": true}, lateSched)
	fcfs := addDaily(t, env, kid, "required", 7, nil, lateSched)
	if _, err := env.db.Exec(`UPDATE chore_schedules SET assignment_type = 'fcfs', fcfs_group_id = 'g' WHERE id = ?`, fcfs); err != nil {
		t.Fatal(err)
	}
	for sched, status := range map[int64]string{needs: "rejected", fcfs: "approved"} {
		if _, err := env.db.Exec(`INSERT INTO chore_completions (chore_schedule_id, completed_by, status, completion_date, late_tick) VALUES (?, ?, ?, ?, 1)`, sched, kid, status, dayStr(-1)); err != nil {
			t.Fatal(err)
		}
		untick(t, env, sched, dayStr(-1), adminHeaders())
		approve(t, env, tick(t, env, sched, dayStr(-1), childHeaders(kid)))
		wantBalance(t, env, kid, 0, status+" try, done again the next day")
	}
}
