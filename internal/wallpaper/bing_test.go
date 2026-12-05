package wallpaper

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var jpeg = "\xFF\xD8\xFF\xE0picture"

func bingServer(t *testing.T, list *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/HPImageArchive.aspx" {
			_, _ = w.Write([]byte(*list))
			return
		}
		switch r.URL.Query().Get("id") {
		case "html":
			_, _ = w.Write([]byte("<html>"))
		case "huge":
			_, _ = w.Write([]byte(jpeg + strings.Repeat("x", bingMaxImage)))
		case "away":
			http.Redirect(w, r, "http://127.0.0.2:1/x.jpg", http.StatusFound)
		default:
			_, _ = w.Write([]byte(jpeg))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newTestBing(dir, base string) *Bing {
	return NewBing(dir, base, nil, func(context.Context) bool { return true })
}

func TestBingCachesOnlyGoodPictures(t *testing.T) {
	list := `{"images":[
		{"url":"/th?id=one","title":"One","copyright":"One (© A)"},
		{"url":"https://example.com/th?id=abs"},
		{"url":"//example.com/th?id=host"},
		{"url":"/th?id=html"},{"url":"/th?id=huge"},{"url":"/th?id=away"},
		{"url":"/th?id=two","title":"Two","copyright":"Two (© B)"}]}`
	srv := bingServer(t, &list)
	dir := t.TempDir()
	b := newTestBing(dir, srv.URL)
	_ = b.Refresh(context.Background()) // reports the refused pictures

	got := b.List()
	if len(got) != 2 || got[0].Title != "One" || got[1].Credit != "Two (© B)" {
		t.Fatalf("list = %+v", got)
	}
	path, ok := b.Path(got[0].ID)
	if !ok {
		t.Fatal("listed picture has no file")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != jpeg {
		t.Fatalf("cached file: %q %v", data, err)
	}
	for _, id := range []string{"", "../index.json", "index", "bing-0000000000000000"} {
		if _, ok := b.Path(id); ok {
			t.Errorf("Path(%q) resolved", id)
		}
	}

	// The cache survives a restart, and a failed refresh keeps it.
	again := newTestBing(dir, srv.URL)
	list = "not json"
	if err := again.Refresh(context.Background()); err == nil {
		t.Fatal("bad list accepted")
	}
	if len(again.List()) != 2 {
		t.Fatalf("after failed refresh: %+v", again.List())
	}

	// Pictures that drop off the list are removed.
	list = `{"images":[{"url":"/th?id=three","title":"Three"}]}`
	if err := again.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.jpg"))
	if len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
}

func TestBundledFilesExist(t *testing.T) {
	for _, w := range (Bundled{}).List() {
		if _, err := os.Stat(filepath.Join("..", "..", "web", "public", w.URL)); err != nil {
			t.Errorf("%s: %v", w.ID, err)
		}
	}
}
