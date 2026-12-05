package calendar

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func feed(events ...string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" + strings.ReplaceAll(strings.Join(events, ""), "\n", "\r\n") + "END:VCALENDAR\r\n")
}

func event(lines ...string) string {
	return "BEGIN:VEVENT\n" + strings.Join(lines, "\n") + "\nEND:VEVENT\n"
}

func parse(t *testing.T, from string, days int, events ...string) []string {
	t.Helper()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	start, _ := time.ParseInLocation(dayLayout, from, ny)
	got, err := Parse(feed(events...), start, start.AddDate(0, 0, days), ny)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range got {
		if e.AllDay {
			out = append(out, e.StartDate+".."+e.EndDate+" "+e.Title)
		} else {
			out = append(out, e.Start.In(ny).Format("2006-01-02 15:04")+" "+e.Title)
		}
	}
	return out
}

func expect(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAllDayAndSpanning(t *testing.T) {
	expect(t, parse(t, "2026-12-05", 7,
		// Began before the window and still running; DTEND is exclusive.
		event("UID:a", "SUMMARY:Grandma\\, visiting", "DTSTART;VALUE=DATE:20261203", "DTEND;VALUE=DATE:20261207"),
		event("UID:b", "SUMMARY:Over", "DTSTART;VALUE=DATE:20261204", "DTEND;VALUE=DATE:20261205"),
		event("UID:c", "SUMMARY:Later", "DTSTART;VALUE=DATE:20261212"),
		event("UID:d", "SUMMARY:UTC", "DTSTART:20261206T020000Z", "DURATION:PT1H"),
		event("UID:e", "SUMMARY:Outlook", "DTSTART;TZID=Pacific Standard Time:20261207T090000"),
	), "2026-12-03..2026-12-06 Grandma, visiting", "2026-12-05 21:00 UTC", "2026-12-07 12:00 Outlook")
}

func TestRepeatsExceptionsAndDST(t *testing.T) {
	// Clocks go forward on 2027-03-14: the lesson stays at 15:30.
	expect(t, parse(t, "2027-03-08", 21,
		event("UID:p", "SUMMARY:Piano", "DTSTART;TZID=America/New_York:20260105T153000", "DTEND;TZID=America/New_York:20260105T160000",
			"RRULE:FREQ=WEEKLY;BYDAY=MO", "EXDATE;TZID=America/New_York:20270322T153000"),
	), "2027-03-08 15:30 Piano", "2027-03-15 15:30 Piano")
	expect(t, parse(t, "2026-12-07", 21,
		event("UID:s", "SUMMARY:Soccer", "DTSTART;TZID=America/New_York:20261207T180000", "RRULE:FREQ=WEEKLY;COUNT=3"),
		event("UID:s", "SUMMARY:Soccer (moved)", "RECURRENCE-ID;TZID=America/New_York:20261214T180000", "DTSTART;TZID=America/New_York:20261215T170000"),
		event("UID:s", "SUMMARY:Soccer", "STATUS:CANCELLED", "RECURRENCE-ID;TZID=America/New_York:20261221T180000", "DTSTART;TZID=America/New_York:20261221T180000"),
	), "2026-12-07 18:00 Soccer", "2026-12-15 17:00 Soccer (moved)")
	expect(t, parse(t, "2026-12-05", 3,
		event("UID:y", "SUMMARY:Birthday", "DTSTART;VALUE=DATE:20151206", "RRULE:FREQ=YEARLY"),
	), "2026-12-06..2026-12-06 Birthday")
}

func TestHostileFeeds(t *testing.T) {
	// Endless or dense rules stay bounded.
	if got := parse(t, "2026-12-05", 35, event("UID:x", "SUMMARY:S", "DTSTART:19000101T000000Z", "RRULE:FREQ=SECONDLY")); len(got) != 0 {
		t.Errorf("by-the-second rule gave %d events", len(got))
	}
	if got := parse(t, "2026-12-05", 35, event("UID:x", "SUMMARY:H", "DTSTART:20261205T000000Z", "RRULE:FREQ=HOURLY")); len(got) > maxEvents {
		t.Errorf("hourly rule gave %d events", len(got))
	}
	if _, err := Parse([]byte("<html>sign in</html>"), time.Now(), time.Now().AddDate(0, 0, 7), time.UTC); err == nil {
		t.Error("a web page was read as a calendar")
	}
}

func TestAddressGuard(t *testing.T) {
	for _, bad := range []string{"http://example.com/a.ics", "file:///etc/passwd", "https://127.0.0.1/a.ics", "https://192.168.1.4/a.ics", "https://[::1]/a.ics", "nonsense"} {
		if _, err := CleanURL(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	if got, err := CleanURL(" webcal://example.com/a.ics "); err != nil || got != "https://example.com/a.ics" {
		t.Errorf("webcal: %q %v", got, err)
	}
	// A name that resolves to a private address is refused when connecting,
	// and the error doesn't carry the secret address.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("reached a private server") }))
	defer srv.Close()
	for _, address := range []string{srv.URL + "/secret-token.ics", strings.Replace(srv.URL, "127.0.0.1", "localhost", 1) + "/secret-token.ics"} {
		_, err := fetch(context.Background(), guardedClient(), address)
		if err == nil || strings.Contains(err.Error(), "secret-token") || !strings.Contains(err.Error(), "not allowed") {
			t.Errorf("fetch: %v", err)
		}
	}
	plain, _ := http.NewRequest(http.MethodGet, "http://example.com/", nil)
	if checkRedirect(plain, nil) == nil {
		t.Error("redirect to http allowed")
	}
}

func TestOldAndCostlyRules(t *testing.T) {
	// Skipping ahead keeps the pattern of rules that began long ago.
	expect(t, parse(t, "2026-12-07", 21,
		event("UID:w", "SUMMARY:Fortnightly", "DTSTART;TZID=America/New_York:19000101T090000", "RRULE:FREQ=WEEKLY;INTERVAL=2"),
	), "2026-12-14 09:00 Fortnightly")
	expect(t, parse(t, "2026-12-07", 3,
		event("UID:d", "SUMMARY:Daily", "DTSTART;VALUE=DATE:17000101", "RRULE:FREQ=DAILY;INTERVAL=3"),
	), "2026-12-07..2026-12-07 Daily")
	var many []string
	for i := 0; i < 2000; i++ {
		many = append(many, event(fmt.Sprintf("UID:%d", i), "SUMMARY:Never", "DTSTART:19000101T000000Z", "RRULE:FREQ=DAILY;BYMONTH=2;BYMONTHDAY=31"))
	}
	start := time.Now()
	_, err := Parse(feed(many...), start, start.AddDate(0, 0, 35), time.UTC)
	if err != errTooComplex || time.Since(start) > 3*parseBudget {
		t.Errorf("costly feed: %v after %s", err, time.Since(start))
	}
}

func TestUnknownZoneUsesTheCalendars(t *testing.T) {
	expect(t, parse(t, "2026-12-07", 2,
		"X-WR-TIMEZONE:Asia/Tokyo\n",
		event("UID:z", "SUMMARY:Call", "DTSTART;TZID=Customized Time Zone:20261208T090000"),
		event("UID:t", "SUMMARY:Tokyo", "DTSTART;TZID=Tokyo Standard Time:20261208T100000"),
	), "2026-12-07 19:00 Call", "2026-12-07 20:00 Tokyo")
}
