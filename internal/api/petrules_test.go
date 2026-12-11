package api_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/api"
	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/webhook"
)

// Tests for the New farm pet ruleset (docs/pets.md). Classic is covered by
// pets_test.go, which runs unchanged.

func newRulesEnv(t *testing.T, newRules map[string]any) (*testEnv, int) {
	t.Helper()
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	env.enablePets(t)
	env.expectStatus(t, "POST", "/api/me/pet", map[string]any{"name": "Daisy", "species": "cow"}, childHeaders(kid), http.StatusCreated).Body.Close()
	body := map[string]any{"ruleset": "new"}
	if newRules != nil {
		body["new_rules"] = newRules
	}
	env.expectStatus(t, "PUT", "/api/admin/pets", body, adminHeaders(), http.StatusOK).Body.Close()
	return env, kid
}

func (e *testEnv) setPet(t *testing.T, set string, args ...any) {
	t.Helper()
	if _, err := e.db.Exec(`UPDATE pets SET `+set, args...); err != nil {
		t.Fatal(err)
	}
}

// meters returns health, food and joy as the kid sees them.
func (e *testEnv) meters(t *testing.T, kid int) (int, int, int) {
	t.Helper()
	p := e.myPet(t, kid)
	return int(p["health"].(float64)), int(p["fullness"].(float64)), int(p["joy"].(float64))
}

func (e *testEnv) tick(t *testing.T, kid, sid int, headers map[string]string) {
	t.Helper()
	e.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", sid), map[string]any{}, headers, http.StatusCreated).Body.Close()
}

func (e *testEnv) untick(t *testing.T, sid int, headers map[string]string) {
	t.Helper()
	e.expectStatus(t, "DELETE", fmt.Sprintf("/api/schedules/%d/complete?date=%s", sid, dayOffset(0)), nil, headers, http.StatusNoContent).Body.Close()
}

func newChecker(e *testEnv) *webhook.PetChecker {
	c := webhook.NewPetChecker(e.store)
	c.RemoveImage = api.RemovePetImage
	return c
}

func TestNewRulesFiveChoresGiveEqualShares(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	var sids []int
	for i := 0; i < 5; i++ {
		sids = append(sids, env.createScheduledChore(t, fmt.Sprintf("Chore %d", i), kid, nil))
	}
	h0, f0, _ := env.meters(t, kid) // 80 / 70
	for i, sid := range sids {
		env.tick(t, kid, sid, childHeaders(kid))
		h, f, _ := env.meters(t, kid)
		if h != h0+3*(i+1) || f != f0+4*(i+1) {
			t.Fatalf("after %d ticks: health %d food %d", i+1, h, f)
		}
	}
	// A full day shows no extra preview on top (Classic's ShowToday).
	if p := env.myPet(t, kid); p["healed_today"] == true {
		t.Fatalf("New rules showed Classic's preview: %v", p)
	}
	var rows int
	env.db.QueryRow(`SELECT COUNT(*) FROM point_transactions WHERE user_id = ? AND reason != ?`, kid, model.ReasonChoreComplete).Scan(&rows)
	if rows != 0 {
		t.Fatalf("pet rules wrote %d points rows", rows)
	}
}

func TestNewRulesFourChoresTotalExactly(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	a := env.scheduleOn(t, "A", kid, dayOffset(0), nil, map[string]any{"due_by": "23:57"})
	b := env.scheduleOn(t, "B", kid, dayOffset(0), nil, map[string]any{"due_by": "23:58"})
	c := env.scheduleOn(t, "C", kid, dayOffset(0), nil, map[string]any{"due_by": "23:59"})
	d := env.createScheduledChore(t, "D (no due time)", kid, nil)
	want := map[int]int{d: 3, a: 4, b: 4, c: 4} // 15 = 4,4,4,3 in due order
	h, f, _ := env.meters(t, kid)
	for _, sid := range []int{d, a, b, c} {
		env.tick(t, kid, sid, childHeaders(kid))
		nh, _, _ := env.meters(t, kid)
		if nh-h != want[sid] {
			t.Fatalf("schedule %d gave %d health, want %d", sid, nh-h, want[sid])
		}
		h = nh
	}
	h2, f2, _ := env.meters(t, kid)
	if h2 != 95 || f2-f != 20 {
		t.Fatalf("full day: health %d (want 95), food +%d (want 20)", h2, f2-f)
	}
}

