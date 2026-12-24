package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/liftedkilt/openchore/internal/model"
)

func withPin(h map[string]string, pin string) map[string]string {
	out := map[string]string{"X-Profile-Pin": pin}
	for k, v := range h {
		out[k] = v
	}
	return out
}

func decode[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	defer resp.Body.Close()
	var v T
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (e *testEnv) kidWithPin(t *testing.T, name, pin string, pinFor ...string) int {
	t.Helper()
	body := map[string]any{"name": name, "role": "child", "pin": pin}
	if pinFor != nil {
		body["pin_for"] = pinFor
	}
	u := decode[model.User](t, e.expectStatus(t, "POST", "/api/users", body, adminHeaders(), http.StatusCreated))
	return int(u.ID)
}

// lockProfile has a kid's PIN asked for when their profile is opened.
func (e *testEnv) lockProfile(t *testing.T, kid int) {
	t.Helper()
	e.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d", kid), map[string]any{"pin_for": []string{"open", "rewards"}}, adminHeaders(), http.StatusOK).Body.Close()
}

func (e *testEnv) addPoints(t *testing.T, kid, points int) {
	t.Helper()
	e.expectStatus(t, "POST", "/api/points/adjust", map[string]any{"user_id": kid, "amount": points, "note": "x"}, adminHeaders(), http.StatusNoContent).Body.Close()
}

func (e *testEnv) reward(t *testing.T, name string, cost int, extra map[string]any) int {
	t.Helper()
	body := map[string]any{"name": name, "cost": cost}
	for k, v := range extra {
		body[k] = v
	}
	return int(decode[model.Reward](t, e.expectStatus(t, "POST", "/api/rewards", body, adminHeaders(), http.StatusCreated)).ID)
}

func errCode(t *testing.T, resp *http.Response) string {
	t.Helper()
	code, _ := decode[map[string]any](t, resp)["code"].(string)
	return code
}

// By default a kid's PIN is for choosing rewards only: the profile opens
// with one tap, and the server refuses the redemption without the PIN.
func TestKidPinDefaultsToRewardsOnly(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.kidWithPin(t, "Mia", "4321")
	env.addPoints(t, kid, 100)
	rw := env.reward(t, "Film", 30, nil)
	path := fmt.Sprintf("/api/rewards/%d/redeem", rw)
	h := sessionHeaders(kid)

	env.login(t, kid, "", http.StatusOK).Body.Close()
	if c := errCode(t, env.expectStatus(t, "POST", path, nil, h, http.StatusForbidden)); c != "pin_required" {
		t.Fatalf("code = %q", c)
	}
	if c := errCode(t, env.expectStatus(t, "POST", path, nil, withPin(h, "1111"), http.StatusForbidden)); c != "incorrect_pin" {
		t.Fatalf("code = %q", c)
	}
	if b := env.balance(t, kid); b != 100 {
		t.Fatalf("balance = %d after refusals", b)
	}
	env.expectStatus(t, "POST", path, nil, withPin(h, "4321"), http.StatusCreated).Body.Close()
	if b := env.balance(t, kid); b != 70 {
		t.Fatalf("balance = %d, want 70", b)
	}
	// Goals aren't behind it unless a parent says so.
	env.expectStatus(t, "POST", fmt.Sprintf("/api/rewards/%d/commit", env.reward(t, "Bike", 500, nil)), nil, h, http.StatusCreated).Body.Close()
}

// Each switch guards every route it names, and only those.
func TestKidPinSwitches(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.kidWithPin(t, "Mia", "4321", "goals", "care", "animal")
	env.addPoints(t, kid, 300)
	h := sessionHeaders(kid)
	ok := withPin(h, "4321")
	env.expectStatus(t, "PUT", "/api/admin/pets", map[string]any{"enabled": true}, adminHeaders(), http.StatusOK).Body.Close()
	env.expectStatus(t, "POST", "/api/me/pet", map[string]any{"name": "Moo", "species": "cow"}, h, http.StatusCreated).Body.Close()

	needs := func(method, path string, body any) {
		t.Helper()
		if c := errCode(t, env.expectStatus(t, method, path, body, h, http.StatusForbidden)); c != "pin_required" {
			t.Fatalf("%s %s: code %q", method, path, c)
		}
	}
	bike := env.reward(t, "Bike", 100, nil)
	commit := fmt.Sprintf("/api/rewards/%d/commit", bike)
	needs("POST", commit, nil)
	goal := decode[model.RewardCommitment](t, env.expectStatus(t, "POST", commit, nil, ok, http.StatusCreated))
	base := fmt.Sprintf("/api/commitments/%d", goal.ID)
	needs("POST", base+"/contribute", map[string]any{"amount": 5})
	needs("PUT", base+"/auto-contribute", map[string]any{"percent": 5})
	needs("DELETE", base, nil)

	needs("PATCH", "/api/me/pet", map[string]any{"name": "Boo"})
	needs("PATCH", "/api/me/pet", map[string]any{"sprite": ""})
	env.expectStatus(t, "PATCH", "/api/me/pet", map[string]any{"accessory": ""}, h, http.StatusOK).Body.Close()
	env.expectStatus(t, "PATCH", "/api/me/pet", map[string]any{"name": "Boo"}, ok, http.StatusOK).Body.Close()

	needs("POST", "/api/me/pet/joy-pick", map[string]any{"choice": "coat"})
	for _, rw := range decode[[]model.Reward](t, env.expectStatus(t, "GET", "/api/rewards", nil, h, http.StatusOK)) {
		path := fmt.Sprintf("/api/rewards/%d/redeem", rw.ID)
		switch rw.PetAction {
		case "feed", "treat", "play":
			needs("POST", path, nil)
		case "accessory":
			// "rewards" is off for this kid.
			if rw.PetItem == "bandana" {
				env.expectStatus(t, "POST", path, nil, h, http.StatusCreated).Body.Close()
			}
		}
	}

	// Only a parent changes the switches.
	up := fmt.Sprintf("/api/users/%d", kid)
	env.expectStatus(t, "PUT", up, map[string]any{"pin_for": []string{}}, h, http.StatusForbidden).Body.Close()
	env.expectStatus(t, "PUT", up, map[string]any{"pin_for": []string{"fly"}}, adminHeaders(), http.StatusBadRequest).Body.Close()
	env.expectStatus(t, "PUT", up, map[string]any{"pin_for": []string{}}, adminHeaders(), http.StatusOK).Body.Close()
	env.expectStatus(t, "DELETE", base, nil, h, http.StatusNoContent).Body.Close()
	env.login(t, kid, "", http.StatusOK).Body.Close()
	env.expectStatus(t, "PUT", up, map[string]any{"pin_for": []string{"open"}}, adminHeaders(), http.StatusOK).Body.Close()
	env.login(t, kid, "", http.StatusUnauthorized).Body.Close()
}

// Wrong tries add up across every place the PIN is asked for, including
// changing it: a profile that opens with a tap mustn't be a way to guess.
func TestKidPinLockoutIsShared(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.kidWithPin(t, "Mia", "4321")
	env.addPoints(t, kid, 100)
	rw := env.reward(t, "Film", 30, nil)
	h := sessionHeaders(kid)
	pinPath := fmt.Sprintf("/api/users/%d/pin", kid)
	env.expectStatus(t, "PUT", pinPath, map[string]any{"new_pin": "9999", "current_pin": "0000"}, h, http.StatusUnauthorized).Body.Close()
	env.expectStatus(t, "DELETE", pinPath, map[string]any{"current_pin": "0001"}, h, http.StatusUnauthorized).Body.Close()
	env.expectStatus(t, "POST", fmt.Sprintf("/api/rewards/%d/redeem", rw), nil, withPin(h, "0002"), http.StatusForbidden).Body.Close()
	card := fmt.Sprintf("/api/users/%d/rewards/%d/redeem", kid, rw)
	env.expectStatus(t, "POST", card, nil, withPin(nil, "0003"), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "POST", card, nil, withPin(nil, "0004"), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "POST", card, nil, withPin(nil, "4321"), http.StatusTooManyRequests).Body.Close()
	env.expectStatus(t, "PUT", pinPath, map[string]any{"new_pin": "9999", "current_pin": "4321"}, h, http.StatusTooManyRequests).Body.Close()
	env.expectStatus(t, "DELETE", pinPath, map[string]any{"current_pin": "4321"}, h, http.StatusTooManyRequests).Body.Close()
	// A parent's reset clears it.
	env.expectStatus(t, "PUT", pinPath, map[string]any{"new_pin": "1234", "pictures": true}, adminHeaders(), http.StatusOK).Body.Close()
	env.expectStatus(t, "POST", card, nil, withPin(nil, "1234"), http.StatusCreated).Body.Close()
}

func TestPicturePin(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Mia")
	path := fmt.Sprintf("/api/users/%d/pin", kid)
	for _, bad := range []string{"1230", "12345"} {
		env.expectStatus(t, "PUT", path, map[string]any{"new_pin": bad, "pictures": true}, adminHeaders(), http.StatusBadRequest).Body.Close()
	}
	env.expectStatus(t, "PUT", path, map[string]any{"new_pin": "1239", "pictures": true}, adminHeaders(), http.StatusOK).Body.Close()
	get := func() model.User {
		return decode[model.User](t, env.expectStatus(t, "GET", fmt.Sprintf("/api/users/%d", kid), nil, nil, http.StatusOK))
	}
	if u := get(); !u.PinPictures || u.PinLength != 4 {
		t.Fatalf("%+v", u)
	}
	env.expectStatus(t, "DELETE", path, nil, adminHeaders(), http.StatusOK).Body.Close()
	if u := get(); u.PinPictures || u.HasPin {
		t.Fatalf("after reset: %+v", u)
	}
}

func TestProfileRewards(t *testing.T) {
	env := setupTest(t)
	admin := env.createAdmin(t)
	kid := env.createChild(t, "Mia")
	env.addPoints(t, kid, 110)
	film := env.reward(t, "Film", 50, nil)
	bike := env.reward(t, "Bike", 40, nil)
	trip := env.reward(t, "Trip", 10, map[string]any{"shareable": true})
	env.reward(t, "Gone", 5, map[string]any{"stock": 0})
	list := func() []model.ProfileReward {
		return decode[[]model.ProfileReward](t, env.expectStatus(t, "GET", fmt.Sprintf("/api/users/%d/rewards", kid), nil, nil, http.StatusOK))
	}
	if got := list(); len(got) != 2 || got[0].Name != "Bike" || got[1].Cost != 50 {
		t.Fatalf("got %+v", got)
	}
	// Saving for the bike hides it until it is paid for.
	h := sessionHeaders(kid)
	goal := decode[model.RewardCommitment](t, env.expectStatus(t, "POST", fmt.Sprintf("/api/rewards/%d/commit", bike), nil, h, http.StatusCreated))
	redeem := func(user, reward, want int) {
		t.Helper()
		env.expectStatus(t, "POST", fmt.Sprintf("/api/users/%d/rewards/%d/redeem", user, reward), nil, nil, want).Body.Close()
	}
	if got := list(); len(got) != 1 {
		t.Fatalf("saving: %+v", got)
	}
	redeem(kid, bike, http.StatusUnprocessableEntity)
	env.expectStatus(t, "POST", fmt.Sprintf("/api/commitments/%d/contribute", goal.ID), map[string]any{"amount": 40}, h, http.StatusOK).Body.Close()
	if got := list(); len(got) != 2 || !got[0].Saved {
		t.Fatalf("saved: %+v", got)
	}
	redeem(kid, bike, http.StatusCreated)
	if b := env.balance(t, kid); b != 70 {
		t.Fatalf("balance %d, want 70", b)
	}
	redeem(kid, trip, http.StatusUnprocessableEntity)
	redeem(kid, film, http.StatusCreated)
	redeem(kid, film, http.StatusUnprocessableEntity) // 20 left
	redeem(int(admin["id"].(float64)), film, http.StatusForbidden)
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d/pause", kid), nil, adminHeaders(), http.StatusOK).Body.Close()
	if got := list(); len(got) != 0 {
		t.Fatalf("paused: %+v", got)
	}
	// Only a linked account: sign in first.
	linked := env.createChild(t, "Lee")
	env.addPoints(t, linked, 100)
	if _, err := env.db.Exec(`INSERT INTO user_identities (user_id, provider, subject) VALUES (?, 'pocket', 'x')`, linked); err != nil {
		t.Fatal(err)
	}
	redeem(linked, film, http.StatusForbidden)
}

// A family goal can be spent by anyone in it, so paying in is "choosing a
// reward": otherwise a sibling could empty a tap-open profile through one.
func TestKidPinCoversFamilyGoals(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.kidWithPin(t, "Mia", "4321")
	env.addPoints(t, kid, 100)
	h := sessionHeaders(kid)
	path := fmt.Sprintf("/api/rewards/%d/commit", env.reward(t, "Trip", 100, map[string]any{"shareable": true}))
	env.expectStatus(t, "POST", path, map[string]any{"auto_contribute_percent": 50}, h, http.StatusForbidden).Body.Close()
	goal := decode[model.RewardCommitment](t, env.expectStatus(t, "POST", path, nil, h, http.StatusCreated))
	base := fmt.Sprintf("/api/commitments/%d", goal.ID)
	env.expectStatus(t, "POST", base+"/contribute", map[string]any{"amount": 100}, h, http.StatusForbidden).Body.Close()
	env.expectStatus(t, "PUT", base+"/auto-contribute", map[string]any{"percent": 50}, h, http.StatusForbidden).Body.Close()
	env.expectStatus(t, "POST", base+"/contribute", map[string]any{"amount": 100}, withPin(h, "4321"), http.StatusOK).Body.Close()
}
