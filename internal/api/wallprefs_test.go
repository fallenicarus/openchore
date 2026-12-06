package api_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

func TestWallPrefs(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	parent := 1
	kid := env.createChild(t, "Emma")
	path := "/api/users/" + strconv.Itoa(kid) + "/wall-prefs"

	mine := func(h map[string]string) (onWall, extras bool) {
		resp := env.request(t, http.MethodGet, "/api/me/wall-prefs", nil, h)
		defer resp.Body.Close()
		var p struct {
			ShowOnWall bool `json:"show_on_wall"`
			ShowExtras bool `json:"show_extras"`
		}
		json.NewDecoder(resp.Body).Decode(&p)
		return p.ShowOnWall, p.ShowExtras
	}
	hidden := func() []int64 {
		resp := env.request(t, http.MethodGet, "/api/wallpapers", nil, nil)
		defer resp.Body.Close()
		var s struct {
			Hidden []int64 `json:"hidden_people"`
		}
		json.NewDecoder(resp.Body).Decode(&s)
		return s.Hidden
	}

	// Defaults: everyone is listed (parents too), nobody sees the extras.
	if w, e := mine(childHeaders(kid)); !w || e {
		t.Errorf("kid defaults: wall=%v extras=%v", w, e)
	}
	if w, e := mine(sessionHeaders(parent)); !w || e {
		t.Errorf("parent defaults: wall=%v extras=%v", w, e)
	}
	if len(hidden()) != 0 {
		t.Errorf("hidden at start: %v", hidden())
	}

	if resp := env.request(t, http.MethodPut, path, map[string]any{"show_extras": true}, childHeaders(kid)); resp.StatusCode != http.StatusForbidden {
		t.Errorf("kid switching it on: %d", resp.StatusCode)
	}
	if resp := env.request(t, http.MethodPut, path, map[string]any{}, adminHeaders()); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("empty body: %d", resp.StatusCode)
	}
	if resp := env.request(t, http.MethodPut, "/api/users/9999/wall-prefs", map[string]any{"show_extras": true}, adminHeaders()); resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown user: %d", resp.StatusCode)
	}

	// One choice at a time: setting the extras leaves the wall listing alone.
	env.request(t, http.MethodPut, path, map[string]any{"show_extras": true}, adminHeaders())
	if w, e := mine(childHeaders(kid)); !w || !e {
		t.Errorf("after extras on: wall=%v extras=%v", w, e)
	}
	env.request(t, http.MethodPut, path, map[string]any{"show_on_wall": false}, adminHeaders())
	if w, e := mine(childHeaders(kid)); w || !e {
		t.Errorf("after wall off: wall=%v extras=%v", w, e)
	}
	if h := hidden(); len(h) != 1 || h[0] != int64(kid) {
		t.Errorf("hidden: %v", h)
	}

	resp := env.request(t, http.MethodGet, "/api/admin/wall-prefs", nil, adminHeaders())
	defer resp.Body.Close()
	var all []map[string]any
	json.NewDecoder(resp.Body).Decode(&all)
	if len(all) != 2 {
		t.Errorf("admin list: %v", all)
	}
}