func TestNewRulesReversals(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	sid := env.createScheduledChore(t, "Bed", kid, nil)
	approval := env.createScheduledChore(t, "Dishes", kid, map[string]any{"requires_approval": true})
	// Clamped grant: only 2 health fits; un-ticking takes back exactly that.
	env.setPet(t, `health = 98, fullness = 50`)
	env.tick(t, kid, sid, childHeaders(kid))
	if h, f, _ := env.meters(t, kid); h != 100 || f != 60 {
		t.Fatalf("after tick: %d %d", h, f)
	}
	env.untick(t, sid, childHeaders(kid))
	if h, f, _ := env.meters(t, kid); h != 98 || f != 50 {
		t.Fatalf("after un-tick: %d %d", h, f)
	}
	env.untick(t, sid, childHeaders(kid)) // repeat: nothing more taken
	if h, _, _ := env.meters(t, kid); h != 98 {
		t.Fatalf("second un-tick took more: %d", h)
	}
	// Re-ticking the same day (revives the completion) gives it again, once.
	env.tick(t, kid, sid, childHeaders(kid))
	env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", sid), map[string]any{}, childHeaders(kid), http.StatusConflict).Body.Close()
	if h, f, _ := env.meters(t, kid); h != 100 || f != 60 {
		t.Fatalf("after re-tick: %d %d", h, f)
	}

	// Pending counts as done; approval doesn't add again; rejection takes it back.
	env.setPet(t, `health = 50, fullness = 50`)
	env.tick(t, kid, approval, childHeaders(kid))
	if h, f, _ := env.meters(t, kid); h != 57 || f != 60 {
		t.Fatalf("pending tick: %d %d", h, f)
	}
	id := env.completionID(t, approval, dayOffset(0))
	env.expectStatus(t, "POST", fmt.Sprintf("/api/completions/%d/reject", id), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if h, f, _ := env.meters(t, kid); h != 50 || f != 50 {
		t.Fatalf("after reject: %d %d", h, f)
	}

	// Undo in the points history unchecks the chore and takes it back.
	env.untick(t, sid, adminHeaders())
	env.setPet(t, `health = 50, fullness = 50`)
	env.tick(t, kid, sid, adminHeaders())
	if h, _, _ := env.meters(t, kid); h != 58 { // 15 over Bed and Dishes: 8, 7
		t.Fatalf("parent tick: %d", h)
	}
	var txn int64
	if err := env.db.QueryRow(`SELECT id FROM point_transactions WHERE reason = ? AND reference_id = ?`,
		model.ReasonChoreComplete, env.completionID(t, sid, dayOffset(0))).Scan(&txn); err != nil {
		t.Fatal(err)
	}
	env.expectStatus(t, "POST", fmt.Sprintf("/api/points/transactions/%d/undo", txn), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if h, f, _ := env.meters(t, kid); h != 50 || f != 50 {
		t.Fatalf("after undo: %d %d", h, f)
	}
}

func TestNewRulesApprovalIsIdempotent(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	sid := env.createScheduledChore(t, "Dishes", kid, map[string]any{"requires_approval": true})
	env.setPet(t, `health = 50, fullness = 50`)
	env.tick(t, kid, sid, childHeaders(kid))
	id := env.completionID(t, sid, dayOffset(0))
	env.expectStatus(t, "POST", fmt.Sprintf("/api/completions/%d/approve", id), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if g, _, _ := env.store.ApplyPetGrant(context.Background(), id, int64(kid), 15, 20, 15, 20); g == nil || g.HealthDelta != 15 {
		t.Fatalf("grant record: %+v", g)
	}
	if h, f, _ := env.meters(t, kid); h != 65 || f != 70 {
		t.Fatalf("one chore of one should give 15/20 once: %d %d", h, f)
	}
}

func TestNewRulesLateAndOptionalTicksGiveNothing(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	past := env.scheduleOn(t, "Yesterday", kid, dayOffset(-1), nil, nil)
	pastKid := env.scheduleOn(t, "Yesterday too", kid, dayOffset(-1), nil, nil)
	opt := env.createScheduledChore(t, "Read", kid, map[string]any{"category": "optional"})
	bonus := env.createScheduledChore(t, "Extra", kid, map[string]any{"category": "bonus"})
	env.setPet(t, `health = 50, fullness = 50`)
	env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", past), map[string]any{"completion_date": dayOffset(-1)}, adminHeaders(), http.StatusCreated).Body.Close()
	env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", pastKid), map[string]any{"completion_date": dayOffset(-1)}, childHeaders(kid), http.StatusCreated).Body.Close()
	env.expectStatus(t, "POST", fmt.Sprintf("/api/completions/%d/approve", env.completionID(t, pastKid, dayOffset(-1))), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	env.tick(t, kid, opt, childHeaders(kid))
	env.tick(t, kid, bonus, childHeaders(kid))
	if h, f, _ := env.meters(t, kid); h != 50 || f != 50 {
		t.Fatalf("late/optional/bonus ticks changed the animal: %d %d", h, f)
	}
}

func TestNewRulesComebackZeroToFortyInTwoDays(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	env.setPet(t, `health = 0, fullness = 70`)
	day := func(n int) {
		var sids []int
		for i := 0; i < 5; i++ {
			sids = append(sids, env.createScheduledChore(t, fmt.Sprintf("Day %d chore %d", n, i), kid, nil))
		}
		for _, sid := range sids {
			env.tick(t, kid, sid, childHeaders(kid))
		}
	}
	day(1)
	if h, _, _ := env.meters(t, kid); h != 30 {
		t.Fatalf("day 1 with comeback: %d, want 30 (5 x 3 x 2)", h)
	}
	// Day 1 becomes yesterday: its chores and completions move back a day.
	if _, err := env.db.Exec(`UPDATE chore_schedules SET specific_date = ?`, dayOffset(-1)); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`UPDATE chore_completions SET completion_date = ?`, dayOffset(-1)); err != nil {
		t.Fatal(err)
	}
	env.setPet(t, `last_day_checked = ?`, dayOffset(-2))
	newChecker(env).CheckAt(context.Background(), time.Now())
	day(2)
	if h, _, _ := env.meters(t, kid); h != 51 {
		t.Fatalf("day 2: %d, want 51 (36, 42, then x1: 45, 48, 51)", h)
	}
}

func TestNewRulesNightlyFoodAndNoDeath(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	env.expectStatus(t, "PUT", "/api/admin/pets", map[string]any{"death_days": 2}, adminHeaders(), http.StatusOK).Body.Close()
	env.missChores(t, kid, time.Now(), -1, 0, 1, 2)
	env.setPet(t, `health = 12, fullness = 15, sick_days = 1, last_day_checked = ?`, dayOffset(-2))
	checker := newChecker(env)
	var died int
	checker.OnDeath = func(*model.Pet) { died++ }
	checker.CheckAt(context.Background(), time.Now()) // yesterday: food 15 -> 5, missed chore costs nothing
	h, f, _ := env.meters(t, kid)
	if h != 12 || f != 5 {
		t.Fatalf("night 1: health %d food %d, want 12 / 5", h, f)
	}
	for i := 1; i <= 3; i++ { // food at 0 each night: -5 health, never dies
		checker.CheckAt(context.Background(), time.Now().AddDate(0, 0, i))
	}
	p := env.myPet(t, kid)
	if p == nil || died != 0 {
		t.Fatalf("an animal died under the New rules (%d)", died)
	}
	if p["health"].(float64) != 0 || p["fullness"].(float64) != 0 || p["sick_days"].(float64) != 0 || p["hiding"] == true {
		t.Fatalf("after hungry nights: %v", p)
	}
	if p["days_left"] != nil {
		t.Fatalf("New rules showed a death countdown: %v", p)
	}
}

func TestNewRulesJoyFollowsBehaviour(t *testing.T) {
	cases := []struct {
		name   string
		points []int
		want   int
	}{
		{"net +1", []int{3, -2}, 70},
		{"net -1", []int{2, -3}, 30},
		{"net 0 logged", []int{2, -2}, 45},
		{"nothing logged", nil, 50},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env, kid := newRulesEnv(t, nil)
			for i, p := range tc.points {
				env.give(t, kid, env.behaviour(t, fmt.Sprintf("b%d", i), p))
			}
			env.setPet(t, `joy = 50, fullness = 80, last_day_checked = ?`, dayOffset(-1))
			newChecker(env).CheckAt(context.Background(), time.Now().AddDate(0, 0, 1)) // judges today
			if _, _, j := env.meters(t, kid); j != tc.want {
				t.Fatalf("joy %d, want %d", j, tc.want)
			}
		})
	}
}

func TestNewRulesJoyPick(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	pick := func(body map[string]any, want int) map[string]any {
		t.Helper()
		resp := env.expectStatus(t, "POST", "/api/me/pet/joy-pick", body, childHeaders(kid), want)
		var out map[string]any
		decodeBody(t, resp, &out)
		return out
	}
	pick(map[string]any{"choice": "hats", "item": "straw_hat"}, http.StatusUnprocessableEntity) // nothing waiting

	env.give(t, kid, env.behaviour(t, "Kind", 5))
	env.setPet(t, `joy = 90, last_day_checked = ?`, dayOffset(-1))
	checker := newChecker(env)
	checker.CheckAt(context.Background(), time.Now().AddDate(0, 0, 1))
	p := env.myPet(t, kid)
	if p["joy"].(float64) != 100 || p["joy_pick_pending"] != true {
		t.Fatalf("joy 100 should leave a pick waiting: %v", p)
	}
	// While it waits, joy stays at 100 whatever the day.
	env.give(t, kid, env.behaviour(t, "Rude", -5))
	checker.CheckAt(context.Background(), time.Now().AddDate(0, 0, 2))
	if _, _, j := env.meters(t, kid); j != 100 {
		t.Fatalf("joy moved while a pick waited: %d", j)
	}

	pick(map[string]any{"choice": "character", "item": "dragon"}, http.StatusUnprocessableEntity) // not in the parent's list
	pick(map[string]any{"choice": "hats", "item": "bandana"}, http.StatusUnprocessableEntity)     // not a hat
	out := pick(map[string]any{"choice": "hats", "item": "top_hat"}, http.StatusOK)
	got := out["pet"].(map[string]any)
	if got["joy"].(float64) != 40 || got["joy_pick_pending"] == true || got["accessory"] != "top_hat" {
		t.Fatalf("after the pick: %v", got)
	}
	if it := out["item"].(map[string]any); it["kind"] != "accessory" || it["expires_at"] != nil {
		t.Fatalf("recorded item: %v", it)
	}
	pick(map[string]any{"choice": "glasses", "item": "sunglasses"}, http.StatusUnprocessableEntity) // only one per 100
}

// pendingPick gives the kid a free pick to use.
func (e *testEnv) pickNow(t *testing.T, kid int, body map[string]any) map[string]any {
	t.Helper()
	e.setPet(t, `joy = 100, joy_pick_pending = 1`)
	resp := e.expectStatus(t, "POST", "/api/me/pet/joy-pick", body, childHeaders(kid), http.StatusOK)
	var out map[string]any
	decodeBody(t, resp, &out)
	return out["pet"].(map[string]any)
}

func petFile(id string) string { return "data/uploads/pets/" + id + ".png" }

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestNewRulesJoyItemsExpire(t *testing.T) {
	env, kid := newRulesEnv(t, map[string]any{"joy_item_days": 1,
		"free_joy_items": []string{"hats", "glasses", "bandana", "flower_crown", "coat", "character", "animal", "picture"}})
	ctx := context.Background()
	later := time.Now().AddDate(0, 0, 2)
	expire := func() {
		t.Helper()
		env.setPet(t, `last_day_checked = ?`, later.AddDate(0, 0, -1).Format(model.DateFormat))
		newChecker(env).CheckAt(ctx, later)
	}
	env.expectStatus(t, "POST", "/api/points/adjust", map[string]any{"user_id": kid, "amount": 500, "note": "seed"}, adminHeaders(), http.StatusNoContent).Body.Close()

	// Accessory: a bought hat is put back on; the free glasses go.
	env.expectStatus(t, "POST", fmt.Sprintf("/api/rewards/%d/redeem", env.petRewardID(t, kid, "accessory")), nil, childHeaders(kid), http.StatusCreated).Body.Close()
	bought := env.myPet(t, kid)["accessory"].(string)
	if p := env.pickNow(t, kid, map[string]any{"choice": "glasses", "item": "round_glasses"}); p["accessory"] != "round_glasses" {
		t.Fatalf("glasses not worn: %v", p)
	}
	expire()
	p := env.myPet(t, kid)
	if p["accessory"] != bought || len(p["items"].([]any)) != 1 || p["items"].([]any)[0] != bought {
		t.Fatalf("accessory expiry: %v", p)
	}
	expire() // each item goes back once; points items never expire
	if p := env.myPet(t, kid); len(p["items"].([]any)) != 1 {
		t.Fatalf("bought item expired: %v", p)
	}

	// Coat.
	coat := model.PetColors["cow"][1]
	if p := env.pickNow(t, kid, map[string]any{"choice": "coat", "color": coat}); p["color"] != coat {
		t.Fatalf("coat: %v", p)
	}
	// The farm lists the free item with when it goes away.
	if items, _ := env.myPet(t, kid)["joy_items"].([]any); len(items) != 1 ||
		items[0].(map[string]any)["kind"] != "coat" || items[0].(map[string]any)["expires_at"] == nil {
		t.Fatalf("joy_items: %v", items)
	}
	expire()
	if p := env.myPet(t, kid); p["color"] != nil && p["color"] != "" {
		t.Fatalf("coat expiry: %v", p)
	}

	// A different animal.
	if p := env.pickNow(t, kid, map[string]any{"choice": "animal", "species": "dog"}); p["species"] != "dog" {
		t.Fatalf("animal: %v", p)
	}
	expire()
	if p := env.myPet(t, kid); p["species"] != "cow" {
		t.Fatalf("animal expiry: %v", p)
	}

	// Character: back to the drawn animal, its file removed.
	p = env.pickNow(t, kid, map[string]any{"choice": "character", "item": "dragon"})
	dragon := p["sprite"].(string)
	t.Cleanup(func() { os.Remove(petFile(dragon)) })
	if p["character"] != "dragon" || !exists(petFile(dragon)) {
		t.Fatalf("character: %v", p)
	}
	expire()
	if p := env.myPet(t, kid); p["sprite"] != nil || exists(petFile(dragon)) {
		t.Fatalf("character expiry: %v (file kept %v)", p, exists(petFile(dragon)))
	}

	// Own picture over a bought one: the bought file is kept until the free
	// one goes back, then shown again; the free picture's file is removed.
	env.expectStatus(t, "POST", fmt.Sprintf("/api/rewards/%d/redeem", env.petRewardID(t, kid, "picture")),
		map[string]any{"pet": map[string]any{"image": spritePNG(t, 32, 32, false, 1)}}, childHeaders(kid), http.StatusCreated).Body.Close()
	mine := env.myPet(t, kid)["sprite"].(string)
	t.Cleanup(func() { os.Remove(petFile(mine)) })
	p = env.pickNow(t, kid, map[string]any{"choice": "picture", "image": spritePNG(t, 48, 48, false, 1)})
	free := p["sprite"].(string)
	t.Cleanup(func() { os.Remove(petFile(free)) })
	if free == mine || !exists(petFile(mine)) || !exists(petFile(free)) {
		t.Fatalf("picture pick: %v, kept file %v", p, exists(petFile(mine)))
	}
	expire()
	if p := env.myPet(t, kid); p["sprite"] != mine || exists(petFile(free)) || !exists(petFile(mine)) {
		t.Fatalf("picture expiry: %v free file %v", p, exists(petFile(free)))
	}

	// Own picture over the drawn animal: back to the drawn one.
	env.expectStatus(t, "PATCH", "/api/me/pet", map[string]any{"sprite": ""}, childHeaders(kid), http.StatusOK).Body.Close()
	p = env.pickNow(t, kid, map[string]any{"choice": "picture", "image": spritePNG(t, 40, 40, false, 1)})
	free = p["sprite"].(string)
	t.Cleanup(func() { os.Remove(petFile(free)) })
	expire()
	if p := env.myPet(t, kid); p["sprite"] != nil || exists(petFile(free)) {
		t.Fatalf("picture expiry to drawn animal: %v", p)
	}

	// Points purchases never made joy items.
	var n int
	env.db.QueryRow(`SELECT COUNT(*) FROM pet_joy_items`).Scan(&n)
	if n != 6 {
		t.Fatalf("joy items recorded: %d, want 6 (the free picks only)", n)
	}
}

func TestNewRulesTreatPlayCostJoy(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	env.expectStatus(t, "POST", "/api/points/adjust", map[string]any{"user_id": kid, "amount": 100, "note": "seed"}, adminHeaders(), http.StatusNoContent).Body.Close()
	treat := fmt.Sprintf("/api/rewards/%d/redeem", env.petRewardID(t, kid, "treat"))
	play := fmt.Sprintf("/api/rewards/%d/redeem", env.petRewardID(t, kid, "play"))

	env.setPet(t, `joy = 79, fullness = 50`)
	env.expectStatus(t, "POST", treat, nil, childHeaders(kid), http.StatusUnprocessableEntity).Body.Close()
	env.setPet(t, `joy = 85`)
	env.expectStatus(t, "POST", treat, nil, childHeaders(kid), http.StatusCreated).Body.Close()
	if _, f, j := env.meters(t, kid); j != 75 || f != 50 {
		t.Fatalf("treat: food %d joy %d, want 50 / 75", f, j)
	}
	env.setPet(t, `joy = 90`)
	env.expectStatus(t, "POST", play, nil, childHeaders(kid), http.StatusCreated).Body.Close()
	if _, f, j := env.meters(t, kid); j != 80 || f != 50 {
		t.Fatalf("play: food %d joy %d, want 50 / 80", f, j)
	}
	if b := env.balance(t, kid); b != 100 {
		t.Fatalf("treat/play cost points: balance %d", b)
	}
	// Play is still refused when very sick; nothing is spent.
	env.setPet(t, `joy = 90, health = 10`)
	env.expectStatus(t, "POST", play, nil, childHeaders(kid), http.StatusUnprocessableEntity).Body.Close()
	if _, _, j := env.meters(t, kid); j != 90 {
		t.Fatalf("refused play spent joy: %d", j)
	}
	// Nothing hides under New, so a stale missed day doesn't block play.
	env.setPet(t, `health = 80, last_missed_date = ?`, dayOffset(-1))
	env.createScheduledChore(t, "Not done", kid, nil)
	env.expectStatus(t, "POST", play, nil, childHeaders(kid), http.StatusCreated).Body.Close()
}

func TestNewRulesFeedGiftPlaydateRefused(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	env.expectStatus(t, "POST", "/api/points/adjust", map[string]any{"user_id": kid, "amount": 100, "note": "seed"}, adminHeaders(), http.StatusNoContent).Body.Close()
	resp := env.expectStatus(t, "GET", "/api/rewards", nil, childHeaders(kid), http.StatusOK)
	var rewards []map[string]any
	decodeBody(t, resp, &rewards)
	for _, r := range rewards {
		if a := r["pet_action"]; a == "feed" || a == "gift" || a == "playdate" {
			t.Fatalf("%s reward shown under New", a)
		}
	}
	for _, action := range []string{"feed", "gift", "playdate"} {
		var id int
		if err := env.db.QueryRow(`SELECT id FROM rewards WHERE pet_action = ?`, action).Scan(&id); err != nil {
			t.Fatal(err)
		}
		env.expectStatus(t, "POST", fmt.Sprintf("/api/rewards/%d/redeem", id), map[string]any{"pet": map[string]any{"friend": "f1:1", "link": 1}}, childHeaders(kid), http.StatusUnprocessableEntity).Body.Close()
	}
	if b := env.balance(t, kid); b != 100 {
		t.Fatalf("refused care cost points: %d", b)
	}
}

// Switching to New clears a Classic "hiding": nothing hides under New, so an
// animal that missed chores yesterday comes straight out (and can play),
// and the New nightly check never makes it hide again.
func TestNewRulesSwitchClearsHiding(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	env.enablePets(t)
	env.expectStatus(t, "POST", "/api/me/pet", map[string]any{"name": "Daisy", "species": "cow"}, childHeaders(kid), http.StatusCreated).Body.Close()
	env.createScheduledChore(t, "Make bed", kid, nil) // today's chore, not done
	env.setPet(t, `last_missed_date = ?, joy = 90`, dayOffset(-1))
	if p := env.myPet(t, kid); p["hiding"] != true {
		t.Fatalf("Classic should hide after a missed day: %v", p)
	}

	env.expectStatus(t, "PUT", "/api/admin/pets", map[string]any{"ruleset": "new"}, adminHeaders(), http.StatusOK).Body.Close()
	p := env.myPet(t, kid)
	if p["hiding"] == true || p["mood"] == "hiding" || p["can_play"] != true {
		t.Fatalf("still hiding under New: %v", p)
	}
	var missed *string
	env.db.QueryRow(`SELECT last_missed_date FROM pets`).Scan(&missed)
	if missed != nil {
		t.Fatalf("last_missed_date kept: %v", *missed)
	}
	// Play (paid with joy) isn't refused for hiding.
	env.expectStatus(t, "POST", fmt.Sprintf("/api/rewards/%d/redeem", env.petRewardID(t, kid, "play")), nil, childHeaders(kid), http.StatusCreated).Body.Close()

	// A Classic missed day written by a check that raced the switch is
	// ignored on the farm and cleared by the next New night.
	env.setPet(t, `last_missed_date = ?, last_day_checked = ?`, dayOffset(-1), dayOffset(-2))
	if p := env.myPet(t, kid); p["hiding"] == true {
		t.Fatalf("hiding under New: %v", p)
	}
	newChecker(env).CheckAt(context.Background(), time.Now())
	env.db.QueryRow(`SELECT last_missed_date FROM pets`).Scan(&missed)
	if missed != nil {
		t.Fatalf("New night left last_missed_date: %v", *missed)
	}
	if p := env.myPet(t, kid); p["hiding"] == true {
		t.Fatalf("hiding after a New night: %v", p)
	}
}

// A free item is never skipped over when it expires: an expiring pick over
// a forever one goes back to the forever one (whose picture is kept), and a
// coat picked on a free animal is undone without stopping the animal from
// going back.
func TestNewRulesStackedJoyItems(t *testing.T) {
	all := []string{"hats", "glasses", "bandana", "flower_crown", "coat", "character", "animal", "picture"}
	env, kid := newRulesEnv(t, map[string]any{"joy_item_days": 0, "free_joy_items": all})
	ctx := context.Background()
	later := time.Now().AddDate(0, 0, 2)
	expire := func() {
		t.Helper()
		env.setPet(t, `last_day_checked = ?`, later.AddDate(0, 0, -1).Format(model.DateFormat))
		newChecker(env).CheckAt(ctx, later)
	}
	setDays := func(n int) {
		env.expectStatus(t, "PUT", "/api/admin/pets", map[string]any{"new_rules": map[string]any{"joy_item_days": n}}, adminHeaders(), http.StatusOK).Body.Close()
	}
	colors := model.PetColors["cow"]

	// Forever coat, then an expiring coat: expiry puts the forever coat back.
	env.pickNow(t, kid, map[string]any{"choice": "coat", "color": colors[1]})
	setDays(1)
	env.pickNow(t, kid, map[string]any{"choice": "coat", "color": colors[2]})
	expire()
	if p := env.myPet(t, kid); p["color"] != colors[1] {
		t.Fatalf("expiring coat over a forever one went back to %v, want %s", p["color"], colors[1])
	}

	// Forever character, then an expiring picture: the character's file is
	// kept and it comes back.
	setDays(0)
	dragon := env.pickNow(t, kid, map[string]any{"choice": "character", "item": "dragon"})["sprite"].(string)
	t.Cleanup(func() { os.Remove(petFile(dragon)) })
	setDays(1)
	free := env.pickNow(t, kid, map[string]any{"choice": "picture", "image": spritePNG(t, 48, 48, false, 1)})["sprite"].(string)
	t.Cleanup(func() { os.Remove(petFile(free)) })
	if !exists(petFile(dragon)) {
		t.Fatal("forever character's picture deleted while an expiring picture covers it")
	}
	expire()
	if p := env.myPet(t, kid); p["sprite"] != dragon || p["character"] != "dragon" || !exists(petFile(dragon)) || exists(petFile(free)) {
		t.Fatalf("after the picture expired: %v (dragon file %v, free file %v)", p, exists(petFile(dragon)), exists(petFile(free)))
	}
	env.expectStatus(t, "PATCH", "/api/me/pet", map[string]any{"sprite": ""}, childHeaders(kid), http.StatusOK).Body.Close()

	// Expiring animal, then an expiring coat on it: both go back.
	env.pickNow(t, kid, map[string]any{"choice": "animal", "species": "dog"})
	dogCoat := model.PetColors["dog"][1]
	env.pickNow(t, kid, map[string]any{"choice": "coat", "color": dogCoat})
	if p := env.myPet(t, kid); p["species"] != "dog" || p["color"] != dogCoat {
		t.Fatalf("dog coat: %v", p)
	}
	expire()
	if p := env.myPet(t, kid); p["species"] != "cow" || p["color"] != colors[1] {
		t.Fatalf("animal + coat expiry: %v, want cow %s", p, colors[1])
	}
}

// An excused chore counts as done for the animal: it gives its share like a
// tick (once), a full day with it reaches the full total, and taking the
// excuse away takes the share back.
func TestNewRulesExcusedChoreGivesShare(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	a := env.scheduleOn(t, "A", kid, dayOffset(0), nil, map[string]any{"due_by": "23:58"})
	b := env.scheduleOn(t, "B", kid, dayOffset(0), nil, map[string]any{"due_by": "23:59"})
	env.setPet(t, `health = 50, fullness = 50`)
	excuse := fmt.Sprintf("/api/schedules/%d/excuse", a)
	env.expectStatus(t, "POST", excuse, map[string]any{"date": dayOffset(0), "reason": "ill"}, adminHeaders(), http.StatusCreated).Body.Close()
	if h, f, _ := env.meters(t, kid); h != 58 || f != 60 {
		t.Fatalf("after excuse: %d %d, want 58 / 60", h, f)
	}
	env.expectStatus(t, "POST", excuse, map[string]any{"date": dayOffset(0), "reason": "ill"}, adminHeaders(), http.StatusCreated).Body.Close()
	env.tick(t, kid, b, childHeaders(kid))
	if h, f, _ := env.meters(t, kid); h != 65 || f != 70 {
		t.Fatalf("full day with an excuse: %d %d, want 65 / 70", h, f)
	}
	env.untick(t, a, adminHeaders()) // the excuse is taken away
	if h, f, _ := env.meters(t, kid); h != 57 || f != 60 {
		t.Fatalf("after removing the excuse: %d %d, want 57 / 60", h, f)
	}
	env.untick(t, a, adminHeaders())
	if h, _, _ := env.meters(t, kid); h != 57 {
		t.Fatalf("second removal took more: %d", h)
	}

	// Excusing a chore already ticked keeps its one grant.
	env.untick(t, b, childHeaders(kid))
	env.tick(t, kid, b, childHeaders(kid))
	h0, _, _ := env.meters(t, kid)
	env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/excuse", b), map[string]any{"date": dayOffset(0)}, adminHeaders(), http.StatusCreated).Body.Close()
	if h, _, _ := env.meters(t, kid); h != h0 {
		t.Fatalf("excusing a ticked chore gave again: %d -> %d", h0, h)
	}
}

func TestNewRulesTreatRefusedWhenVerySick(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	env.expectStatus(t, "POST", "/api/points/adjust", map[string]any{"user_id": kid, "amount": 100, "note": "seed"}, adminHeaders(), http.StatusNoContent).Body.Close()
	treat := fmt.Sprintf("/api/rewards/%d/redeem", env.petRewardID(t, kid, "treat"))
	env.setPet(t, `joy = 90, health = 14`)
	resp := env.expectStatus(t, "POST", treat, nil, childHeaders(kid), http.StatusUnprocessableEntity)
	var out map[string]any
	decodeBody(t, resp, &out)
	if msg, _ := out["error"].(string); !strings.Contains(msg, "too poorly for treats") {
		t.Fatalf("refusal: %v", out)
	}
	if _, _, j := env.meters(t, kid); j != 90 {
		t.Fatalf("refused treat spent joy: %d", j)
	}
	env.setPet(t, `health = 15`)
	env.expectStatus(t, "POST", treat, nil, childHeaders(kid), http.StatusCreated).Body.Close()

	// Classic is unchanged: a very sick animal still gets its treat.
	env.expectStatus(t, "PUT", "/api/admin/pets", map[string]any{"ruleset": "classic"}, adminHeaders(), http.StatusOK).Body.Close()
	env.setPet(t, `health = 10`)
	env.expectStatus(t, "POST", treat, nil, childHeaders(kid), http.StatusCreated).Body.Close()
}

// A first-come chore a sibling took drops out of the other kid's split, so
// the rest grow; shares already given stay, and a kid's day never goes over
// the full-day setting, even when the chore comes back.
func TestNewRulesFirstComeSplit(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	alice := env.createChild(t, "Alice")
	bob := env.createChild(t, "Bob")
	env.enablePets(t)
	for _, kid := range []int{alice, bob} {
		env.expectStatus(t, "POST", "/api/me/pet", map[string]any{"name": "Pet", "species": "cow"}, childHeaders(kid), http.StatusCreated).Body.Close()
	}
	env.expectStatus(t, "PUT", "/api/admin/pets", map[string]any{"ruleset": "new"}, adminHeaders(), http.StatusOK).Body.Close()
	resp := env.expectStatus(t, "POST", "/api/chores", map[string]any{"title": "Empty dryer", "category": "core"}, adminHeaders(), http.StatusCreated)
	var c map[string]any
	decodeBody(t, resp, &c)
	trig := env.createTrigger(t, int(c["id"].(float64)), map[string]any{"assignment_type": "fcfs"})
	if got := fireTriggerStatus(t, env, trig["uuid"].(string)); got != http.StatusCreated {
		t.Fatalf("fire trigger: %d", got)
	}
	copyOf := func(kid int) int {
		var id int
		if err := env.db.QueryRow(`SELECT id FROM chore_schedules WHERE assigned_to = ? AND fcfs_group_id IS NOT NULL`, kid).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	aFCFS, bFCFS := copyOf(alice), copyOf(bob)
	a1 := env.scheduleOn(t, "A1", alice, dayOffset(0), nil, map[string]any{"due_by": "23:57"})
	a2 := env.scheduleOn(t, "A2", alice, dayOffset(0), nil, map[string]any{"due_by": "23:58"})
	a3 := env.scheduleOn(t, "A3", alice, dayOffset(0), nil, map[string]any{"due_by": "23:59"})
	env.setPet(t, `health = 50, fullness = 50`)

	step := func(sid, wantH, wantF int) {
		t.Helper()
		env.tick(t, alice, sid, childHeaders(alice))
		if h, f, _ := env.meters(t, alice); h != wantH || f != wantF {
			t.Fatalf("after schedule %d: %d %d, want %d / %d", sid, h, f, wantH, wantF)
		}
	}
	step(a1, 54, 55) // 15 / 20 over 4 chores: 4 / 5
	env.tick(t, bob, bFCFS, childHeaders(bob))
	step(a2, 60, 63) // the dryer is Bob's: 11 / 15 over 2: 6 / 8
	step(a3, 65, 70) // 5 / 7: the full day exactly
	// Bob un-ticks; the dryer is Alice's to do, but her day is already full.
	env.untick(t, bFCFS, childHeaders(bob))
	step(aFCFS, 65, 70)
	var grants int
	env.db.QueryRow(`SELECT COALESCE(SUM(base_health), 0) FROM pet_completion_grants WHERE user_id = ?`, alice).Scan(&grants)
	if grants > 15 {
		t.Fatalf("Alice's day went over the full total: %d", grants)
	}
}

// "Treats unlocked!" goes up when joy crosses up to the unlock line, stays
// down once seen while joy stays above, and goes up again after a fall and
// another crossing.
func TestNewRulesTreatsUnlockedNotice(t *testing.T) {
	env, kid := newRulesEnv(t, nil)
	env.expectStatus(t, "POST", "/api/points/adjust", map[string]any{"user_id": kid, "amount": 100, "note": "seed"}, adminHeaders(), http.StatusNoContent).Body.Close()
	treat := fmt.Sprintf("/api/rewards/%d/redeem", env.petRewardID(t, kid, "treat"))
	checker := newChecker(env)
	unlocked := func() bool { return env.myPet(t, kid)["treats_unlocked"] == true }
	env.give(t, kid, env.behaviour(t, "Kind", 5))
	crossToday := func(from int) {
		t.Helper()
		env.setPet(t, `joy = ?, fullness = 80, last_day_checked = ?`, from, dayOffset(-1))
		checker.CheckAt(context.Background(), time.Now().AddDate(0, 0, 1)) // judges today: +20
	}

	crossToday(70)
	if _, _, j := env.meters(t, kid); j != 90 || !unlocked() {
		t.Fatalf("crossing to %d didn't raise the notice", j)
	}
	env.expectStatus(t, "POST", "/api/me/pet/treats-seen", nil, childHeaders(kid), http.StatusNoContent).Body.Close()
	if unlocked() {
		t.Fatal("seen notice still up")
	}
	// Staying above (a night with nothing logged) doesn't raise it again.
	env.setPet(t, `last_day_checked = ?`, dayOffset(-2))
	checker.CheckAt(context.Background(), time.Now())
	if _, _, j := env.meters(t, kid); j != 90 || unlocked() {
		t.Fatalf("staying above at %d raised it again", j)
	}
	// Starting at the line, the same +20 isn't a crossing.
	crossToday(80)
	if unlocked() {
		t.Fatal("80 -> 100 raised it")
	}
	env.setPet(t, `joy_pick_pending = 0`)
	// Two treats take joy below the line; crossing again raises it.
	env.setPet(t, `joy = 85`)
	env.expectStatus(t, "POST", treat, nil, childHeaders(kid), http.StatusCreated).Body.Close()
	env.expectStatus(t, "POST", treat, nil, childHeaders(kid), http.StatusUnprocessableEntity).Body.Close() // 75: locked
	crossToday(75)
	if !unlocked() {
		t.Fatal("crossing again didn't raise it")
	}
	// Spending joy below the line takes an unseen notice down too.
	env.expectStatus(t, "POST", treat, nil, childHeaders(kid), http.StatusCreated).Body.Close()
	if unlocked() {
		t.Fatal("spent treat left the notice up")
	}
}
