package wallpaper

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const testKey = "SECRETKEY-abc_123"

type fakeUnsplash struct {
	srv      *httptest.Server
	status   int // 0 = ok
	calls    atomic.Int32
	gotAuth  atomic.Value
	gotQuery atomic.Value
}

// newFakeUnsplash answers /search/photos. Each query gets pictures named after
// its first word; "shared" returns the same two for every query.
func newFakeUnsplash(t *testing.T) *fakeUnsplash {
	t.Helper()
	f := &fakeUnsplash{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		f.gotAuth.Store(r.Header.Get("Authorization"))
		f.gotQuery.Store(r.URL.RawQuery)
		if f.status != 0 {
			w.WriteHeader(f.status)
			return
		}
		q := r.URL.Query()
		if q.Get("orientation") != "landscape" || q.Get("content_filter") != "high" || r.URL.Path != "/search/photos" {
			t.Errorf("unexpected request %s", r.URL)
		}
		word := strings.Fields(strings.ReplaceAll(q.Get("query"), ",", " "))[0]
		type res struct {
			ID   string `json:"id"`
			Alt  string `json:"alt_description"`
			URLs struct {
				Raw string `json:"raw"`
			} `json:"urls"`
			User struct {
				Name string `json:"name"`
			} `json:"user"`
		}
		mk := func(id, host string) res {
			var x res
			x.ID, x.Alt = id, "A \x07nice\n view"
			x.URLs.Raw = host + "/photo-" + id + "?ixid=abc"
			x.User.Name = "Ann <b>Smith</b>"
			return x
		}
		img := "http://" + r.Host[:strings.LastIndex(r.Host, ":")]
		results := []res{mk(word+"1", img), mk("shared", img), mk("../evil", img), mk("elsewhere", "https://evil.example")}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func newTestUnsplash(t *testing.T, f *fakeUnsplash, key *string, queries map[string]string) *Unsplash {
	t.Helper()
	u := NewUnsplash(t.TempDir(), f.srv.URL, http.DefaultTransport,
		func(context.Context) string { return *key },
		func(context.Context) map[string]string { return queries })
	u.imageHost = "127.0.0.1"
	return u
}

func TestUnsplashListsPerSetWithCreditAndSize(t *testing.T) {
	f := newFakeUnsplash(t)
	key := testKey
	u := newTestUnsplash(t, f, &key, map[string]string{"morning": "sunrise, mist", "night": "stars"})
	if err := u.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := f.gotAuth.Load(); got != "Client-ID "+testKey {
		t.Fatalf("auth header %v", got)
	}
	list := u.List()
	byID := map[string][]string{}
	for _, w := range list {
		byID[w.ID] = w.Sets
		if !strings.HasPrefix(w.URL, "http://127.0.0.1") || !strings.Contains(w.URL, "ixid=abc&w=1920") {
			t.Errorf("url %q", w.URL)
		}
		if w.Credit != "Photo by Ann <b>Smith</b> on Unsplash" || w.Title != "A nice view" {
			t.Errorf("text not cleaned: %+v", w)
		}
	}
	// Unsafe IDs and other hosts are dropped; a picture in two sets is listed once.
	if len(list) != 3 || fmt.Sprint(byID["unsplash-shared"]) != "[morning night]" || fmt.Sprint(byID["unsplash-sunrise1"]) != "[morning]" || fmt.Sprint(byID["unsplash-stars1"]) != "[night]" {
		t.Fatalf("list %v", byID)
	}
	counts, problem := u.Counts()
	if counts["morning"] != 2 || counts["day"] != 0 || counts["night"] != 2 || problem != "" {
		t.Fatalf("counts %v %q", counts, problem)
	}
}

func TestUnsplashKeyStaysOnTheServer(t *testing.T) {
	f := newFakeUnsplash(t)
	key := testKey
	dir := t.TempDir()
	u := NewUnsplash(dir, f.srv.URL, http.DefaultTransport,
		func(context.Context) string { return key },
		func(context.Context) map[string]string { return map[string]string{"day": "mountains"} })
	u.imageHost = "127.0.0.1"
	if err := u.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if q, _ := f.gotQuery.Load().(string); strings.Contains(q, testKey) {
		t.Fatal("key sent in the address")
	}
	raw, _ := json.Marshal(u.List())
	if strings.Contains(string(raw), testKey) {
		t.Fatal("key in the list")
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		if strings.Contains(string(b), testKey) {
			t.Fatalf("key written to %s", e.Name())
		}
	}
	// A rejected key: the error says so without repeating it.
	f.status = http.StatusUnauthorized
	err := u.Refresh(context.Background())
	if err == nil || strings.Contains(err.Error(), testKey) {
		t.Fatalf("error %v", err)
	}
	if _, problem := u.Counts(); problem == "" || strings.Contains(problem, testKey) {
		t.Fatalf("problem %q", problem)
	}
}

func TestUnsplashFailureKeepsLastGoodList(t *testing.T) {
	f := newFakeUnsplash(t)
	key := testKey
	u := newTestUnsplash(t, f, &key, map[string]string{"day": "mountains"})
	if err := u.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	before := len(u.List())
	f.status = http.StatusInternalServerError
	if err := u.Refresh(context.Background()); err == nil {
		t.Fatal("expected an error")
	}
	if len(u.List()) != before || before == 0 {
		t.Fatalf("list went from %d to %d", before, len(u.List()))
	}
	// It survives a restart too.
	u2 := NewUnsplash(u.dir, f.srv.URL, http.DefaultTransport, func(context.Context) string { return key }, func(context.Context) map[string]string { return nil })
	u2.imageHost = "127.0.0.1"
	u2.load()
	if len(u2.List()) != before {
		t.Fatalf("after restart %d", len(u2.List()))
	}
}

func TestUnsplashRateLimitStopsAndHolds(t *testing.T) {
	f := newFakeUnsplash(t)
	key := testKey
	u := newTestUnsplash(t, f, &key, map[string]string{"morning": "a", "day": "b", "evening": "c", "night": "d"})
	f.status = http.StatusForbidden
	if err := u.Refresh(context.Background()); err == nil {
		t.Fatal("expected the limit error")
	}
	if n := f.calls.Load(); n != 1 {
		t.Fatalf("kept asking after the limit: %d calls", n)
	}
	f.status = 0
	if err := u.Refresh(context.Background()); err == nil || f.calls.Load() != 1 {
		t.Fatalf("asked again while held: %v, %d calls", err, f.calls.Load())
	}
}

func TestUnsplashRemovingTheKeyForgetsEverything(t *testing.T) {
	f := newFakeUnsplash(t)
	key := testKey
	u := newTestUnsplash(t, f, &key, map[string]string{"day": "mountains"})
	if err := u.Refresh(context.Background()); err != nil || len(u.List()) == 0 {
		t.Fatal(err)
	}
	key = ""
	calls := f.calls.Load()
	if err := u.Refresh(context.Background()); err != nil || len(u.List()) != 0 || f.calls.Load() != calls {
		t.Fatalf("not forgotten: %v %d", err, len(u.List()))
	}
	if _, err := os.Stat(filepath.Join(u.dir, unsplashIndex)); err == nil {
		t.Fatal("index kept")
	}
}

func TestUnsplashRefusesRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.2:1/x", http.StatusFound)
	}))
	defer srv.Close()
	key := testKey
	u := NewUnsplash(t.TempDir(), srv.URL, http.DefaultTransport,
		func(context.Context) string { return key },
		func(context.Context) map[string]string { return map[string]string{"day": "x"} })
	if err := u.Refresh(context.Background()); err == nil || strings.Contains(err.Error(), testKey) {
		t.Fatalf("expected a refusal: %v", err)
	}
}

func TestUnsplashDefaultClientBlocksPrivateAddresses(t *testing.T) {
	f := newFakeUnsplash(t) // listens on 127.0.0.1
	key := testKey
	u := NewUnsplash(t.TempDir(), f.srv.URL, nil,
		func(context.Context) string { return key },
		func(context.Context) map[string]string { return map[string]string{"day": "x"} })
	if err := u.Refresh(context.Background()); err == nil || f.calls.Load() != 0 {
		t.Fatalf("connected to a private address: %v, %d calls", err, f.calls.Load())
	}
}
