package calendar

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

const (
	// ViewDays is today and the next six days.
	ViewDays = 7
	// cacheDays is kept ahead, so a feed that stops answering still has
	// something to show for a few weeks.
	cacheDays       = 35
	defaultInterval = 15 * time.Minute
)

// Service keeps the cached events fresh.
type Service struct {
	store    *store.Store
	client   *http.Client
	now      func() time.Time
	interval time.Duration
	kick     chan struct{}
	// mu stops two refreshes overlapping.
	mu sync.Mutex
}

// New builds the service. CALENDAR_REFRESH_MINUTES changes how often feeds
// are read (default 15, at least 5).
func New(s *store.Store) *Service {
	interval := defaultInterval
	if n, err := strconv.Atoi(os.Getenv("CALENDAR_REFRESH_MINUTES")); err == nil && n >= 5 {
		interval = time.Duration(n) * time.Minute
	}
	return &Service{store: s, client: guardedClient(), now: time.Now, interval: interval, kick: make(chan struct{}, 1)}
}

// SetClient replaces the guarded HTTP client (tests).
func (c *Service) SetClient(h *http.Client) { c.client = h }

// SetClock overrides the clock (tests).
func (c *Service) SetClock(now func() time.Time) { c.now = now }

// Kick asks for a refresh soon.
func (c *Service) Kick() {
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// Start reads the feeds now and then on a timer until ctx is done.
func (c *Service) Start(ctx context.Context) {
	tick := time.NewTicker(c.interval)
	defer tick.Stop()
	for {
		c.Refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-c.kick:
		}
	}
}

// RefreshWithin starts a refresh and waits for it at most d, so a request
// isn't held while slow feeds are read. The refresh carries on regardless.
func (c *Service) RefreshWithin(d time.Duration) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Refresh(context.Background())
	}()
	select {
	case <-done:
	case <-time.After(d):
	}
}

// Refresh reads every enabled feed.
func (c *Service) Refresh(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	feeds, err := c.store.ListCalendarFeeds(ctx)
	if err != nil {
		log.Printf("calendar: listing feeds: %v", err)
		return
	}
	for _, f := range feeds {
		if f.Enabled {
			c.refreshFeed(ctx, f)
		}
	}
}

func (c *Service) refreshFeed(ctx context.Context, f model.CalendarFeed) {
	now := c.now().In(time.Local)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	var events []model.CalendarEvent
	data, err := fetch(ctx, c.client, f.URL)
	if err == nil {
		events, err = Parse(data, today, today.AddDate(0, 0, cacheDays), time.Local)
	}
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		log.Printf("calendar: feed %d: %v", f.ID, err)
		if err := c.store.SetCalendarError(ctx, f.ID, f.URL, err.Error()); err != nil {
			log.Printf("calendar: feed %d: saving error: %v", f.ID, err)
		}
		return
	}
	if err := c.store.SaveCalendarEvents(ctx, f.ID, f.URL, events, now); err != nil {
		log.Printf("calendar: feed %d: saving events: %v", f.ID, err)
	}
}

// View returns today and the next six days. include picks the feeds by owner
// (nil owner = family); nil includes everything.
func (c *Service) View(ctx context.Context, include func(owner *int64) bool) (model.CalendarView, error) {
	now := c.now().In(time.Local)
	today := now.Format(dayLayout)
	view := model.CalendarView{Visible: true, Today: today, Events: []model.CalendarEvent{}}
	events, err := c.store.ListCalendarEvents(ctx, today, now.AddDate(0, 0, ViewDays-1).Format(dayLayout))
	if err != nil {
		return view, err
	}
	for _, e := range events {
		if include == nil || include(e.UserID) {
			view.Events = append(view.Events, e)
		}
	}
	feeds, err := c.store.ListCalendarFeeds(ctx)
	if err != nil {
		return view, err
	}
	for _, f := range feeds {
		if f.Enabled && (include == nil || include(f.UserID)) {
			view.Configured = true
			view.Stale = view.Stale || f.LastError != ""
		}
	}
	return view, nil
}
