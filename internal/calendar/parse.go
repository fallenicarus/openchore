// Package calendar reads iCal feeds (Google's "secret address", iCloud,
// Outlook) into a short window of upcoming events. Read-only.
package calendar

import (
	"bytes"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	ics "github.com/arran4/golang-ical"
	"github.com/liftedkilt/openchore/internal/model"
	"github.com/teambition/rrule-go"
)

const (
	dayLayout = "2006-01-02"
	// Limits on what one feed can make us do or keep.
	maxEvents = 600
	maxSteps  = 100_000
	// parseBudget bounds the work one feed can cost: some rules are expensive
	// to expand, or never match at all.
	parseBudget = 5 * time.Second
	maxTitle    = 140
)

var (
	errNotCalendar = errors.New("not a calendar")
	errTooComplex  = errors.New("the calendar has too many complicated repeats to read")
)

// Outlook names zones the Windows way.
var windowsZones = map[string]string{
	"Dateline Standard Time":          "Etc/GMT+12",
	"UTC-11":                          "Etc/GMT+11",
	"Hawaiian Standard Time":          "Pacific/Honolulu",
	"Alaskan Standard Time":           "America/Anchorage",
	"Pacific Standard Time":           "America/Los_Angeles",
	"US Mountain Standard Time":       "America/Phoenix",
	"Mountain Standard Time":          "America/Denver",
	"Central America Standard Time":   "America/Guatemala",
	"Central Standard Time":           "America/Chicago",
	"Central Standard Time (Mexico)":  "America/Mexico_City",
	"Canada Central Standard Time":    "America/Regina",
	"SA Pacific Standard Time":        "America/Bogota",
	"Eastern Standard Time":           "America/New_York",
	"US Eastern Standard Time":        "America/Indiana/Indianapolis",
	"Atlantic Standard Time":          "America/Halifax",
	"SA Western Standard Time":        "America/La_Paz",
	"Newfoundland Standard Time":      "America/St_Johns",
	"E. South America Standard Time":  "America/Sao_Paulo",
	"Argentina Standard Time":         "America/Argentina/Buenos_Aires",
	"Pacific SA Standard Time":        "America/Santiago",
	"Greenland Standard Time":         "America/Nuuk",
	"Azores Standard Time":            "Atlantic/Azores",
	"GMT Standard Time":               "Europe/London",
	"Greenwich Standard Time":         "Atlantic/Reykjavik",
	"W. Europe Standard Time":         "Europe/Berlin",
	"Central Europe Standard Time":    "Europe/Budapest",
	"Romance Standard Time":           "Europe/Paris",
	"Central European Standard Time":  "Europe/Warsaw",
	"W. Central Africa Standard Time": "Africa/Lagos",
	"GTB Standard Time":               "Europe/Bucharest",
	"FLE Standard Time":               "Europe/Kiev",
	"E. Europe Standard Time":         "Europe/Chisinau",
	"Israel Standard Time":            "Asia/Jerusalem",
	"South Africa Standard Time":      "Africa/Johannesburg",
	"Egypt Standard Time":             "Africa/Cairo",
	"Turkey Standard Time":            "Europe/Istanbul",
	"Russian Standard Time":           "Europe/Moscow",
	"Arab Standard Time":              "Asia/Riyadh",
	"Arabic Standard Time":            "Asia/Baghdad",
	"E. Africa Standard Time":         "Africa/Nairobi",
	"Iran Standard Time":              "Asia/Tehran",
	"Arabian Standard Time":           "Asia/Dubai",
	"Pakistan Standard Time":          "Asia/Karachi",
	"India Standard Time":             "Asia/Kolkata",
	"Sri Lanka Standard Time":         "Asia/Colombo",
	"Nepal Standard Time":             "Asia/Kathmandu",
	"Bangladesh Standard Time":        "Asia/Dhaka",
	"SE Asia Standard Time":           "Asia/Bangkok",
	"China Standard Time":             "Asia/Shanghai",
	"Singapore Standard Time":         "Asia/Singapore",
	"W. Australia Standard Time":      "Australia/Perth",
	"Taipei Standard Time":            "Asia/Taipei",
	"Tokyo Standard Time":             "Asia/Tokyo",
	"Korea Standard Time":             "Asia/Seoul",
	"Cen. Australia Standard Time":    "Australia/Adelaide",
	"AUS Central Standard Time":       "Australia/Darwin",
	"E. Australia Standard Time":      "Australia/Brisbane",
	"AUS Eastern Standard Time":       "Australia/Sydney",
	"Tasmania Standard Time":          "Australia/Hobart",
	"West Pacific Standard Time":      "Pacific/Port_Moresby",
	"New Zealand Standard Time":       "Pacific/Auckland",
	"Fiji Standard Time":              "Pacific/Fiji",
}

