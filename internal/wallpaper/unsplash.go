package wallpaper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/netguard"
)

// Sets are the times of day the wall picks pictures for.
var Sets = []string{"morning", "day", "evening", "night"}

// Unsplash lists landscape pictures per time of day from Unsplash's search
// API. The server fetches a batch for each set every few hours and keeps the
// list; the wall display never calls Unsplash's API, it only loads the picture
// addresses (Unsplash asks for hotlinking and a photographer credit).
//
// The key is read through a function and is only ever sent as the
// Authorization header of requests to the fixed API host. It is never logged,
// never put in an error and never part of any list. Nothing a client sends
// reaches an address that is fetched: the host is fixed, redirects are
// refused and the picture addresses are checked to be on Unsplash's image host.
type Unsplash struct {
	dir       string
	base      *url.URL
	imageHost string
	client    *http.Client
	key       func(context.Context) string
	queries   func(context.Context) map[string]string
	kick      chan struct{}

	mu     sync.RWMutex
	bySet  map[string][]unsplashItem
	status string // last problem, safe to show
	hold   time.Time
}

type unsplashItem struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	Credit string `json:"credit"`
}

const (
	// UnsplashBaseURL is the only host the API is called on.
	UnsplashBaseURL = "https://api.unsplash.com"

	unsplashImageHost = "images.unsplash.com"
	unsplashPerSet    = 30
	unsplashInterval  = 4 * time.Hour
	unsplashRetry     = 15 * time.Minute
	unsplashRateHold  = time.Hour
	unsplashSettle    = 3 * time.Second
	unsplashTimeout   = 30 * time.Second
	unsplashMaxBody   = 2 << 20
	unsplashIndex     = "index.json"
	// A 1920-wide JPEG is plenty for a wall and light on a tablet.
	unsplashSize = "w=1920&q=75&fm=jpg&fit=max"
)

var (
	errBlocked    = errors.New("address not allowed")
	errRate       = errors.New("Unsplash's hourly limit was reached")
	errRejectedBy = errors.New("Unsplash did not accept the key")
)

// NewUnsplash caches under dir and reads whatever is already there. key and
// queries are read on every refresh; queries maps a set to its search words.
// baseURL is UnsplashBaseURL outside tests; a nil transport means a client
// that only connects to public addresses.
func NewUnsplash(dir, baseURL string, transport http.RoundTripper, key func(context.Context) string, queries func(context.Context) map[string]string) *Unsplash {
	base, err := url.Parse(baseURL)
	if err != nil {
		base, _ = url.Parse(UnsplashBaseURL)
	}
	if transport == nil {
		d := &net.Dialer{Timeout: 10 * time.Second}
		d.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return errBlocked
			}
			if ip := net.ParseIP(host); ip == nil || !netguard.PublicIP(ip) {
				return errBlocked
			}
			return nil
		}
		transport = &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: 10 * time.Second, MaxIdleConns: 2, IdleConnTimeout: time.Minute}
	}
	u := &Unsplash{
		dir: dir, base: base, imageHost: unsplashImageHost, key: key, queries: queries,
		kick: make(chan struct{}, 1), bySet: map[string][]unsplashItem{},
		client: &http.Client{
			Timeout:       unsplashTimeout,
			Transport:     transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect refused") },
		},
	}
	u.load()
	return u
}

// Start refreshes now and every few hours, and whenever Kick is called, until
// ctx ends. Without a key it only forgets what it held.
func (u *Unsplash) Start(ctx context.Context) {
	for {
		wait := unsplashInterval
		if err := u.Refresh(ctx); err != nil {
			log.Printf("wallpaper: unsplash refresh: %v", err)
			wait = unsplashRetry
			if errors.Is(err, errRate) {
				wait = unsplashRateHold
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		case <-u.kick:
			// Several settings are often saved one after another; one refresh covers them.
			select {
			case <-ctx.Done():
				return
			case <-time.After(unsplashSettle):
			}
		}
	}
}

// Kick asks Start for a refresh without waiting for it.
func (u *Unsplash) Kick() {
	select {
	case u.kick <- struct{}{}:
	default:
	}
}

// Refresh fetches one batch per set that has search words. A set that fails
// keeps its last good list.
func (u *Unsplash) Refresh(ctx context.Context) error {
	key := strings.TrimSpace(u.key(ctx))
	if key == "" {
		u.mu.Lock()
		changed := len(u.bySet) > 0
		u.bySet, u.status = map[string][]unsplashItem{}, ""
		u.mu.Unlock()
		if changed {
			_ = os.Remove(filepath.Join(u.dir, unsplashIndex))
		}
		return nil
	}
	u.mu.RLock()
	hold := u.hold
	u.mu.RUnlock()
	if time.Now().Before(hold) {
		return errRate
	}

	words := u.queries(ctx)
	next := map[string][]unsplashItem{}
	u.mu.RLock()
	for set, items := range u.bySet {
		next[set] = items
	}
	u.mu.RUnlock()

	var firstErr error
	for _, set := range Sets {
		q := strings.TrimSpace(words[set])
		if q == "" {
			delete(next, set)
			continue
		}
		items, err := u.search(ctx, key, q)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			if errors.Is(err, errRate) || errors.Is(err, errRejectedBy) {
				break
			}
			continue
		}
		next[set] = items
	}

	u.mu.Lock()
	u.bySet = next
	switch {
	case firstErr == nil:
		u.status = ""
	case errors.Is(firstErr, errRate):
		u.hold = time.Now().Add(unsplashRateHold)
		u.status = firstErr.Error()
	default:
		u.status = firstErr.Error()
	}
	u.mu.Unlock()
	u.save(next)
	return firstErr
}

