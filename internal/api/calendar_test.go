package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/calendar"
)

func TestCalendars(t *testing.T) {
	env := setupTest(t)
	var broken atomic.Bool
	today := time.Now().Format("20060102")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if broken.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		name := strings.Trim(r.URL.Path, "/")
		io.WriteString(w, "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:"+name+"\r\nSUMMARY:"+name+"\r\nDTSTART;VALUE=DATE:"+today+"\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	}))
	defer srv.Close()

	env.createAdmin(t)
	parent := 1
	kid := env.createChild(t, "Emma")
	other := env.createChild(t, "Noah")

	// Only the public address check is bypassed: the fake feed is local.
	svc := calendar.New(env.store)
	svc.SetClient(srv.Client())

	add := func(body map[string]any) (int, string) {
		resp := env.request(t, http.MethodPost, "/api/admin/calendars", body, adminHeaders())
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if code, _ := add(map[string]any{"label": "x", "url": "https://10.0.0.1/a.ics"}); code != http.StatusBadRequest {
		t.Errorf("private address: %d", code)
	}
	if code, _ := add(map[string]any{"label": "x", "url": "http://example.com/a.ics"}); code != http.StatusBadRequest {
		t.Errorf("http address: %d", code)
	}
	// Loopback literals are refused by the API, so seed the fake feeds' URLs
	// through the API with a public one and repoint them in the database.
	for name, owner := range map[string]int{"family": 0, "emma": kid, "noah": other} {
		code, body := add(map[string]any{"label": name, "url": "https://example.com/" + name, "user_id": owner})
		if code != http.StatusCreated || strings.Contains(body, "example.com") {
			t.Fatalf("create %s: %d %s", name, code, body)
		}
	}
	if _, err := env.db.Exec(`UPDATE calendar_feeds SET url = ? || '/' || label`, srv.URL); err != nil {
		t.Fatal(err)
	}
	svc.Refresh(context.Background())

	titles := func(path string, headers map[string]string) (string, bool, bool) {
		resp := env.request(t, http.MethodGet, path, nil, headers)
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK || strings.Contains(string(b), srv.URL) {
			t.Fatalf("%s: %d %s", path, resp.StatusCode, b)
		}
		var v struct {
			Visible, Stale bool
			Events         []struct{ Title string }
		}
		json.Unmarshal(b, &v)
		var names []string
		for _, e := range v.Events {
			names = append(names, e.Title)
		}
		return strings.Join(names, ","), v.Visible, v.Stale
	}
	if got, _, stale := titles("/api/calendar", nil); got != "emma,family,noah" || stale {
		t.Errorf("wall: %q stale=%v", got, stale)
	}
	if got, visible, _ := titles("/api/me/calendar", sessionHeaders(parent)); !visible || got != "emma,family,noah" {
		t.Errorf("parent: %q %v", got, visible)
	}
	// Children don't see it until a parent switches it on, then only theirs
	// and the family's.
	if got, visible, _ := titles("/api/me/calendar", childHeaders(kid)); visible || got != "" {
		t.Errorf("kid before: %q %v", got, visible)
	}
	if resp := env.request(t, http.MethodPut, "/api/users/"+strconv.Itoa(kid)+"/calendar", map[string]any{"visible": true}, childHeaders(kid)); resp.StatusCode != http.StatusForbidden {
		t.Errorf("kid switching it on: %d", resp.StatusCode)
	}
	env.request(t, http.MethodPut, "/api/users/"+strconv.Itoa(kid)+"/calendar", map[string]any{"visible": true}, adminHeaders())
	if got, visible, _ := titles("/api/me/calendar", childHeaders(kid)); !visible || got != "emma,family" {
		t.Errorf("kid after: %q %v", got, visible)
	}
	env.request(t, http.MethodPut, "/api/users/"+strconv.Itoa(parent)+"/calendar", map[string]any{"visible": false}, adminHeaders())
	if _, visible, _ := titles("/api/me/calendar", sessionHeaders(parent)); visible {
		t.Error("parent switched off still sees it")
	}

	// A failed read keeps the last good events and says so, without the address.
	broken.Store(true)
	svc.Refresh(context.Background())
	if got, _, stale := titles("/api/calendar", nil); got != "emma,family,noah" || !stale {
		t.Errorf("after failure: %q stale=%v", got, stale)
	}
	resp := env.request(t, http.MethodGet, "/api/admin/calendars", nil, adminHeaders())
	list, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(list), srv.URL) || !strings.Contains(string(list), "status 500") {
		t.Errorf("list: %s", list)
	}
	for _, path := range []string{"/api/admin/export-config", "/api/admin/calendars"} {
		resp := env.request(t, http.MethodGet, path, nil, adminHeaders())
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if strings.Contains(string(b), srv.URL) {
			t.Errorf("%s leaks the address", path)
		}
	}

	// Removing a person removes their calendar rather than making it family.
	env.request(t, http.MethodDelete, "/api/users/"+strconv.Itoa(other), nil, adminHeaders())
	if got, _, _ := titles("/api/calendar", nil); got != "emma,family" {
		t.Errorf("after delete: %q", got)
	}
}