// zones: local is for times without a zone and for the days shown; fallback
// for zone names we don't know.
type zones struct{ local, fallback *time.Location }

type moment struct {
	t      time.Time
	allDay bool
}

// parseMoment reads one iCal date or date-time. Times without a zone, and
// zones we don't know, are taken as local.
func parseMoment(value, tzid string, local, fallback *time.Location) (moment, error) {
	value = strings.TrimSpace(value)
	if len(value) == 8 {
		t, err := time.ParseInLocation("20060102", value, local)
		return moment{t, true}, err
	}
	if strings.HasSuffix(value, "Z") {
		t, err := time.Parse("20060102T150405Z", value)
		return moment{t: t}, err
	}
	loc := local
	if tzid = strings.Trim(tzid, `"`); tzid != "" {
		loc = fallback
		if w, ok := windowsZones[tzid]; ok {
			tzid = w
		}
		if l, err := time.LoadLocation(tzid); err == nil {
			loc = l
		}
	}
	t, err := time.ParseInLocation("20060102T150405", value, loc)
	return moment{t: t}, err
}

func param(p *ics.IANAProperty, name string) string {
	if v := p.ICalParameters[name]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// moments reads every date in the named properties (EXDATE and RDATE may
// repeat and may list several).
func moments(ev *ics.VEvent, name string, z zones) []moment {
	var out []moment
	for i := range ev.Properties {
		p := &ev.Properties[i]
		if !strings.EqualFold(p.IANAToken, name) {
			continue
		}
		for _, v := range strings.Split(p.Value, ",") {
			if m, err := parseMoment(v, param(p, "TZID"), z.local, z.fallback); err == nil {
				out = append(out, m)
			}
		}
	}
	return out
}

func value(ev *ics.VEvent, name string) string {
	for i := range ev.Properties {
		if strings.EqualFold(ev.Properties[i].IANAToken, name) {
			return ev.Properties[i].Value
		}
	}
	return ""
}

func title(ev *ics.VEvent) string {
	s := strings.Join(strings.Fields(ics.FromText(value(ev, "SUMMARY"))), " ")
	if utf8.RuneCountInString(s) > maxTitle {
		s = string([]rune(s)[:maxTitle-1]) + "…"
	}
	return s
}

// span is how long an event lasts: whole days for all-day ones.
func span(ev *ics.VEvent, start moment, z zones) (days int, length time.Duration) {
	if end := moments(ev, "DTEND", z); len(end) > 0 {
		length = end[0].t.Sub(start.t)
	} else if d, ok := duration(value(ev, "DURATION")); ok {
		length = d
	}
	if length < 0 {
		length = 0
	}
	if start.allDay {
		// Rounded, so a day with a clock change still counts as one.
		days = int((length + 12*time.Hour) / (24 * time.Hour))
		if days < 1 {
			days = 1
		}
	}
	return days, length
}

// duration reads an iCal duration such as P1D or PT1H30M.
func duration(s string) (time.Duration, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "+")
	if !strings.HasPrefix(s, "P") {
		return 0, false
	}
	var total time.Duration
	n := 0
	for _, c := range s[1:] {
		switch {
		case c >= '0' && c <= '9':
			if n = n*10 + int(c-'0'); n > 100_000 {
				return 0, false
			}
			continue
		case c == 'W':
			total += time.Duration(n) * 7 * 24 * time.Hour
		case c == 'D':
			total += time.Duration(n) * 24 * time.Hour
		case c == 'H':
			total += time.Duration(n) * time.Hour
		case c == 'M':
			total += time.Duration(n) * time.Minute
		case c == 'S':
			total += time.Duration(n) * time.Second
		case c != 'T':
			return 0, false
		}
		n = 0
	}
	return total, true
}

func occurrence(name string, start moment, days int, length time.Duration, local *time.Location) model.CalendarEvent {
	if start.allDay {
		return model.CalendarEvent{
			Title: name, AllDay: true,
			StartDate: start.t.Format(dayLayout),
			EndDate:   start.t.AddDate(0, 0, days-1).Format(dayLayout),
		}
	}
	s, e := start.t.UTC(), start.t.Add(length).UTC()
	last := e
	if e.After(s) {
		last = e.Add(-time.Nanosecond) // ending at midnight isn't the next day
	}
	return model.CalendarEvent{
		Title: name, Start: &s, End: &e,
		StartDate: s.In(local).Format(dayLayout),
		EndDate:   last.In(local).Format(dayLayout),
	}
}