// search reads one page of landscape results. The errors never carry the key
// or the request address (net/http's own errors do, so they are not passed on).
func (u *Unsplash) search(ctx context.Context, key, query string) ([]unsplashItem, error) {
	endpoint := *u.base
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/search/photos"
	endpoint.RawQuery = url.Values{
		"query":          {query},
		"orientation":    {"landscape"},
		"content_filter": {"high"},
		"per_page":       {fmt.Sprint(unsplashPerSet)},
	}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, errors.New("Unsplash could not be reached")
	}
	req.Header.Set("Authorization", "Client-ID "+key)
	req.Header.Set("Accept-Version", "v1")
	resp, err := u.client.Do(req)
	if err != nil {
		return nil, errors.New("Unsplash could not be reached")
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, errRejectedBy
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden:
		return nil, errRate
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("Unsplash answered with status %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, unsplashMaxBody))
	if err != nil {
		return nil, errors.New("Unsplash could not be reached")
	}
	var page struct {
		Results []struct {
			ID          string `json:"id"`
			Description string `json:"alt_description"`
			URLs        struct {
				Raw string `json:"raw"`
			} `json:"urls"`
			User struct {
				Name string `json:"name"`
			} `json:"user"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, errors.New("Unsplash sent something unexpected")
	}
	var out []unsplashItem
	for _, r := range page.Results {
		if !safeID(r.ID) {
			continue
		}
		if !u.imageOK(r.URLs.Raw) {
			continue
		}
		pic := sized(r.URLs.Raw)
		name := clean(r.User.Name, 80)
		credit := "Unsplash"
		if name != "" {
			credit = "Photo by " + name + " on Unsplash"
		}
		out = append(out, unsplashItem{ID: "unsplash-" + r.ID, URL: pic, Title: clean(r.Description, 100), Credit: credit})
		if len(out) == unsplashPerSet {
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("Unsplash found no pictures for those words")
	}
	return out, nil
}

// imageOK accepts only an https address on Unsplash's image host (http only
// for a test server on another host name).
func (u *Unsplash) imageOK(raw string) bool {
	p, err := url.Parse(raw)
	if err != nil || p.Hostname() != u.imageHost || p.User != nil {
		return false
	}
	return p.Scheme == "https" || (p.Scheme == "http" && u.imageHost != unsplashImageHost)
}

// sized adds the picture size the wall wants.
func sized(raw string) string {
	if strings.Contains(raw, "?") {
		return raw + "&" + unsplashSize
	}
	return raw + "?" + unsplashSize
}

func safeID(id string) bool {
	if id == "" || len(id) > 40 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// clean drops control characters and trims to n runes; text from Unsplash is
// shown on the wall as plain text.
func clean(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n])
	}
	return s
}

// List implements Source: every picture once, with the sets it belongs to.
func (u *Unsplash) List() []model.Wallpaper {
	u.mu.RLock()
	defer u.mu.RUnlock()
	byID := map[string]*model.Wallpaper{}
	for _, set := range Sets {
		for _, it := range u.bySet[set] {
			if w, ok := byID[it.ID]; ok {
				w.Sets = append(w.Sets, set)
				continue
			}
			byID[it.ID] = &model.Wallpaper{ID: it.ID, URL: it.URL, Title: it.Title, Credit: it.Credit, Sets: []string{set}}
		}
	}
	out := make([]model.Wallpaper, 0, len(byID))
	for _, w := range byID {
		out = append(out, *w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Counts is how many pictures each set holds, and the last problem if any.
func (u *Unsplash) Counts() (map[string]int, string) {
	u.mu.RLock()
	defer u.mu.RUnlock()
	counts := map[string]int{}
	for _, set := range Sets {
		counts[set] = len(u.bySet[set])
	}
	return counts, u.status
}

func (u *Unsplash) load() {
	raw, err := os.ReadFile(filepath.Join(u.dir, unsplashIndex))
	if err != nil {
		return
	}
	var held map[string][]unsplashItem
	if json.Unmarshal(raw, &held) != nil {
		return
	}
	for _, set := range Sets {
		for _, it := range held[set] {
			if u.imageOK(it.URL) && strings.HasPrefix(it.ID, "unsplash-") && safeID(strings.TrimPrefix(it.ID, "unsplash-")) {
				u.bySet[set] = append(u.bySet[set], it)
			}
		}
	}
}

func (u *Unsplash) save(sets map[string][]unsplashItem) {
	if err := os.MkdirAll(u.dir, 0o750); err != nil {
		return
	}
	raw, err := json.Marshal(sets)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(u.dir, ".index-*")
	if err != nil {
		return
	}
	_, werr := tmp.Write(raw)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), filepath.Join(u.dir, unsplashIndex)) != nil {
		_ = os.Remove(tmp.Name())
	}
}
