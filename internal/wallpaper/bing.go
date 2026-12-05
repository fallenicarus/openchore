package wallpaper

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

// Bing serves Bing's recent daily pictures (an unofficial endpoint; the
// pictures belong to their owners). They are fetched only while wanted,
// cached on disk and served by this app, so the wall display itself never
// talks to Bing. If a fetch fails, the previous set stays.
//
// Nothing a client sends reaches the address that is fetched: the host is
// fixed, redirects may not leave it, and files are named by this package.
type Bing struct {
	dir     string
	base    *url.URL
	client  *http.Client
	enabled func(context.Context) bool
	kick    chan struct{}

	mu    sync.RWMutex
	items []bingItem // newest first
}

type bingItem struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Credit string `json:"credit"`
}

const (
	// BingBaseURL is the only host pictures are fetched from.
	BingBaseURL = "https://www.bing.com"

	bingListPath  = "/HPImageArchive.aspx?format=js&idx=0&n=8&mkt=en-US"
	bingMaxImage  = 8 << 20
	bingMaxList   = 1 << 20
	bingMaxCount  = 8
	bingInterval  = 3 * time.Hour
	bingRetry     = 10 * time.Minute
	bingTimeout   = 30 * time.Second
	bingIndexFile = "index.json"
)

// NewBing caches under dir and reads whatever is already there. enabled
// reports whether Bing is the chosen source; baseURL is BingBaseURL outside
// tests.
func NewBing(dir, baseURL string, transport http.RoundTripper, enabled func(context.Context) bool) *Bing {
	base, err := url.Parse(baseURL)
	if err != nil {
		base, _ = url.Parse(BingBaseURL)
	}
	b := &Bing{dir: dir, base: base, enabled: enabled, kick: make(chan struct{}, 1)}
	b.client = &http.Client{
		Timeout:   bingTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != base.Scheme || req.URL.Host != base.Host || len(via) >= 3 {
				return errors.New("redirect refused")
			}
			return nil
		},
	}
	b.load()
	return b
}

// Start refreshes now and every few hours, and whenever Kick is called,
// until ctx ends. It does nothing while Bing is not the chosen source.
func (b *Bing) Start(ctx context.Context) {
	for {
		wait := bingInterval
		if b.enabled(ctx) {
			if err := b.Refresh(ctx); err != nil {
				log.Printf("wallpaper: bing refresh: %v", err)
				// The network may just not be up yet (a NAS rebooting).
				wait = bingRetry
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		case <-b.kick:
		}
	}
}

// Kick asks Start for a refresh without waiting for it.
func (b *Bing) Kick() {
	select {
	case b.kick <- struct{}{}:
	default:
	}
}

// List implements Source.
func (b *Bing) List() []model.Wallpaper {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]model.Wallpaper, 0, len(b.items))
	for _, it := range b.items {
		out = append(out, model.Wallpaper{ID: it.ID, URL: "/api/wallpapers/" + it.ID, Title: it.Title, Credit: it.Credit})
	}
	return out
}

// Path returns the cached file for id. Only listed IDs resolve.
func (b *Bing) Path(id string) (string, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, it := range b.items {
		if it.ID == id {
			return b.file(it.ID), true
		}
	}
	return "", false
}

// Refresh fetches the current list and any pictures not cached yet.
func (b *Bing) Refresh(ctx context.Context) error {
	raw, err := b.get(ctx, bingListPath, bingMaxList)
	if err != nil {
		return fmt.Errorf("list: %w", err)
	}
	var list struct {
		Images []struct {
			URL       string `json:"url"`
			Title     string `json:"title"`
			Copyright string `json:"copyright"`
		} `json:"images"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return fmt.Errorf("list: %w", err)
	}
	if err := os.MkdirAll(b.dir, 0o750); err != nil {
		return err
	}

	var items []bingItem
	var lastErr error
	for _, img := range list.Images {
		if len(items) == bingMaxCount {
			break
		}
		// Pictures are addressed as /th?id=…; anything else is ignored.
		if !strings.HasPrefix(img.URL, "/th?") {
			continue
		}
		sum := sha256.Sum256([]byte(img.URL))
		id := "bing-" + hex.EncodeToString(sum[:8])
		if _, err := os.Stat(b.file(id)); err != nil {
			if err := b.download(ctx, img.URL, id); err != nil {
				lastErr = err
				continue
			}
		}
		items = append(items, bingItem{ID: id, Title: img.Title, Credit: img.Copyright})
	}
	if len(items) == 0 {
		if lastErr != nil {
			return lastErr
		}
		return errors.New("no pictures in the list")
	}

	index, err := json.Marshal(items)
	if err != nil {
		return err
	}
	if err := b.write(bingIndexFile, index); err != nil {
		return err
	}
	b.mu.Lock()
	b.items = items
	b.mu.Unlock()
	b.prune(items)
	return lastErr
}

func (b *Bing) download(ctx context.Context, ref, id string) error {
	data, err := b.get(ctx, ref, bingMaxImage)
	if err != nil {
		return fmt.Errorf("picture: %w", err)
	}
	if !bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}) {
		return errors.New("picture: not a JPEG")
	}
	return b.write(id+".jpg", data)
}

func (b *Bing) get(ctx context.Context, ref string, limit int64) ([]byte, error) {
	rel, err := url.Parse(ref)
	if err != nil || rel.IsAbs() || rel.Host != "" {
		return nil, errors.New("address refused")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.base.ResolveReference(rel).String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := b.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("response too large")
	}
	return data, nil
}

func (b *Bing) file(id string) string { return filepath.Join(b.dir, id+".jpg") }

// write replaces a cache file in one step, so readers never see half a file.
func (b *Bing) write(name string, data []byte) error {
	tmp := filepath.Join(b.dir, name+".tmp")
	err := os.WriteFile(tmp, data, 0o640)
	if err == nil {
		err = os.Rename(tmp, filepath.Join(b.dir, name))
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

func (b *Bing) load() {
	raw, err := os.ReadFile(filepath.Join(b.dir, bingIndexFile))
	if err != nil {
		return
	}
	var items []bingItem
	if json.Unmarshal(raw, &items) != nil {
		return
	}
	for _, it := range items {
		if !validID(it.ID) {
			continue
		}
		if _, err := os.Stat(b.file(it.ID)); err == nil {
			b.items = append(b.items, it)
		}
	}
}

// prune removes cached pictures that have dropped off the list.
func (b *Bing) prune(keep []bingItem) {
	wanted := map[string]bool{}
	for _, it := range keep {
		wanted[it.ID+".jpg"] = true
	}
	entries, err := os.ReadDir(b.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if validID(strings.TrimSuffix(name, ".jpg")) && !wanted[name] {
			_ = os.Remove(filepath.Join(b.dir, name))
		}
	}
}

func validID(id string) bool {
	h, ok := strings.CutPrefix(id, "bing-")
	if !ok || len(h) != 16 {
		return false
	}
	_, err := hex.DecodeString(h)
	return err == nil
}