// starts lists the start times of a repeating event that could fall before
// until and not end before from.
func starts(ev *ics.VEvent, first moment, from, until time.Time, length time.Duration, z zones, deadline time.Time) []time.Time {
	rule := value(ev, "RRULE")
	extra := moments(ev, "RDATE", z)
	var out []time.Time
	add := func(t time.Time) bool {
		if t.Add(length).Before(from) {
			return true
		}
		if !t.Before(until) {
			return false
		}
		out = append(out, t)
		return len(out) < maxEvents
	}
	if rule == "" {
		add(first.t)
	} else {
		opt, err := rrule.StrToROptionInLocation(rule, first.t.Location())
		// Nothing a family plans repeats by the minute.
		if err != nil || opt.Freq > rrule.HOURLY {
			add(first.t)
		} else {
			opt.Dtstart = skipAhead(opt, first.t, from.Add(-length))
			if r, err := rrule.NewRRule(*opt); err == nil {
				next := r.Iterator()
				for i := 0; i < maxSteps && (i%500 != 499 || time.Now().Before(deadline)); i++ {
					t, ok := next()
					if !ok || !add(t) {
						break
					}
				}
			}
		}
	}
	for _, m := range extra {
		add(m.t)
	}
	return out
}

// skipAhead moves the start of a long-running daily or weekly rule to shortly
// before from, by whole intervals so the pattern is unchanged. Rules with a
// COUNT have to be counted from their real start.
func skipAhead(opt *rrule.ROption, start, from time.Time) time.Time {
	period := 0
	switch opt.Freq {
	case rrule.DAILY:
		period = 1
	case rrule.WEEKLY:
		period = 7
	}
	if period == 0 || opt.Count != 0 {
		return start
	}
	period *= max(opt.Interval, 1)
	n := int(from.Sub(start)/(24*time.Hour))/period - 2
	if n <= 0 {
		return start
	}
	// Whole periods keep the weekday.
	return start.AddDate(0, 0, n*period)
}

// Parse returns the events in data that touch [from, until), expanded and in
// the local time zone's days, oldest first.
func Parse(data []byte, from, until time.Time, local *time.Location) (events []model.CalendarEvent, err error) {
	// The input is someone else's: a parser crash is a bad feed, not ours.
	defer func() {
		if recover() != nil {
			events, err = nil, errNotCalendar
		}
	}()
	if !bytes.Contains(data[:min(len(data), 1024)], []byte("BEGIN:VCALENDAR")) {
		return nil, errNotCalendar
	}
	cal, err := ics.ParseCalendar(bytes.NewReader(data))
	if err != nil {
		return nil, errNotCalendar
	}

	fallback := local
	// A zone name we don't know falls back to the calendar's own, if it says.
	for _, p := range cal.CalendarProperties {
		if strings.EqualFold(p.IANAToken, "X-WR-TIMEZONE") {
			if l, err := time.LoadLocation(p.Value); err == nil && p.Value != "" {
				fallback = l
			}
		}
	}

	z := zones{local, fallback}

	// Edited or cancelled single occurrences replace the one they name.
	replaced := map[string]map[int64]bool{}
	all := cal.Events()
	for _, ev := range all {
		for _, m := range moments(ev, "RECURRENCE-ID", z) {
			uid := value(ev, "UID")
			if replaced[uid] == nil {
				replaced[uid] = map[int64]bool{}
			}
			replaced[uid][m.t.Unix()] = true
		}
	}

	out := []model.CalendarEvent{}
	keep := func(e model.CalendarEvent) {
		if e.EndDate >= from.In(local).Format(dayLayout) && e.StartDate < until.In(local).Format(dayLayout) {
			out = append(out, e)
		}
	}
	deadline := time.Now().Add(parseBudget)
	for _, ev := range all {
		if time.Now().After(deadline) {
			return nil, errTooComplex
		}
		begin := moments(ev, "DTSTART", z)
		if len(begin) == 0 || strings.EqualFold(value(ev, "STATUS"), "CANCELLED") {
			continue
		}
		first, name := begin[0], title(ev)
		if name == "" {
			continue
		}
		days, length := span(ev, first, z)
		if value(ev, "RECURRENCE-ID") != "" {
			keep(occurrence(name, first, days, length, local))
			continue
		}
		skip := map[int64]bool{}
		for _, m := range moments(ev, "EXDATE", z) {
			skip[m.t.Unix()] = true
		}
		uid := value(ev, "UID")
		reach := length
		if first.allDay {
			reach = time.Duration(days) * 24 * time.Hour
		}
		for _, t := range starts(ev, first, from, until, reach, z, deadline) {
			if !skip[t.Unix()] && !replaced[uid][t.Unix()] {
				keep(occurrence(name, moment{t, first.allDay}, days, length, local))
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.StartDate != b.StartDate {
			return a.StartDate < b.StartDate
		}
		if a.AllDay || b.AllDay {
			return a.AllDay && !b.AllDay
		}
		return a.Start.Before(*b.Start)
	})
	if len(out) > maxEvents {
		out = out[:maxEvents]
	}
	return out, nil
}
