package api_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/liftedkilt/openchore/internal/model"
)

func (e *testEnv) behaviour(t *testing.T, name string, points int) int64 {
	t.Helper()
	resp := e.expectStatus(t, "POST", "/api/behaviours", map[string]any{"name": name, "points": points}, adminHeaders(), http.StatusCreated)
	var b model.Behaviour
	decodeBody(t, resp, &b)
	return b.ID
}

func (e *testEnv) showBehaviours(t *testing.T, userID int, on bool) {
	t.Helper()
	e.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d", userID), map[string]any{"behaviours_visible": on}, adminHeaders(), http.StatusOK).Body.Close()
}

func (e *testEnv) ask(t *testing.T, userID int, behaviourID int64) model.BehaviourRequest {
	t.Helper()
	resp := e.expectStatus(t, "POST", "/api/me/behaviour-requests", map[string]any{"behaviour_id": behaviourID}, childHeaders(userID), http.StatusCreated)
	var r model.BehaviourRequest
	decodeBody(t, resp, &r)
	return r
}

func (e *testEnv) myRequests(t *testing.T, userID int) []model.BehaviourRequest {
	t.Helper()
	resp := e.expectStatus(t, "GET", "/api/me/behaviour-requests", nil, childHeaders(userID), http.StatusOK)
	var list []model.BehaviourRequest
	decodeBody(t, resp, &list)
	return list
}

func TestBehaviourSwitchGatesKidRoutes(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	bid := env.behaviour(t, "Helped", 5)

	denied := func() {
		t.Helper()
		env.expectStatus(t, "GET", "/api/me/behaviours", nil, childHeaders(kid), http.StatusForbidden).Body.Close()
		env.expectStatus(t, "GET", "/api/me/behaviour-requests", nil, childHeaders(kid), http.StatusForbidden).Body.Close()
		env.expectStatus(t, "POST", "/api/me/behaviour-requests", map[string]any{"behaviour_id": bid}, childHeaders(kid), http.StatusForbidden).Body.Close()
	}
	denied() // off by default
	env.showBehaviours(t, kid, true)
	env.expectStatus(t, "GET", "/api/me/behaviours", nil, childHeaders(kid), http.StatusOK).Body.Close()
	// A kid's own profile change leaves it alone.
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d/theme", kid), map[string]any{"theme": "blocks"}, childHeaders(kid), http.StatusOK).Body.Close()
	env.expectStatus(t, "GET", "/api/me/behaviours", nil, childHeaders(kid), http.StatusOK).Body.Close()
	// An unrelated edit keeps the switch.
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d", kid), map[string]any{"name": "Kid B"}, adminHeaders(), http.StatusOK).Body.Close()
	r := env.ask(t, kid, bid)
	env.showBehaviours(t, kid, false)
	denied()
	// What was already waiting can still be decided.
	env.expectStatus(t, "POST", fmt.Sprintf("/api/behaviour-requests/%d/approve", r.ID), nil, adminHeaders(), http.StatusOK).Body.Close()

	// Kids can't use the admin routes.
	env.showBehaviours(t, kid, true)
	r = env.ask(t, kid, bid)
	for _, c := range [][2]string{
		{"GET", "/api/behaviours"},
		{"POST", "/api/behaviours"},
		{"POST", fmt.Sprintf("/api/behaviours/%d/apply", bid)},
		{"GET", "/api/behaviour-requests/pending"},
		{"POST", fmt.Sprintf("/api/behaviour-requests/%d/approve", r.ID)},
		{"POST", fmt.Sprintf("/api/behaviour-requests/%d/decline", r.ID)},
	} {
		env.expectStatus(t, c[0], c[1], map[string]any{}, childHeaders(kid), http.StatusForbidden).Body.Close()
	}
}

