package api_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

func addHoliday(t *testing.T, env *testEnv, body map[string]any) int {
	t.Helper()
	b := map[string]any{"name": "Break", "start_date": dayStr(0), "end_date": dayStr(3)}
	for k, v := range body {
		b[k] = v
	}
	var h map[string]any
	decodeBody(t, env.expectStatus(t, "POST", "/api/holidays", b, adminHeaders(), http.StatusCreated), &h)
	return int(h["id"].(float64))
}

func TestHolidayAPI(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Ava")

	env.expectStatus(t, "GET", "/api/holidays", nil, sessionHeaders(kid), http.StatusForbidden)
	for name, body := range map[string]map[string]any{
		"past start":  {"start_date": dayStr(-1), "end_date": dayStr(1)},
		"backwards":   {"start_date": dayStr(3), "end_date": dayStr(1)},
		"bad date":    {"start_date": "soon", "end_date": dayStr(1)},
		"no dates":    {},
		"bad day":     {"start_date": dayStr(0), "end_date": dayStr(1), "use_day": "monday"},
		"nobody":      {"start_date": dayStr(0), "end_date": dayStr(1), "user_ids": []int{}},
		"nobody 2":    {"start_date": dayStr(0), "end_date": dayStr(1), "everyone": false},
		"stranger":    {"start_date": dayStr(0), "end_date": dayStr(1), "user_ids": []int{999}},
		"over a year": {"start_date": dayStr(0), "end_date": dayStr(400)},
	} {
		if res := env.request(t, "POST", "/api/holidays", body, adminHeaders()); res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, res.StatusCode)
		}
	}

	id := addHoliday(t, env, map[string]any{"start_date": dayStr(2), "end_date": dayStr(5)})
	env.expectStatus(t, "POST", "/api/holidays", map[string]any{"start_date": dayStr(5), "end_date": dayStr(6)}, adminHeaders(), http.StatusConflict)
	var h model.Holiday
	decodeBody(t, env.expectStatus(t, "PUT", fmt.Sprintf("/api/holidays/%d", id), map[string]any{"user_ids": []int{kid}, "no_penalties": false}, adminHeaders(), http.StatusOK), &h)
	if h.Everyone || len(h.UserIDs) != 1 || h.NoPenalties || h.Name != "Break" || h.StartDate != dayStr(2) || h.UseDay != "saturday" {
		t.Errorf("after the change: %+v", h)
	}
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/holidays/%d", h.ID), nil, adminHeaders(), http.StatusNoContent)
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/holidays/%d", h.ID), nil, adminHeaders(), http.StatusNotFound)
}

// On a no-penalty holiday a late tick pays in full and costs nothing; a chore
// that locks after its due time still does.
func TestHolidayLateTick(t *testing.T) {
	for _, tc := range []struct {
		noPenalties bool
		want        int
	}{{true, 20}, {false, -3}} {
		t.Run(fmt.Sprint(tc.noPenalties), func(t *testing.T) {
			env := setupTest(t)
			env.createAdmin(t)
			kid := env.createChild(t, "Ava")
			late := func(mode string) map[string]any {
				return map[string]any{"due_by": "00:00", "expiry_penalty": mode, "expiry_penalty_value": 3}
			}
			fine := addDaily(t, env, kid, "required", 10, nil, late("penalty"))
			none := addDaily(t, env, kid, "required", 10, nil, late("no_points"))
			lock := addDaily(t, env, kid, "required", 10, nil, late("block"))
			addHoliday(t, env, map[string]any{"no_penalties": tc.noPenalties})
			tick(t, env, fine, dayStr(0), sessionHeaders(kid))
			tick(t, env, none, dayStr(0), sessionHeaders(kid))
			env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", lock),
				map[string]any{"completion_date": dayStr(0)}, sessionHeaders(kid), http.StatusUnprocessableEntity)
			wantBalance(t, env, kid, tc.want, "late ticks")
		})
	}
}

// Points held for a Must do are paid when the holiday takes that Must do away.
func TestHolidayReleasesHeldPoints(t *testing.T) {
	now := time.Now()
	if d := now.Weekday(); d == time.Saturday || d == time.Sunday {
		t.Skip("weekday chores are only replaced on weekdays")
	}
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Ava")
	daily := addDaily(t, env, kid, "core", 10, nil, nil)
	weekly := map[string]any{"day_of_week": int(now.Weekday()), "recurrence_interval": nil, "recurrence_start": nil}
	addDaily(t, env, kid, "required", 5, nil, weekly)
	tick(t, env, daily, dayStr(0), sessionHeaders(kid))
	wantBalance(t, env, kid, 0, "held")
	id := addHoliday(t, env, nil)
	wantBalance(t, env, kid, 10, "holiday on")
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/holidays/%d", id), nil, adminHeaders(), http.StatusNoContent)
	wantBalance(t, env, kid, 10, "holiday off")
	if cs, _ := env.store.GetScheduledChoresForUser(context.Background(), int64(kid), []string{dayStr(0)}, now); len(cs) != 2 || cs[0].Holiday != "" {
		t.Errorf("after calling it off: %+v", cs)
	}
}

func TestMCPHolidays(t *testing.T) {
	env := setupMCP(t)
	h := env.mustTool(t, "create_holiday", map[string]any{"name": "Summer", "start_date": dayStr(1), "end_date": dayStr(9), "use_day": "sunday"})
	h = env.mustTool(t, "update_holiday", map[string]any{"id": h["id"], "end_date": dayStr(4)})
	if h["name"] != "Summer" || h["use_day"] != "sunday" || h["end_date"] != dayStr(4) {
		t.Errorf("updated: %v", h)
	}
	env.mustTool(t, "end_holiday", map[string]any{"id": h["id"]})
}
