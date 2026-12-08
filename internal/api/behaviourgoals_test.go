package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/bonus"
	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

func (e *testEnv) goal(t *testing.T, userID int, body map[string]any) model.BehaviourGoal {
	t.Helper()
	resp := e.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d/behaviour-goal", userID), body, adminHeaders(), http.StatusOK)
	var g model.BehaviourGoal
	decodeBody(t, resp, &g)
	return g
}

func (e *testEnv) give(t *testing.T, userID int, behaviourID int64) {
	t.Helper()
	e.expectStatus(t, "POST", fmt.Sprintf("/api/behaviours/%d/apply", behaviourID), map[string]any{"user_id": userID}, adminHeaders(), http.StatusCreated).Body.Close()
}

func (e *testEnv) today(t *testing.T, userID int) model.BehaviourToday {
	t.Helper()
	resp := e.expectStatus(t, "GET", "/api/me/behaviours/today", nil, childHeaders(userID), http.StatusOK)
	var d model.BehaviourToday
	decodeBody(t, resp, &d)
	return d
}

func (e *testEnv) bonusRows(t *testing.T, userID int) int {
	t.Helper()
	var n int
	if err := e.db.QueryRow(`SELECT COUNT(*) FROM point_transactions WHERE user_id = ? AND idempotency_key LIKE 'behaviour_bonus:%'`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *testEnv) bonusStatus(t *testing.T, userID int) model.BonusStatus {
	t.Helper()
	resp := e.expectStatus(t, "GET", fmt.Sprintf("/api/users/%d/bonus-status", userID), nil, adminHeaders(), http.StatusOK)
	var s model.BonusStatus
	decodeBody(t, resp, &s)
	return s
}

func TestBehaviourGoalRoutesAreParentOnlyAndValidated(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	env.showBehaviours(t, kid, true)

	for _, c := range [][2]string{
		{"GET", "/api/admin/behaviour-goals"},
		{"PUT", fmt.Sprintf("/api/users/%d/behaviour-goal", kid)},
		{"GET", fmt.Sprintf("/api/users/%d/bonus-status", kid)},
	} {
		env.expectStatus(t, c[0], c[1], map[string]any{"target": 5}, childHeaders(kid), http.StatusForbidden).Body.Close()
	}
	// A kid whose behaviours are off has no behaviour day.
	env.showBehaviours(t, kid, false)
	env.expectStatus(t, "GET", "/api/me/behaviours/today", nil, childHeaders(kid), http.StatusForbidden).Body.Close()
	env.showBehaviours(t, kid, true)

	path := fmt.Sprintf("/api/users/%d/behaviour-goal", kid)
	for _, bad := range []map[string]any{
		{}, {"target": -1}, {"target": 1001}, {"bonus": 5000}, {"wall_mode": "everything"},
	} {
		env.expectStatus(t, "PUT", path, bad, adminHeaders(), http.StatusBadRequest).Body.Close()
	}
	env.expectStatus(t, "PUT", "/api/users/99999/behaviour-goal", map[string]any{"target": 3}, adminHeaders(), http.StatusNotFound).Body.Close()

	// Defaults: everything off, wall hidden. Giving some fields keeps the rest.
	var list []model.BehaviourGoal
	decodeBody(t, env.expectStatus(t, "GET", "/api/admin/behaviour-goals", nil, adminHeaders(), http.StatusOK), &list)
	for _, g := range list {
		if g.Target != 0 || g.Bonus != 0 || g.IncludeChores || g.WallMode != "hidden" {
			t.Fatalf("default goal = %+v", g)
		}
	}
	env.goal(t, kid, map[string]any{"target": 6, "bonus": 3})
	g := env.goal(t, kid, map[string]any{"wall_mode": "net"})
	if g.Target != 6 || g.Bonus != 3 || g.WallMode != "net" || g.IncludeChores {
		t.Fatalf("goal after partial updates = %+v", g)
	}
}

func TestBehaviourDayAndBonusPaidOnce(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	env.showBehaviours(t, kid, true)
	kind := env.behaviour(t, "Kind words", 2)
	help := env.behaviour(t, "Helped", 3)
	rude := env.behaviour(t, "Interrupting", -2)

	// No target: nothing to pay and no progress.
	env.give(t, kid, kind)
	d := env.today(t, kid)
	if d.Target != 0 || d.BonusPaid || d.Net != 2 {
		t.Fatalf("day without a target = %+v", d)
	}

	env.goal(t, kid, map[string]any{"target": 6, "bonus": 3})
	env.give(t, kid, kind) // 4
	env.give(t, kid, rude) // 2
	d = env.today(t, kid)
	if d.Positive != 4 || d.Negative != -2 || d.Net != 2 || d.Counted != 2 || d.BonusPaid {
		t.Fatalf("day = %+v", d)
	}
	if len(d.Log) != 2 || d.Log[0].Name != "Kind words" || d.Log[0].Count != 2 || d.Log[0].Points != 4 {
		t.Fatalf("log = %+v", d.Log)
	}

	env.give(t, kid, help) // 5
	env.give(t, kid, help) // 8: reached
	if env.bonusRows(t, kid) != 1 {
		t.Fatalf("bonus rows after reaching = %d, want 1", env.bonusRows(t, kid))
	}
	env.give(t, kid, help)
	env.give(t, kid, help)
	if env.bonusRows(t, kid) != 1 {
		t.Fatalf("bonus rows after more points = %d, want 1", env.bonusRows(t, kid))
	}
	d = env.today(t, kid)
	if !d.BonusPaid || d.Net != 14 {
		t.Fatalf("day after bonus = %+v (the bonus is not part of the net)", d)
	}
	for _, l := range d.Log {
		if strings.Contains(l.Name, "bonus") {
			t.Fatalf("bonus listed as a behaviour: %+v", d.Log)
		}
	}
	// 2+2-2+3*4 = 14 behaviour points, plus one 3-point bonus, in the balance.
	var balance int
	env.db.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM point_transactions WHERE user_id = ?`, kid).Scan(&balance)
	if balance != 17 {
		t.Fatalf("balance = %d, want 17", balance)
	}
}

func TestBehaviourBonusNotPaidTwiceConcurrently(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	help := env.behaviour(t, "Helped", 5)
	env.goal(t, kid, map[string]any{"target": 5, "bonus": 2})
	// Put the points in without the in-line award, as chore points would arrive.
	env.db.Exec(`INSERT INTO point_transactions (user_id, amount, reason, reference_id, note) VALUES (?, 5, 'behaviour', ?, 'Helped')`, kid, help)

	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			env.store.AwardBonusIfReached(context.Background(), int64(kid), time.Now())
			bonus.Check(context.Background(), env.store, time.Now())
		}()
	}
	wg.Wait()
	if n := env.bonusRows(t, kid); n != 1 {
		t.Fatalf("bonus rows = %d, want 1", n)
	}
}

func TestBehaviourBonusApprovedRequestPaysAndUndoAsksParent(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	env.showBehaviours(t, kid, true)
	help := env.behaviour(t, "Helped", 4)
	env.goal(t, kid, map[string]any{"target": 4, "bonus": 3})

	// A kid asks; approving it reaches the target and pays.
	r := env.ask(t, kid, help)
	env.expectStatus(t, "POST", fmt.Sprintf("/api/behaviour-requests/%d/approve", r.ID), nil, adminHeaders(), http.StatusOK).Body.Close()
	if env.bonusRows(t, kid) != 1 {
		t.Fatal("approving the request that reached the target did not pay the bonus")
	}
	if s := env.bonusStatus(t, kid); !s.Paid || s.BelowTarget || s.BonusAmount != 3 {
		t.Fatalf("status = %+v", s)
	}

	// A parent undoes the behaviour: the bonus stays, and the status says it
	// no longer matches so the parent can choose.
	var txnID int64
	env.db.QueryRow(`SELECT id FROM point_transactions WHERE user_id = ? AND reason = 'behaviour' AND idempotency_key IS NULL`, kid).Scan(&txnID)
	env.expectStatus(t, "POST", fmt.Sprintf("/api/points/transactions/%d/undo", txnID), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	s := env.bonusStatus(t, kid)
	if !s.Paid || !s.BelowTarget || s.BonusTxnID == 0 || s.Counted != 0 {
		t.Fatalf("status after undo = %+v", s)
	}
	var balance int
	env.db.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM point_transactions WHERE user_id = ?`, kid).Scan(&balance)
	if balance != 3 {
		t.Fatalf("bonus was taken without the parent choosing: balance %d", balance)
	}

	// The parent takes the bonus back: it leaves the history and is not paid again today.
	env.expectStatus(t, "POST", fmt.Sprintf("/api/points/transactions/%d/undo", s.BonusTxnID), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if s := env.bonusStatus(t, kid); s.Paid || s.BelowTarget {
		t.Fatalf("status after taking it back = %+v", s)
	}
	env.give(t, kid, help)
	env.give(t, kid, help)
	if d := env.today(t, kid); d.BonusPaid {
		t.Fatalf("a bonus the parent took back was paid again: %+v", d)
	}
	env.db.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM point_transactions WHERE user_id = ?`, kid).Scan(&balance)
	if balance != 8 {
		t.Fatalf("balance = %d, want 8 (two behaviours, no bonus)", balance)
	}
}

func TestBehaviourTargetCanCountChores(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	env.showBehaviours(t, kid, true)
	help := env.behaviour(t, "Helped", 2)
	env.goal(t, kid, map[string]any{"target": 6, "bonus": 5})
	env.give(t, kid, help)
	env.db.Exec(`INSERT INTO point_transactions (user_id, amount, reason, note) VALUES (?, 4, 'chore_complete', '')`, kid)

	// Behaviours only: 2 of 6, chore points ignored, no bonus.
	bonus.Check(context.Background(), env.store, time.Now())
	if d := env.today(t, kid); d.Counted != 2 || d.BonusPaid {
		t.Fatalf("behaviours-only day = %+v", d)
	}
	// With chores: 2 + 4 reaches 6; the worker pays it.
	env.goal(t, kid, map[string]any{"include_chores": true})
	d := env.today(t, kid)
	if d.Counted != 6 || !d.IncludeChores || d.Net != 2 {
		t.Fatalf("day with chores = %+v (net stays behaviours only)", d)
	}
	if !d.BonusPaid {
		t.Fatal("changing the setting did not pay a target that is already met")
	}
	if env.bonusRows(t, kid) != 1 {
		t.Fatalf("bonus rows = %d", env.bonusRows(t, kid))
	}
}

func TestWallShowsOnlyTheNumberAParentAllowed(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Secretname")
	other := env.createChild(t, "Other")
	kind := env.behaviour(t, "Zorgblat words", 3)
	rude := env.behaviour(t, "Grumbleflux", -2)
	env.give(t, kid, kind)
	env.give(t, kid, kind)
	env.give(t, kid, rude)
	env.give(t, other, kind)
	env.goal(t, kid, map[string]any{"target": 5, "bonus": 7})

	wall := func() (model.WallSettings, string) {
		resp := env.expectStatus(t, "GET", "/api/wallpapers", nil, nil, http.StatusOK)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		var w model.WallSettings
		if err := json.Unmarshal(body, &w); err != nil {
			t.Fatal(err)
		}
		return w, string(body)
	}

	// Hidden by default: no badge and no trace of behaviours.
	w, raw := wall()
	if len(w.BehaviourBadges) != 0 {
		t.Fatalf("badges before a parent chose any: %+v", w.BehaviourBadges)
	}
	env.goal(t, kid, map[string]any{"wall_mode": "net"})
	w, raw = wall()
	if len(w.BehaviourBadges) != 1 || w.BehaviourBadges[0].UserID != int64(kid) || w.BehaviourBadges[0].Value != 4 || w.BehaviourBadges[0].Mode != "net" {
		t.Fatalf("net badge = %+v", w.BehaviourBadges)
	}
	for _, leak := range []string{"Zorgblat", "Grumbleflux", "bonus", "target", "\"positive\":", "-2"} {
		if strings.Contains(raw, leak) {
			t.Fatalf("public /wallpapers leaks %q: %s", leak, raw)
		}
	}
	env.goal(t, kid, map[string]any{"wall_mode": "positive"})
	if w, _ = wall(); len(w.BehaviourBadges) != 1 || w.BehaviourBadges[0].Value != 6 {
		t.Fatalf("positive badge = %+v", w.BehaviourBadges)
	}
	// A person switched off the wall gets no badge, whatever the mode.
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d/wall-prefs", kid), map[string]any{"show_on_wall": false}, adminHeaders(), http.StatusOK).Body.Close()
	if w, _ = wall(); len(w.BehaviourBadges) != 0 {
		t.Fatalf("badge for someone hidden from the wall: %+v", w.BehaviourBadges)
	}
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d/wall-prefs", kid), map[string]any{"show_on_wall": true}, adminHeaders(), http.StatusOK).Body.Close()
	env.goal(t, kid, map[string]any{"wall_mode": "hidden"})
	if w, _ = wall(); len(w.BehaviourBadges) != 0 {
		t.Fatalf("badge after Hidden: %+v", w.BehaviourBadges)
	}
}

func TestBehaviourDayStopsAtLocalMidnight(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tz database")
	}
	old := time.Local
	time.Local = ny
	defer func() { time.Local = old }()

	add := func(utc string, amount int) {
		t.Helper()
		if _, err := env.db.Exec(`INSERT INTO point_transactions (user_id, amount, reason, note, created_at) VALUES (?, ?, 'behaviour', 'Helped', ?)`, kid, amount, utc); err != nil {
			t.Fatal(err)
		}
	}
	// 23:59:59 on Dec 6 (EST) and 00:00:00 on Dec 7.
	add("2026-12-07 04:59:59", 5)
	add("2026-12-07 05:00:00", 2)
	ctx := context.Background()
	at := func(s string) model.BehaviourToday {
		now, _ := time.Parse(time.RFC3339, s)
		d, err := env.store.BehaviourDay(ctx, int64(kid), now)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if d := at("2026-12-07T15:00:00Z"); d.Date != "2026-12-07" || d.Net != 2 {
		t.Fatalf("Dec 7 = %+v, want only the row after midnight", d)
	}
	if d := at("2026-12-07T04:30:00Z"); d.Date != "2026-12-06" || d.Net != 5 {
		t.Fatalf("Dec 6 evening = %+v, want only the row before midnight", d)
	}
	// Spring-forward day (23 hours long): Mar 8 2026 starts 05:00Z, Mar 9 starts 04:00Z.
	add("2026-03-09 03:59:59", 1)
	add("2026-03-09 04:00:00", 10)
	if d := at("2026-03-08T20:00:00Z"); d.Date != "2026-03-08" || d.Net != 1 {
		t.Fatalf("DST day = %+v", d)
	}
	if d := at("2026-03-09T20:00:00Z"); d.Net != 10 {
		t.Fatalf("day after DST = %+v", d)
	}
}

// A bonus the worker pays just after midnight for the day before belongs to
// that day: today's card and the keep-or-take-back prompt must not see it.
func TestBonusPaidAfterMidnightBelongsToTheDayBefore(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tz database")
	}
	old := time.Local
	time.Local = ny
	defer func() { time.Local = old }()
	env.goal(t, kid, map[string]any{"target": 5, "bonus": 3})
	// 5 points at 23:58 on Dec 6 (04:58Z on Dec 7), noticed at 00:05 on Dec 7.
	env.db.Exec(`INSERT INTO point_transactions (user_id, amount, reason, note, created_at) VALUES (?, 5, 'behaviour', 'Helped', '2026-12-07 04:58:00')`, kid)
	ctx := context.Background()
	yesterday, _ := time.Parse(time.RFC3339, "2026-12-07T04:59:00Z")
	if paid, err := env.store.AwardBonusIfReached(ctx, int64(kid), yesterday); err != nil || !paid {
		t.Fatalf("yesterday's bonus: paid=%v err=%v", paid, err)
	}
	now, _ := time.Parse(time.RFC3339, "2026-12-07T05:05:00Z")
	today, _ := env.store.BehaviourDay(ctx, int64(kid), now)
	if today.BonusPaid || today.Counted != 0 {
		t.Fatalf("today shows yesterday's bonus: %+v", today)
	}
	if st, _ := env.store.BonusStatusFor(ctx, int64(kid), now); st.Paid || st.BelowTarget {
		t.Fatalf("today's bonus status = %+v", st)
	}
	if y, _ := env.store.BehaviourDay(ctx, int64(kid), yesterday); !y.BonusPaid {
		t.Fatalf("yesterday does not show its bonus: %+v", y)
	}
	// Today's own bonus is separate and still pays once.
	env.db.Exec(`INSERT INTO point_transactions (user_id, amount, reason, note, created_at) VALUES (?, 6, 'behaviour', 'Helped', '2026-12-07 06:00:00')`, kid)
	later, _ := time.Parse(time.RFC3339, "2026-12-07T07:00:00Z")
	if paid, _ := env.store.AwardBonusIfReached(ctx, int64(kid), later); !paid {
		t.Fatal("today's bonus was not paid")
	}
	if env.bonusRows(t, kid) != 2 {
		t.Fatalf("bonus rows = %d, want one per day", env.bonusRows(t, kid))
	}
}

// Some zones skip midnight on a daylight-saving day (Santiago, 2026-09-06).
func TestFamilyDayWhenMidnightDoesNotExist(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skip("no tz database")
	}
	old := time.Local
	time.Local = loc
	defer func() { time.Local = old }()
	noon := time.Date(2026, 9, 6, 12, 0, 0, 0, loc)
	start, end, date := store.FamilyDay(noon)
	if date != "2026-09-06" {
		t.Fatalf("date = %s", date)
	}
	s, _ := time.ParseInLocation("2006-01-02 15:04:05", start, time.UTC)
	e, _ := time.ParseInLocation("2006-01-02 15:04:05", end, time.UTC)
	if s.In(loc).Format("2006-01-02") != "2026-09-06" || e.In(loc).Format("2006-01-02") != "2026-09-07" {
		t.Fatalf("window %s .. %s is %s .. %s locally", start, end, s.In(loc), e.In(loc))
	}
	if h := e.Sub(s); h > 24*time.Hour {
		t.Fatalf("day is %v long", h)
	}
}
