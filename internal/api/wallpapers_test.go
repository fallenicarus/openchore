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
