package api_test

import (
	"net/http"
	"testing"

	"github.com/liftedkilt/openchore/internal/model"
)

func TestWallpapers(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)

	get := func() model.WallSettings {
		t.Helper()
		var got model.WallSettings
		decodeBody(t, env.expectStatus(t, "GET", "/api/wallpapers", nil, nil, http.StatusOK), &got)
		return got
	}

	// Public, and classic with bundled pictures until a parent says otherwise.
	got := get()
	if got.Style != "classic" || got.Source != "bundled" || len(got.Wallpapers) != 6 {
		t.Fatalf("defaults: %+v", got)
	}

	set := func(key, value string, status int) {
		t.Helper()
		env.expectStatus(t, "PUT", "/api/admin/settings/"+key, map[string]string{"value": value}, adminHeaders(), status)
	}
	set("wall_style", "wallpaper", http.StatusOK)
	set("wall_source", "bing", http.StatusOK)
	set("wall_style", "doors", http.StatusBadRequest)
	set("wall_source", "https://example.com", http.StatusBadRequest)

	// Nothing cached from Bing yet: the bundled set stands in.
	got = get()
	if got.Style != "wallpaper" || got.Source != "bing" || len(got.Wallpapers) != 6 {
		t.Fatalf("bing with empty cache: %+v", got)
	}
	env.expectStatus(t, "GET", "/api/wallpapers/bing-0000000000000000", nil, nil, http.StatusNotFound)
}

func TestWallSleepSettings(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)

	get := func() model.WallSleep {
		t.Helper()
		var got model.WallSettings
		decodeBody(t, env.expectStatus(t, "GET", "/api/wallpapers", nil, nil, http.StatusOK), &got)
		return got.Sleep
	}
	set := func(key, value string, status int) {
		t.Helper()
		env.expectStatus(t, "PUT", "/api/admin/settings/"+key, map[string]string{"value": value}, adminHeaders(), status)
	}

	// Off by default, with the evening dim and the usual times ready.
	got := get()
	want := model.WallSleep{Start: "22:00", Wake: "06:00", WeekendStart: "23:00", WeekendWake: "07:30", Dim: true, DimStart: "20:00"}
	if got != want {
		t.Fatalf("defaults: %+v", got)
	}

	set("wall_sleep", "true", http.StatusOK)
	set("wall_sleep_weekend_wake", "08:15", http.StatusOK)
	set("wall_sleep_dim", "false", http.StatusOK)
	got = get()
	if !got.Enabled || got.WeekendWake != "08:15" || got.Dim {
		t.Fatalf("after saving: %+v", got)
	}

	// Bad values are refused and change nothing.
	set("wall_sleep", "yes", http.StatusBadRequest)
	set("wall_sleep_start", "25:00", http.StatusBadRequest)
	set("wall_sleep_start", "9pm", http.StatusBadRequest)
	set("wall_sleep_wake", "06:60", http.StatusBadRequest)
	if got = get(); got.Start != "22:00" || got.Wake != "06:00" {
		t.Fatalf("a refused value changed something: %+v", got)
	}
}
