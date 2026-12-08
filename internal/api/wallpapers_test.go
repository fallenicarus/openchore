package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liftedkilt/openchore/internal/api"
	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/wallpaper"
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

func TestWallPhotosSettings(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)

	get := func() model.WallPhotos {
		t.Helper()
		var got model.WallSettings
		decodeBody(t, env.expectStatus(t, "GET", "/api/wallpapers", nil, nil, http.StatusOK), &got)
		return got.Photos
	}
	set := func(key, value string, status int) {
		t.Helper()
		env.expectStatus(t, "PUT", "/api/admin/settings/"+key, map[string]string{"value": value}, adminHeaders(), status)
	}

	want := model.WallPhotos{IntervalMin: 10, Pan: true, Hours: model.WallPhotoHours{Morning: "05:00", Day: "10:00", Evening: "17:00", Night: "21:00"}}
	if got := get(); got != want {
		t.Fatalf("defaults: %+v", got)
	}

	set("wall_photos_interval", "30", http.StatusOK)
	set("wall_photos_pan", "false", http.StatusOK)
	set("wall_photos_morning", "06:30", http.StatusOK)
	got := get()
	if got.IntervalMin != 30 || got.Pan || got.Hours.Morning != "06:30" {
		t.Fatalf("after saving: %+v", got)
	}

	// Times that are not in order (morning, day, evening, night) are not used.
	set("wall_photos_day", "06:00", http.StatusOK)
	if got = get(); got.Hours != want.Hours {
		t.Fatalf("out-of-order hours were used: %+v", got.Hours)
	}
	set("wall_photos_day", "11:00", http.StatusOK)
	if got = get(); got.Hours.Morning != "06:30" || got.Hours.Day != "11:00" {
		t.Fatalf("in-order hours were not used: %+v", got.Hours)
	}

	// Bad values are refused and change nothing.
	for _, bad := range []struct{ key, value string }{
		{"wall_photos_interval", "0"}, {"wall_photos_interval", "121"}, {"wall_photos_interval", "ten"},
		{"wall_photos_pan", "maybe"}, {"wall_photos_morning", "25:00"}, {"wall_folder", "yes"},
		{"wall_unsplash_key", "has space"}, {"wall_unsplash_key", "bad\nkey"}, {"wall_unsplash_key", strings.Repeat("a", 101)},
		{"wall_unsplash_day", "line\nbreak"}, {"wall_unsplash_day", strings.Repeat("a", 121)},
		{"wall_unsplash_noon", "x"},
	} {
		set(bad.key, bad.value, http.StatusBadRequest)
	}
	if got = get(); got.IntervalMin != 30 {
		t.Fatalf("a refused value changed something: %+v", got)
	}
	set("wall_unsplash_day", "mountains, lakes", http.StatusOK)
}

func TestWallPhotosKeyIsWriteOnly(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	const key = "SECRETKEY_abc-123"
	// Not even the reply to saving it carries it.
	put := env.expectStatus(t, "PUT", "/api/admin/settings/wall_unsplash_key", map[string]string{"value": key}, adminHeaders(), http.StatusOK)
	if body, _ := io.ReadAll(put.Body); strings.Contains(string(body), key) {
		t.Error("the reply to saving the key shows it")
	}
	put.Body.Close()

	// Not readable, not in the wall's public settings, not in the status, not in an export.
	env.expectStatus(t, "GET", "/api/admin/settings/wall_unsplash_key", nil, adminHeaders(), http.StatusForbidden)
	for _, path := range []string{"/api/wallpapers", "/api/admin/wall-photos", "/api/admin/export-config?sections=settings"} {
		resp := env.expectStatus(t, "GET", path, nil, adminHeaders(), http.StatusOK)
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if strings.Contains(string(body), key) {
			t.Errorf("%s shows the key", path)
		}
	}
	var st model.WallPhotosStatus
	decodeBody(t, env.expectStatus(t, "GET", "/api/admin/wall-photos", nil, adminHeaders(), http.StatusOK), &st)
	if !st.UnsplashKeySet || st.FolderEnabled {
		t.Fatalf("status %+v", st)
	}
	// Parents only.
	env.expectStatus(t, "GET", "/api/admin/wall-photos", nil, nil, http.StatusUnauthorized)

	env.expectStatus(t, "PUT", "/api/admin/settings/wall_unsplash_key", map[string]string{"value": ""}, adminHeaders(), http.StatusOK)
	decodeBody(t, env.expectStatus(t, "GET", "/api/admin/wall-photos", nil, adminHeaders(), http.StatusOK), &st)
	if st.UnsplashKeySet {
		t.Fatal("key not removed")
	}
}

