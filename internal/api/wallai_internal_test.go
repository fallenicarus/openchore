package api

import (
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

func TestWallEventsSendTitlesOnlyWhenAllowed(t *testing.T) {
	loc := time.FixedZone("EST", -5*3600)
	now := time.Date(2026, 12, 6, 6, 30, 0, 0, loc)
	soccer := time.Date(2026, 12, 6, 15, 30, 0, 0, loc)
	later := time.Date(2026, 12, 9, 10, 0, 0, 0, loc)
	events := []model.CalendarEvent{
		{Title: "Soccer practice", Start: &soccer},
		{Title: "Next week thing", Start: &later},
		{Title: "Picture day", AllDay: true, StartDate: "2026-12-07", EndDate: "2026-12-07"},
	}
	off := wallEvents(events, now, false)
	if len(off) != 2 || off[0].Title != "" || off[1].Title != "" {
		t.Fatalf("titles leaked or events wrong: %+v", off)
	}
	if off[0].Day != "today" || off[0].When != "3:30 PM" || off[1].Day != "tomorrow" || off[1].When != "all day" {
		t.Fatalf("unexpected events: %+v", off)
	}
	on := wallEvents(events, now, true)
	if on[0].Title != "Soccer practice" {
		t.Fatalf("title missing with titles on: %+v", on)
	}
}

func TestKindForAlternatesDaily(t *testing.T) {
	a := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	b := a.AddDate(0, 0, 1)
	if kindFor("alternate", a) == kindFor("alternate", b) {
		t.Fatal("alternate should switch each day")
	}
	if kindFor("joke", a) != "joke" || kindFor("riddle", a) != "riddle" || kindFor("off", a) != "" {
		t.Fatal("fixed modes wrong")
	}
}

func TestSplitJoke(t *testing.T) {
	for _, c := range []struct{ in, setup, punch string }{
		{"Why did the cookie go to the doctor? It felt crummy.", "Why did the cookie go to the doctor?", "It felt crummy."},
		{"I told a joke about paper. It was tearable.", "I told a joke about paper. It was tearable.", ""},
		{"What is up?", "What is up?", ""},
	} {
		if s, p := splitJoke(c.in); s != c.setup || p != c.punch {
			t.Errorf("splitJoke(%q) = %q, %q", c.in, s, p)
		}
	}
}
