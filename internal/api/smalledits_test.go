package api_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/pet"
)

// A parent-only behaviour shows on a kid's list but can't be asked for; an
// edit that doesn't send the flag keeps it.
func TestParentOnlyBehaviourCantBeRequested(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	env.showBehaviours(t, kid, true)
	resp := env.expectStatus(t, "POST", "/api/behaviours", map[string]any{"name": "Hitting", "points": -10, "parent_only": true}, adminHeaders(), http.StatusCreated)
	var b model.Behaviour
	decodeBody(t, resp, &b)
	if !b.ParentOnly {
		t.Fatalf("parent_only not saved: %+v", b)
	}
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/behaviours/%d", b.ID), map[string]any{"name": "Hitting", "points": -15}, adminHeaders(), http.StatusOK).Body.Close()

	resp = env.expectStatus(t, "GET", "/api/me/behaviours", nil, childHeaders(kid), http.StatusOK)
	var list []model.Behaviour
	decodeBody(t, resp, &list)
	if len(list) != 1 || !list[0].ParentOnly || list[0].Points != -15 {
		t.Fatalf("kid list: %+v", list)
	}
	env.expectStatus(t, "POST", "/api/me/behaviour-requests", map[string]any{"behaviour_id": b.ID}, childHeaders(kid), http.StatusForbidden).Body.Close()
	// A parent can still give it.
	env.expectStatus(t, "POST", fmt.Sprintf("/api/behaviours/%d/apply", b.ID), map[string]any{"user_id": kid}, adminHeaders(), http.StatusCreated).Body.Close()

	// Switched off again, kids can ask.
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/behaviours/%d", b.ID), map[string]any{"name": "Hitting", "points": -15, "parent_only": false}, adminHeaders(), http.StatusOK).Body.Close()
	env.ask(t, kid, b.ID)
}

// A parent can reset an animal to a new pet's meters, out of sickness and
// hiding, keeping its name; kids can't.
func TestResetFarmPet(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	env.enablePets(t)
	reset := fmt.Sprintf("/api/admin/users/%d/pet/reset", kid)
	env.expectStatus(t, "POST", reset, nil, adminHeaders(), http.StatusNotFound).Body.Close()
	env.expectStatus(t, "POST", "/api/me/pet", map[string]any{"name": "Daisy", "species": "cow"}, childHeaders(kid), http.StatusCreated).Body.Close()

	ctx := context.Background()
	p, err := env.store.GetPetForUser(ctx, int64(kid))
	if err != nil || p == nil {
		t.Fatalf("get pet: %v", err)
	}
	prevDay, prevSick := p.LastDayChecked, p.SickDays
	missed := "2000-01-01"
	p.Health, p.Fullness, p.Joy, p.SickDays, p.LastMissedDate = 10, 0, 5, 3, &missed
	if ok, err := env.store.SavePetDay(ctx, p, prevDay, prevSick); err != nil || !ok {
		t.Fatalf("make sick: %v %v", ok, err)
	}

	env.expectStatus(t, "POST", reset, nil, childHeaders(kid), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "POST", reset, nil, adminHeaders(), http.StatusNoContent).Body.Close()
	got, _ := env.store.GetPetForUser(ctx, int64(kid))
	if got.Health != pet.StartHealth || got.Fullness != pet.StartFullness || got.Joy != pet.StartJoy ||
		got.SickDays != 0 || got.LastMissedDate != nil || got.Name != "Daisy" || got.LastDayChecked != prevDay {
		t.Fatalf("after reset: %+v", got)
	}
}
