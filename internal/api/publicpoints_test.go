package api_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// The wall reads /users/{id}/points without signing in, so the history's
// notes (a behaviour's name, a parent's wording) must not be in it.
func TestPublicPointsHistoryHasNoNotesForVisitors(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	other := env.createChild(t, "Other")
	b := env.behaviour(t, "Zorgblat words", 3)
	env.expectStatus(t, "POST", fmt.Sprintf("/api/behaviours/%d/apply", b), map[string]any{"user_id": kid, "note": "secretdetail"}, adminHeaders(), http.StatusCreated).Body.Close()

	read := func(headers map[string]string) (string, int) {
		resp := env.request(t, "GET", fmt.Sprintf("/api/users/%d/points", kid), nil, headers)
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return string(body), resp.StatusCode
	}
	for name, h := range map[string]map[string]string{
		"anonymous":   nil,
		"another kid": childHeaders(other),
		"bad bearer":  {"Authorization": "Bearer notatoken"},
		"bad session": {"Authorization": "Bearer ocs1.garbage"},
	} {
		body, status := read(h)
		if status != http.StatusOK {
			t.Fatalf("%s: status %d (the wall must still read balances)", name, status)
		}
		if !strings.Contains(body, `"balance":3`) {
			t.Fatalf("%s: balance missing: %s", name, body)
		}
		for _, leak := range []string{"Zorgblat", "secretdetail", "idempotency_key"} {
			if strings.Contains(body, leak) {
				t.Fatalf("%s sees %q in the public points history: %s", name, leak, body)
			}
		}
	}
	for name, h := range map[string]map[string]string{"the person": childHeaders(kid), "a parent": adminHeaders()} {
		body, status := read(h)
		if status != http.StatusOK || !strings.Contains(body, "Zorgblat words") {
			t.Fatalf("%s should see the notes: %d %s", name, status, body)
		}
	}
}