func TestBehaviourRequestDecisions(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	env.showBehaviours(t, kid, true)
	bid := env.behaviour(t, "Helped", 5)

	r := env.ask(t, kid, bid)
	if b := env.balance(t, kid); b != 0 {
		t.Fatalf("balance while waiting = %d", b)
	}
	// The behaviour changes while the request waits: the asked value applies.
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/behaviours/%d", bid), map[string]any{"name": "Helped more", "points": 3}, adminHeaders(), http.StatusOK).Body.Close()
	resp := env.expectStatus(t, "GET", "/api/behaviour-requests/pending", nil, adminHeaders(), http.StatusOK)
	var pending []model.BehaviourRequest
	decodeBody(t, resp, &pending)
	if len(pending) != 1 || pending[0].Points != 5 || pending[0].CurrentPoints == nil || *pending[0].CurrentPoints != 3 {
		t.Fatalf("pending = %+v", pending)
	}
	approve := fmt.Sprintf("/api/behaviour-requests/%d/approve", r.ID)
	env.expectStatus(t, "POST", approve, map[string]any{"note": " Well done "}, adminHeaders(), http.StatusOK).Body.Close()
	env.expectStatus(t, "POST", approve, nil, adminHeaders(), http.StatusConflict).Body.Close()
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/me/behaviour-requests/%d", r.ID), nil, childHeaders(kid), http.StatusConflict).Body.Close()
	if b := env.balance(t, kid); b != 5 {
		t.Fatalf("balance after approval = %d, want 5", b)
	}
	mine := env.myRequests(t, kid)
	if len(mine) != 1 || mine[0].Status != model.RequestApproved || mine[0].ParentNote != "Well done" || mine[0].Undone {
		t.Fatalf("mine = %+v", mine)
	}

	// The history entry has no parent note, and undoing it shows on the request.
	// (Read as a parent: the public copy has no notes at all.)
	resp = env.expectStatus(t, "GET", fmt.Sprintf("/api/users/%d/points", kid), nil, adminHeaders(), http.StatusOK)
	var pts struct {
		Transactions []model.PointTransaction `json:"transactions"`
	}
	decodeBody(t, resp, &pts)
	if len(pts.Transactions) != 1 || pts.Transactions[0].Note != "Helped" {
		t.Fatalf("history = %+v", pts.Transactions)
	}
	env.expectStatus(t, "POST", fmt.Sprintf("/api/points/transactions/%d/undo", pts.Transactions[0].ID), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if mine = env.myRequests(t, kid); !mine[0].Undone {
		t.Fatalf("after undo = %+v", mine)
	}

	// Declining a negative request moves nothing; it survives its behaviour.
	neg := env.behaviour(t, "Shouted", -4)
	r = env.ask(t, kid, neg)
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/behaviours/%d", neg), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	env.expectStatus(t, "POST", fmt.Sprintf("/api/behaviour-requests/%d/decline", r.ID), nil, adminHeaders(), http.StatusOK).Body.Close()
	if b := env.balance(t, kid); b != 0 {
		t.Fatalf("balance after decline = %d", b)
	}

	// A deleted behaviour's waiting request can still be approved.
	gone := env.behaviour(t, "Tidied", 2)
	r = env.ask(t, kid, gone)
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/behaviours/%d", gone), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	env.expectStatus(t, "POST", fmt.Sprintf("/api/behaviour-requests/%d/approve", r.ID), nil, adminHeaders(), http.StatusOK).Body.Close()
	if b := env.balance(t, kid); b != 2 {
		t.Fatalf("balance = %d, want 2", b)
	}
}

func TestBehaviourRequestCapAndCancel(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	other := env.createChild(t, "Other")
	env.showBehaviours(t, kid, true)
	env.showBehaviours(t, other, true)
	bid := env.behaviour(t, "Helped", 5)

	var last model.BehaviourRequest
	for range model.MaxPendingBehaviourRequests {
		last = env.ask(t, kid, bid)
	}
	// A value the person saw that is out of date files nothing.
	env.expectStatus(t, "POST", "/api/me/behaviour-requests", map[string]any{"behaviour_id": bid, "points": 9}, childHeaders(other), http.StatusConflict).Body.Close()
	body := map[string]any{"behaviour_id": bid}
	env.expectStatus(t, "POST", "/api/me/behaviour-requests", body, childHeaders(kid), http.StatusConflict).Body.Close()
	env.ask(t, other, bid) // the cap is per person

	path := fmt.Sprintf("/api/me/behaviour-requests/%d", last.ID)
	env.expectStatus(t, "DELETE", path, nil, childHeaders(other), http.StatusConflict).Body.Close()
	env.expectStatus(t, "DELETE", path, nil, childHeaders(kid), http.StatusNoContent).Body.Close()
	env.ask(t, kid, bid)
	if n := len(env.myRequests(t, other)); n != 1 {
		t.Fatalf("other sees %d requests, want only their own", n)
	}
}