type fakeUnsplashAPI struct{}

func (fakeUnsplashAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	body := `{"results":[{"id":"abc123","alt_description":"lake","urls":{"raw":"https://images.unsplash.com/photo-abc?ixid=1"},"user":{"name":"Ann"}}]}`
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

func TestWallPhotosPoolAndFolder(t *testing.T) {
	root := t.TempDir()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2400, 1200))
	rnd := rand.New(rand.NewSource(1))
	for i := range img.Pix {
		img.Pix[i] = byte(rnd.Intn(256))
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Private family photo.jpg"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()
	folder := wallpaper.NewFolder(root, cache, func(context.Context) bool { return true })
	folder.Scan()
	var unsplash *wallpaper.Unsplash
	env := setupTestWith(t, func(a *api.Auth) {
		unsplash = wallpaper.NewUnsplash(t.TempDir(), wallpaper.UnsplashBaseURL, fakeUnsplashAPI{},
			func(context.Context) string { return "KEY123" },
			func(context.Context) map[string]string { return map[string]string{"evening": "sunset"} })
		a.Unsplash, a.Folder = unsplash, folder
	})
	env.createAdmin(t)
	set := func(key, value string) {
		t.Helper()
		env.expectStatus(t, "PUT", "/api/admin/settings/"+key, map[string]string{"value": value}, adminHeaders(), http.StatusOK)
	}
	list := func() []model.Wallpaper {
		t.Helper()
		var got model.WallSettings
		decodeBody(t, env.expectStatus(t, "GET", "/api/wallpapers", nil, nil, http.StatusOK), &got)
		return got.Wallpapers
	}

	// Nothing set up: the bundled six.
	if got := list(); len(got) != 6 || got[0].Sets != nil {
		t.Fatalf("bundled: %+v", got)
	}

	// A saved key with a fetched list: those pictures, tagged with their time of day.
	set("wall_unsplash_key", "KEY123")
	if err := unsplash.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := list()
	if len(got) != 1 || got[0].ID != "unsplash-abc123" || len(got[0].Sets) != 1 || got[0].Sets[0] != "evening" || got[0].Credit != "Photo by Ann on Unsplash" {
		t.Fatalf("unsplash: %+v", got)
	}

	// The folder is off until a parent switches it on; then its picture joins every set.
	env.expectStatus(t, "GET", "/api/wallpapers/"+folder.List()[0].ID, nil, nil, http.StatusNotFound)
	set("wall_folder", "true")
	got = list()
	if len(got) != 2 {
		t.Fatalf("with the folder: %+v", got)
	}
	var nas model.Wallpaper
	for _, w := range got {
		if strings.HasPrefix(w.ID, "nas-") {
			nas = w
		}
	}
	if nas.ID == "" || nas.Sets != nil || nas.Title != "" || nas.Credit != "" {
		t.Fatalf("folder entry: %+v", nas)
	}
	body, _ := json.Marshal(got)
	if strings.Contains(string(body), "Private") || strings.Contains(string(body), root) || strings.Contains(string(body), "KEY123") {
		t.Fatalf("the public list leaks: %s", body)
	}

	resp := env.expectStatus(t, "GET", nas.URL, nil, nil, http.StatusOK)
	defer resp.Body.Close()
	if resp.Header.Get("Cache-Control") != "private, max-age=3600" {
		t.Errorf("the family's photos may be kept by a shared cache: %q", resp.Header.Get("Cache-Control"))
	}
	if resp.Header.Get("Content-Type") != "image/jpeg" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers %v", resp.Header)
	}
	cfg, _, err := image.DecodeConfig(resp.Body)
	if err != nil || cfg.Width != 1920 || cfg.Height != 960 {
		t.Fatalf("served %v %v", cfg, err)
	}
	// Only listed IDs, never a path.
	for _, bad := range []string{"..%2f..%2fetc%2fpasswd", "Private%20family%20photo.jpg", "nas-0000000000000000"} {
		env.expectStatus(t, "GET", "/api/wallpapers/"+bad, nil, nil, http.StatusNotFound)
	}
}
