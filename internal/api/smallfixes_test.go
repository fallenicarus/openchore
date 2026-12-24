package api_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// A field sent empty is cleared; a field left out is kept.
func TestUpdateChoreClearsDescriptionAndMinutes(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	env.expectStatus(t, "POST", "/api/chores", map[string]any{
		"title": "Dishes", "category": "core", "description": "Wash them", "estimated_minutes": 15,
	}, adminHeaders(), http.StatusCreated)

	update := func(body map[string]any) map[string]any {
		t.Helper()
		env.expectStatus(t, "PUT", "/api/chores/1", body, adminHeaders(), http.StatusOK)
		return env.getJSON(t, "/api/chores/1", adminHeaders())
	}

	got := update(map[string]any{"title": "Plates"})
	if got["description"] != "Wash them" || got["estimated_minutes"] != float64(15) {
		t.Fatalf("left-out fields changed: %v", got)
	}
	got = update(map[string]any{"description": "", "estimated_minutes": 0})
	if got["description"] != "" {
		t.Errorf("description = %v, want it cleared", got["description"])
	}
	if v, ok := got["estimated_minutes"]; ok && v != nil {
		t.Errorf("estimated_minutes = %v, want none", v)
	}
	if got["title"] != "Plates" {
		t.Errorf("title = %v, want Plates", got["title"])
	}
}

func TestUpdateRewardStockAndPrice(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	env.expectStatus(t, "POST", "/api/rewards", map[string]any{"name": "Movie", "cost": 10, "stock": 3}, adminHeaders(), http.StatusCreated)

	stock := func() any {
		t.Helper()
		r, err := env.store.GetReward(t.Context(), 1)
		if err != nil {
			t.Fatal(err)
		}
		if r.Stock == nil {
			return nil
		}
		return *r.Stock
	}
	put := func(body map[string]any, want int) {
		t.Helper()
		env.expectStatus(t, "PUT", "/api/rewards/1", body, adminHeaders(), want)
	}

	put(map[string]any{"name": "Movie night"}, http.StatusOK)
	if stock() != 3 {
		t.Fatalf("stock = %v, want 3 kept when left out", stock())
	}
	put(map[string]any{"stock": 0}, http.StatusOK)
	if stock() != 0 {
		t.Fatalf("stock = %v, want 0", stock())
	}
	put(map[string]any{"stock": nil}, http.StatusOK)
	if stock() != nil {
		t.Fatalf("stock = %v, want unlimited", stock())
	}
	for _, bad := range []map[string]any{{"cost": 0}, {"cost": -5}, {"stock": -1}, {"stock": "lots"}} {
		put(bad, http.StatusBadRequest)
	}
	env.expectStatus(t, "POST", "/api/rewards", map[string]any{"name": "Bad", "cost": 5, "stock": -1}, adminHeaders(), http.StatusBadRequest)
}

func TestPerKidPriceMustBePositive(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	env.expectStatus(t, "POST", "/api/points/adjust", map[string]any{"user_id": kid, "amount": 100, "note": "seed"}, adminHeaders(), http.StatusNoContent)
	env.expectStatus(t, "POST", "/api/rewards", map[string]any{"name": "Movie", "cost": 10}, adminHeaders(), http.StatusCreated)

	assign := func(price any, want int) {
		t.Helper()
		env.expectStatus(t, "PUT", "/api/rewards/1/assignments", map[string]any{
			"assignments": []map[string]any{{"user_id": kid, "custom_cost": price}},
		}, adminHeaders(), want)
	}
	assign(-20, http.StatusBadRequest)
	assign(0, http.StatusBadRequest)
	assign(5, http.StatusNoContent)

	// A bad price saved before the check existed counts as no custom price.
	if _, err := env.db.Exec(`UPDATE reward_assignments SET custom_cost = -20`); err != nil {
		t.Fatal(err)
	}
	var rewards []map[string]any
	decodeBody(t, env.expectStatus(t, "GET", "/api/rewards", nil, childHeaders(kid), http.StatusOK), &rewards)
	if len(rewards) != 1 || rewards[0]["effective_cost"] != float64(10) {
		t.Errorf("kid sees %v, want effective_cost 10", rewards)
	}
	env.expectStatus(t, "POST", "/api/rewards/1/redeem", nil, childHeaders(kid), http.StatusCreated)
	if b := env.balance(t, kid); b != 90 {
		t.Errorf("balance = %d, want 90", b)
	}
	var c map[string]any
	decodeBody(t, env.expectStatus(t, "POST", "/api/rewards/1/commit", nil, childHeaders(kid), http.StatusCreated), &c)
	if c["target_cost"] != float64(10) {
		t.Errorf("savings target = %v, want 10", c["target_cost"])
	}
}

// Only the person whose chore it is, or a parent, adds the photo, and a kid's
// photo must be one uploaded here.
func TestPhotoPermissions(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	sibling := env.createChild(t, "Sibling")
	sid := env.createScheduledChore(t, "Room", kid, map[string]any{"requires_approval": true})
	today := time.Now().Format("2006-01-02")
	complete := fmt.Sprintf("/api/schedules/%d/complete", sid)

	outside := []string{"https://evil.example/x.jpg", "//evil.example/x.jpg", "javascript:alert(1)", "/uploads/../secret", "/uploads/", `/uploads/\evil`, "/api/users"}
	for _, u := range outside {
		env.expectStatus(t, "POST", complete, map[string]any{"photo_url": u}, childHeaders(kid), http.StatusBadRequest)
	}
	env.expectStatus(t, "POST", complete, map[string]any{"photo_url": "/uploads/mine.jpg"}, childHeaders(kid), http.StatusCreated)

	id := env.completionID(t, sid, today)
	path := fmt.Sprintf("/api/completions/%d/photo", id)
	photo := func() string { return env.completion(t, id).PhotoURL }

	env.expectStatus(t, "PUT", path, map[string]any{"photo_url": "/uploads/theirs.jpg"}, childHeaders(sibling), http.StatusForbidden)
	for _, u := range outside {
		env.expectStatus(t, "PUT", path, map[string]any{"photo_url": u}, childHeaders(kid), http.StatusBadRequest)
	}
	if photo() != "/uploads/mine.jpg" {
		t.Fatalf("photo = %q, want the kid's own", photo())
	}
	env.expectStatus(t, "PUT", path, map[string]any{"photo_url": "/uploads/better.jpg"}, childHeaders(kid), http.StatusOK)

	// Un-ticking and re-ticking must not get an outside photo in either.
	env.expectStatus(t, "DELETE", complete+"?date="+today, nil, childHeaders(kid), http.StatusNoContent)
	env.expectStatus(t, "POST", complete, map[string]any{"photo_url": outside[0]}, childHeaders(kid), http.StatusBadRequest)
	env.expectStatus(t, "POST", complete, map[string]any{}, childHeaders(kid), http.StatusCreated)
	if photo() != "/uploads/better.jpg" {
		t.Fatalf("photo = %q after a re-tick", photo())
	}

	// Parents and other apps (API tokens) may link a camera's own picture.
	env.expectStatus(t, "PUT", path, map[string]any{"photo_url": "https://cam.example/x.jpg"}, adminHeaders(), http.StatusOK)
	env.expectStatus(t, "PUT", path, map[string]any{"photo_url": "javascript:alert(1)"}, adminHeaders(), http.StatusBadRequest)
}
