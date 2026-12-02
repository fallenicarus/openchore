package api_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

// scheduleOn creates a chore assigned to userID on one date and returns the
// schedule ID. extra goes into the chore; sched into the schedule.
func (e *testEnv) scheduleOn(t *testing.T, title string, userID int, date string, extra, sched map[string]any) int {
	t.Helper()
	body := map[string]any{"title": title, "category": "core", "points_value": 5}
	for k, v := range extra {
		body[k] = v
	}
	resp := e.expectStatus(t, "POST", "/api/chores", body, adminHeaders(), http.StatusCreated)
	var chore map[string]any
	decodeBody(t, resp, &chore)
	sb := map[string]any{"assigned_to": userID, "specific_date": date}
	for k, v := range sched {
		sb[k] = v
	}
	resp = e.expectStatus(t, "POST", fmt.Sprintf("/api/chores/%d/schedules", int(chore["id"].(float64))), sb, adminHeaders(), http.StatusCreated)
	var s map[string]any
	decodeBody(t, resp, &s)
	return int(s["id"].(float64))
}

func dayOffset(days int) string {
	return time.Now().AddDate(0, 0, days).Format(model.DateFormat)
}

// A kid can tick off yesterday (or earlier this week) late; it waits for a
// parent, the evening time lock doesn't apply to a finished day, and the
// approval pays the points.
func TestLateTickByKidWaitsForParent(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	yesterday := dayOffset(-1)
	sid := env.scheduleOn(t, "Feed cat", kid, yesterday, nil, map[string]any{"available_at": "23:59"})
	path := fmt.Sprintf("/api/schedules/%d/complete", sid)

	resp := env.expectStatus(t, "POST", path, map[string]any{"completion_date": yesterday}, childHeaders(kid), http.StatusCreated)
	var cc model.ChoreCompletion
	decodeBody(t, resp, &cc)
	if cc.Status != model.StatusPending || cc.CompletionDate != yesterday {
		t.Fatalf("late kid tick = %+v, want pending on %s", cc, yesterday)
	}
	if b := env.balance(t, kid); b != 0 {
		t.Fatalf("points before approval = %d, want 0", b)
	}

	// The day shows as done (waiting) on that day, not today.
	resp = env.expectStatus(t, "GET", fmt.Sprintf("/api/users/%d/chores?date=%s", kid, yesterday), nil, childHeaders(kid), http.StatusOK)
	var day []model.ScheduledChore
	decodeBody(t, resp, &day)
	if len(day) != 1 || !day[0].Completed || !day[0].Available {
		t.Fatalf("yesterday's list = %+v, want one completed, available chore", day)
	}

	// The kid can take back a late tick that's still waiting.
	env.expectStatus(t, "DELETE", path+"?date="+yesterday, nil, childHeaders(kid), http.StatusNoContent).Body.Close()
	env.expectStatus(t, "POST", path, map[string]any{"completion_date": yesterday}, childHeaders(kid), http.StatusCreated).Body.Close()

	env.expectStatus(t, "POST", fmt.Sprintf("/api/completions/%d/approve", env.completionID(t, sid, yesterday)), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if b := env.balance(t, kid); b != 5 {
		t.Fatalf("points after approval = %d, want 5", b)
	}

	// Once a parent has signed it off, only a parent can undo the day.
	env.expectStatus(t, "DELETE", path+"?date="+yesterday, nil, childHeaders(kid), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "DELETE", path+"?date="+yesterday, nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if b := env.balance(t, kid); b != 0 {
		t.Fatalf("points after parent undo = %d, want 0", b)
	}
}

func (e *testEnv) completionID(t *testing.T, scheduleID int, date string) int64 {
	t.Helper()
	cc, err := e.store.GetCompletionForScheduleDate(context.Background(), int64(scheduleID), date)
	if err != nil || cc == nil {
		t.Fatalf("no completion for schedule %d on %s: %v", scheduleID, date, err)
	}
	return cc.ID
}

// A parent's late tick counts straight away; future days and (for kids)
// days before this week can't be ticked.
func TestLateTickLimits(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")

	old := dayOffset(-8) // always before both this week and yesterday
	sOld := env.scheduleOn(t, "Old", kid, old, nil, nil)
	env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", sOld), map[string]any{"completion_date": old}, childHeaders(kid), http.StatusUnprocessableEntity).Body.Close()
	resp := env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", sOld), map[string]any{"completion_date": old, "completed_by": kid}, adminHeaders(), http.StatusCreated)
	var cc model.ChoreCompletion
	decodeBody(t, resp, &cc)
	if cc.Status != model.StatusApproved {
		t.Fatalf("parent late tick status = %s, want approved", cc.Status)
	}

	tomorrow := dayOffset(1)
	sNext := env.scheduleOn(t, "Next", kid, tomorrow, nil, nil)
	for _, h := range []map[string]string{childHeaders(kid), adminHeaders()} {
		env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", sNext), map[string]any{"completion_date": tomorrow, "completed_by": kid}, h, http.StatusUnprocessableEntity).Body.Close()
	}
	env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", sNext), map[string]any{"completion_date": "nope"}, childHeaders(kid), http.StatusBadRequest).Body.Close()

	// Today's time lock still holds.
	if time.Now().Format("15:04") < "23:59" {
		sLock := env.scheduleOn(t, "Evening", kid, dayOffset(0), nil, map[string]any{"available_at": "23:59"})
		env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", sLock), map[string]any{"completion_date": dayOffset(0)}, childHeaders(kid), http.StatusUnprocessableEntity).Body.Close()
	}
}

// A missed-chore penalty is refunded when the day turns out to be done,
// charged again if that late tick is undone, and refunded again on a re-tick.
func TestLateTickRefundsMissedPenalty(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	yesterday := dayOffset(-1)
	sid := env.scheduleOn(t, "Brush teeth", kid, yesterday, map[string]any{"missed_penalty_value": 3}, nil)
	ctx := context.Background()
	if err := env.store.DebitMissedChore(ctx, int64(kid), int64(sid), 3, yesterday); err != nil {
		t.Fatal(err)
	}
	if b := env.balance(t, kid); b != -3 {
		t.Fatalf("after penalty = %d, want -3", b)
	}
	path := fmt.Sprintf("/api/schedules/%d/complete", sid)

	env.expectStatus(t, "POST", path, map[string]any{"completion_date": yesterday}, childHeaders(kid), http.StatusCreated).Body.Close()
	if b := env.balance(t, kid); b != -3 {
		t.Fatalf("waiting for approval = %d, want -3 (nothing refunded yet)", b)
	}
	env.expectStatus(t, "POST", fmt.Sprintf("/api/completions/%d/approve", env.completionID(t, sid, yesterday)), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if b := env.balance(t, kid); b != 5 {
		t.Fatalf("after approval = %d, want 5 (points, penalty refunded)", b)
	}
	// The checker never charges that day again: the penalty row is kept.
	if has, _ := env.store.HasMissedChorePenalty(ctx, int64(sid), yesterday); !has {
		t.Fatal("penalty row was removed")
	}

	env.expectStatus(t, "DELETE", path+"?date="+yesterday, nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if b := env.balance(t, kid); b != -3 {
		t.Fatalf("after parent undo = %d, want -3 (penalty charged again)", b)
	}
	env.expectStatus(t, "POST", path, map[string]any{"completion_date": yesterday, "completed_by": kid}, adminHeaders(), http.StatusCreated).Body.Close()
	if b := env.balance(t, kid); b != 5 {
		t.Fatalf("after parent re-tick = %d, want 5", b)
	}
	// Refunds and re-charges pair off, so the history doesn't list them.
	for _, tx := range getPoints(t, env, kid).Transactions {
		if tx["reason"] == model.ReasonMissedChore {
			t.Fatalf("history still shows a penalty: %+v", tx)
		}
	}
}

// A penalty a parent waived from the history stays waived when a late tick
// is undone.
func TestWaivedPenaltyNotRecharged(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	yesterday := dayOffset(-1)
	sid := env.scheduleOn(t, "Brush teeth", kid, yesterday, map[string]any{"missed_penalty_value": 3}, nil)
	if err := env.store.DebitMissedChore(context.Background(), int64(kid), int64(sid), 3, yesterday); err != nil {
		t.Fatal(err)
	}
	pen := getPoints(t, env, kid).newest(model.ReasonMissedChore)
	if pen == nil {
		t.Fatal("no penalty in history")
	}
	env.expectStatus(t, "POST", undoURL(pen), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	path := fmt.Sprintf("/api/schedules/%d/complete", sid)
	env.expectStatus(t, "POST", path, map[string]any{"completion_date": yesterday, "completed_by": kid}, adminHeaders(), http.StatusCreated).Body.Close()
	env.expectStatus(t, "DELETE", path+"?date="+yesterday, nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if b := env.balance(t, kid); b != 0 {
		t.Fatalf("balance = %d, want 0 (waived penalty stays waived)", b)
	}
}

// A weekly chore added today was never due on earlier days: it doesn't show
// there, so the daily checkers can't penalise it. An explicit start date
// still reaches back.
func TestNewWeeklyChoreStartsToday(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	yesterday := time.Now().AddDate(0, 0, -1)
	resp := env.expectStatus(t, "POST", "/api/chores", map[string]any{"title": "Daily", "category": "required", "points_value": 1}, adminHeaders(), http.StatusCreated)
	var chore map[string]any
	decodeBody(t, resp, &chore)
	cid := int(chore["id"].(float64))
	for dow := 0; dow < 7; dow++ {
		env.expectStatus(t, "POST", fmt.Sprintf("/api/chores/%d/schedules", cid), map[string]any{"assigned_to": kid, "day_of_week": dow}, adminHeaders(), http.StatusCreated).Body.Close()
	}
	list := func(date string) []model.ScheduledChore {
		resp := env.expectStatus(t, "GET", fmt.Sprintf("/api/users/%d/chores?date=%s", kid, date), nil, childHeaders(kid), http.StatusOK)
		var out []model.ScheduledChore
		decodeBody(t, resp, &out)
		return out
	}
	if got := list(yesterday.Format(model.DateFormat)); len(got) != 0 {
		t.Fatalf("yesterday = %+v, want nothing for a chore added today", got)
	}
	if got := list(dayOffset(0)); len(got) != 1 {
		t.Fatalf("today = %d chores, want 1", len(got))
	}

	backdated := env.scheduleOnWeekday(t, kid, int(yesterday.Weekday()), dayOffset(-30))
	got := list(yesterday.Format(model.DateFormat))
	if len(got) != 1 || got[0].ScheduleID != int64(backdated) {
		t.Fatalf("yesterday with start_date = %+v, want the backdated schedule", got)
	}
}

func (e *testEnv) scheduleOnWeekday(t *testing.T, userID, dow int, startDate string) int {
	t.Helper()
	resp := e.expectStatus(t, "POST", "/api/chores", map[string]any{"title": "Backdated", "category": "core"}, adminHeaders(), http.StatusCreated)
	var chore map[string]any
	decodeBody(t, resp, &chore)
	resp = e.expectStatus(t, "POST", fmt.Sprintf("/api/chores/%d/schedules", int(chore["id"].(float64))),
		map[string]any{"assigned_to": userID, "day_of_week": dow, "start_date": startDate}, adminHeaders(), http.StatusCreated)
	var s map[string]any
	decodeBody(t, resp, &s)
	return int(s["id"].(float64))
}

// Reports stop at yesterday: today isn't over yet.
func TestReportsSettledThroughYesterday(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	today := dayOffset(0)
	sid := env.scheduleOn(t, "Today", kid, today, nil, nil)
	env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", sid), map[string]any{"completion_date": today}, childHeaders(kid), http.StatusCreated).Body.Close()

	resp := env.expectStatus(t, "GET", "/api/admin/reports?period=week", nil, adminHeaders(), http.StatusOK)
	var rep struct {
		EndDate        string `json:"end_date"`
		SettledThrough string `json:"settled_through"`
		Kids           []struct {
			UserID         int `json:"user_id"`
			TotalCompleted int `json:"total_completed"`
		} `json:"kids"`
	}
	decodeBody(t, resp, &rep)
	want := dayOffset(-1)
	if mondayOf(time.Now()) == today {
		want = ""
	}
	if rep.SettledThrough != want {
		t.Fatalf("settled_through = %q, want %q", rep.SettledThrough, want)
	}
	if rep.EndDate < today {
		t.Fatalf("end_date = %s, want the period's end (on or after today)", rep.EndDate)
	}
	for _, k := range rep.Kids {
		if k.UserID == kid && k.TotalCompleted != 0 {
			t.Fatalf("today's completion counted: %+v", k)
		}
	}

	// A finished period is reported whole.
	last := time.Now().AddDate(0, 0, -7).Format(model.DateFormat)
	resp = env.expectStatus(t, "GET", "/api/admin/reports?period=week&date="+last, nil, adminHeaders(), http.StatusOK)
	decodeBody(t, resp, &rep)
	if rep.SettledThrough != rep.EndDate {
		t.Fatalf("last week settled_through = %q, want end_date %q", rep.SettledThrough, rep.EndDate)
	}
}

// Behaviours: parents keep a list and apply one in a tap; each application
// is a ledger row that shows in the history and can be undone.
func TestBehaviours(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")

	env.expectStatus(t, "POST", "/api/behaviours", map[string]any{"name": " ", "points": 5}, adminHeaders(), http.StatusBadRequest).Body.Close()
	env.expectStatus(t, "POST", "/api/behaviours", map[string]any{"name": "Zero", "points": 0}, adminHeaders(), http.StatusBadRequest).Body.Close()
	env.expectStatus(t, "POST", "/api/behaviours", map[string]any{"name": "Kind", "points": 5}, childHeaders(kid), http.StatusForbidden).Body.Close()

	resp := env.expectStatus(t, "POST", "/api/behaviours", map[string]any{"name": "Hitting", "points": -10}, adminHeaders(), http.StatusCreated)
	var bad model.Behaviour
	decodeBody(t, resp, &bad)
	resp = env.expectStatus(t, "POST", "/api/behaviours", map[string]any{"name": "Kind to sibling", "points": 5}, adminHeaders(), http.StatusCreated)
	var good model.Behaviour
	decodeBody(t, resp, &good)

	resp = env.expectStatus(t, "GET", "/api/behaviours", nil, adminHeaders(), http.StatusOK)
	var list []model.Behaviour
	decodeBody(t, resp, &list)
	if len(list) != 2 || list[0].ID != good.ID {
		t.Fatalf("list = %+v, want good behaviours first", list)
	}

	env.expectStatus(t, "POST", fmt.Sprintf("/api/behaviours/%d/apply", good.ID), map[string]any{"user_id": kid}, childHeaders(kid), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "POST", fmt.Sprintf("/api/behaviours/%d/apply", good.ID), map[string]any{"user_id": 999}, adminHeaders(), http.StatusNotFound).Body.Close()
	env.expectStatus(t, "POST", fmt.Sprintf("/api/behaviours/%d/apply", good.ID), map[string]any{"user_id": kid, "note": "shared toys"}, adminHeaders(), http.StatusCreated).Body.Close()
	env.expectStatus(t, "POST", fmt.Sprintf("/api/behaviours/%d/apply", bad.ID), map[string]any{"user_id": kid}, adminHeaders(), http.StatusCreated).Body.Close()
	if b := env.balance(t, kid); b != -5 {
		t.Fatalf("balance = %d, want -5", b)
	}

	row := getPoints(t, env, kid).newest(model.ReasonBehaviour)
	if row == nil || row["note"] != "Hitting" {
		t.Fatalf("newest behaviour row = %+v", row)
	}
	env.expectStatus(t, "POST", undoURL(row), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if b := env.balance(t, kid); b != 5 {
		t.Fatalf("after undo = %d, want 5", b)
	}

	// Renaming or deleting keeps the history as it was.
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/behaviours/%d", good.ID), map[string]any{"name": "Kind", "points": 3}, adminHeaders(), http.StatusOK).Body.Close()
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/behaviours/%d", good.ID), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/behaviours/%d", good.ID), nil, adminHeaders(), http.StatusNotFound).Body.Close()
	row = getPoints(t, env, kid).newest(model.ReasonBehaviour)
	if row == nil || row["note"] != "Kind to sibling — shared toys" || int(row["amount"].(float64)) != 5 {
		t.Fatalf("history after delete = %+v", row)
	}

	// Behaviour points count as adjustments in the reports.
	resp = env.expectStatus(t, "GET", "/api/admin/reports?period=week&date="+dayOffset(-7), nil, adminHeaders(), http.StatusOK)
	resp.Body.Close()
}

// Today layouts are set per person by a parent; the family display settings
// are readable by anyone signed in and validated on write.
func TestTodayLayoutAndDisplaySettings(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")

	resp := env.expectStatus(t, "GET", fmt.Sprintf("/api/users/%d", kid), nil, nil, http.StatusOK)
	var u model.User
	decodeBody(t, resp, &u)
	if u.TodayLayout != model.TodayLayoutList {
		t.Fatalf("new person layout = %q, want list", u.TodayLayout)
	}
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d", kid), map[string]any{"today_layout": "huge"}, adminHeaders(), http.StatusBadRequest).Body.Close()
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d", kid), map[string]any{"today_layout": "big"}, adminHeaders(), http.StatusOK).Body.Close()
	// Other edits keep it.
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d", kid), map[string]any{"name": "Kiddo"}, adminHeaders(), http.StatusOK).Body.Close()
	resp = env.expectStatus(t, "GET", fmt.Sprintf("/api/users/%d", kid), nil, nil, http.StatusOK)
	decodeBody(t, resp, &u)
	if u.TodayLayout != model.TodayLayoutBig || u.Name != "Kiddo" {
		t.Fatalf("after edits = %+v, want big layout kept", u)
	}

	var ds map[string]any
	resp = env.expectStatus(t, "GET", "/api/display-settings", nil, childHeaders(kid), http.StatusOK)
	decodeBody(t, resp, &ds)
	if ds["today_layout_mode"] != "parent" || ds["behaviours_on_today"] != true {
		t.Fatalf("defaults = %+v", ds)
	}
	env.expectStatus(t, "GET", "/api/display-settings", nil, nil, http.StatusUnauthorized).Body.Close()
	env.expectStatus(t, "PUT", "/api/admin/settings/today_layout_mode", map[string]any{"value": "sideways"}, adminHeaders(), http.StatusBadRequest).Body.Close()
	env.expectStatus(t, "PUT", "/api/admin/settings/behaviours_on_today", map[string]any{"value": "maybe"}, adminHeaders(), http.StatusBadRequest).Body.Close()
	env.expectStatus(t, "PUT", "/api/admin/settings/today_layout_mode", map[string]any{"value": "toggle"}, adminHeaders(), http.StatusOK).Body.Close()
	env.expectStatus(t, "PUT", "/api/admin/settings/behaviours_on_today", map[string]any{"value": "false"}, adminHeaders(), http.StatusOK).Body.Close()
	resp = env.expectStatus(t, "GET", "/api/display-settings", nil, childHeaders(kid), http.StatusOK)
	decodeBody(t, resp, &ds)
	if ds["today_layout_mode"] != "toggle" || ds["behaviours_on_today"] != false {
		t.Fatalf("after set = %+v", ds)
	}
}

// A parent can't delete the profile they're signed in to.
func TestCannotDeleteSelf(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	if _, err := env.db.Exec(`INSERT INTO users (name, avatar_url, role) VALUES ('Other parent', '', 'admin')`); err != nil {
		t.Fatal(err)
	}
	other := 2
	resp := env.expectStatus(t, "DELETE", "/api/users/1", nil, adminHeaders(), http.StatusConflict)
	var body map[string]string
	decodeBody(t, resp, &body)
	if body["error"] != "you can't delete your own profile while signed in to it" {
		t.Fatalf("error = %q", body["error"])
	}
	env.expectStatus(t, "DELETE", "/api/users/1", nil, sessionHeaders(other), http.StatusNoContent).Body.Close()
}
