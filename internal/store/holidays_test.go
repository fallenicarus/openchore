package store_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

// The week of Monday 1 June 2026.
const (
	monday   = "2026-06-01"
	tuesday  = "2026-06-02"
	friday   = "2026-06-05"
	saturday = "2026-06-06"
	sunday   = "2026-06-07"
)

func titles(t *testing.T, s *store.Store, userID int64, date string) string {
	t.Helper()
	cs, err := s.GetScheduledChoresForUser(context.Background(), userID, []string{date}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range cs {
		out = append(out, c.Title)
	}
	slices.Sort(out)
	return strings.Join(out, ",")
}

func wantTitles(t *testing.T, s *store.Store, userID int64, date, want string) {
	t.Helper()
	if got := titles(t, s, userID, date); got != want {
		t.Errorf("user %d on %s: got %q, want %q", userID, date, got, want)
	}
}

func holiday(t *testing.T, s *store.Store, today string, h model.Holiday) int64 {
	t.Helper()
	if h.Name == "" {
		h.Name = "Break"
	}
	if h.UseDay == "" {
		h.UseDay = model.HolidaySaturday
	}
	if err := s.SaveHoliday(context.Background(), &h, today); err != nil {
		t.Fatalf("SaveHoliday: %v", err)
	}
	return h.ID
}

func tickOn(t *testing.T, s *store.Store, schedule, user int64, date string) {
	t.Helper()
	if err := s.CompleteChore(context.Background(), &model.ChoreCompletion{
		ChoreScheduleID: schedule, CompletedBy: user, Status: model.StatusApproved, CompletionDate: date,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestHolidaySwapsWeekdays(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()
	kid := createTestUser(t, s, "Ava", "child")
	other := createTestUser(t, s, "Ben", "child")
	for _, u := range []int64{kid.ID, other.ID} {
		for title, days := range map[string][]int{"School bag": {1, 2, 3, 4, 5}, "Car": {6}, "Garden": {0}} {
			c := createTestChore(t, s, title, 5, kid.ID)
			for _, d := range days {
				createTestSchedule(t, s, c.ID, u, d)
			}
		}
	}
	// One-off and every-N-days chores stay on their own dates.
	start, one, n := monday, tuesday, 2
	dentist := createTestChore(t, s, "Dentist", 0, kid.ID)
	plants := createTestChore(t, s, "Plants", 0, kid.ID)
	for _, cs := range []*model.ChoreSchedule{
		{ChoreID: dentist.ID, SpecificDate: &one},
		{ChoreID: plants.ID, RecurrenceInterval: &n, RecurrenceStart: &start},
	} {
		cs.AssignedTo, cs.AssignmentType, cs.PointsMultiplier, cs.ExpiryPenalty = kid.ID, "individual", 1, "block"
		if err := s.CreateSchedule(ctx, cs); err != nil {
			t.Fatal(err)
		}
	}

	holiday(t, s, monday, model.Holiday{StartDate: tuesday, EndDate: sunday, UserIDs: []int64{kid.ID}})
	wantTitles(t, s, kid.ID, monday, "Plants,School bag")
	wantTitles(t, s, kid.ID, tuesday, "Car,Dentist")
	wantTitles(t, s, kid.ID, friday, "Car,Plants")
	wantTitles(t, s, kid.ID, saturday, "Car")
	wantTitles(t, s, kid.ID, sunday, "Garden,Plants")
	wantTitles(t, s, kid.ID, "2026-06-08", "School bag")
	wantTitles(t, s, other.ID, tuesday, "School bag")

	holiday(t, s, monday, model.Holiday{StartDate: tuesday, EndDate: friday, UseDay: model.HolidaySunday, UserIDs: []int64{other.ID}})
	wantTitles(t, s, other.ID, tuesday, "Garden")
	wantTitles(t, s, other.ID, saturday, "Car")

	// Due-time alerts follow the same day.
	due := "09:00"
	bag := createTestChore(t, s, "Bus", 0, kid.ID)
	tue := 2
	if err := s.CreateSchedule(ctx, &model.ChoreSchedule{ChoreID: bag.ID, AssignedTo: kid.ID, AssignmentType: "individual",
		DayOfWeek: &tue, DueBy: &due, StartDate: &start, PointsMultiplier: 1, ExpiryPenalty: "block"}); err != nil {
		t.Fatal(err)
	}
	if e, err := s.GetExpiredChores(ctx, tuesday, "10:00"); err != nil || len(e) != 0 {
		t.Errorf("replaced chore reported as overdue: %v %v", e, err)
	}
	if e, _ := s.GetExpiredChores(ctx, "2026-06-09", "10:00"); len(e) != 1 {
		t.Errorf("overdue after the holiday: %v", e)
	}
}

func TestHolidaySkippedChores(t *testing.T) {
	s := setupStore(t)
	ava := createTestUser(t, s, "Ava", "child")
	ben := createTestUser(t, s, "Ben", "child")
	car := createTestChore(t, s, "Car", 20, ava.ID)
	createTestSchedule(t, s, car.ID, ava.ID, 6)
	for d := range 7 { // every day for Ben, so not weekend-only
		createTestSchedule(t, s, car.ID, ben.ID, d)
	}
	holiday(t, s, monday, model.Holiday{StartDate: monday, EndDate: sunday, Everyone: true, SkipChoreIDs: []int64{car.ID, 999}})
	wantTitles(t, s, ava.ID, monday, "")
	wantTitles(t, s, ava.ID, saturday, "Car")
	wantTitles(t, s, ben.ID, monday, "Car")
}

func TestHolidayMidDayKeepsTickedChores(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()
	kid := createTestUser(t, s, "Ava", "child")
	teeth := createTestChore(t, s, "Teeth", 5, kid.ID)
	bag := createTestChore(t, s, "Bag", 5, kid.ID)
	bus := createTestChore(t, s, "Bus", 5, kid.ID)
	car := createTestChore(t, s, "Car", 5, kid.ID)
	teethMon := createTestSchedule(t, s, teeth.ID, kid.ID, 1)
	teethSat := createTestSchedule(t, s, teeth.ID, kid.ID, 6)
	bagMon := createTestSchedule(t, s, bag.ID, kid.ID, 1)
	createTestSchedule(t, s, bus.ID, kid.ID, 1)
	carSat := createTestSchedule(t, s, car.ID, kid.ID, 6)

	tickOn(t, s, teethMon.ID, kid.ID, monday)
	tickOn(t, s, bagMon.ID, kid.ID, monday)
	id := holiday(t, s, monday, model.Holiday{StartDate: monday, EndDate: friday, Everyone: true})
	// Teeth once (the ticked one), the undone Bus gone, Car added.
	wantTitles(t, s, kid.ID, monday, "Bag,Car,Teeth")
	cs, _ := s.GetScheduledChoresForUser(ctx, kid.ID, []string{monday}, time.Now())
	for _, c := range cs {
		if c.ScheduleID == teethSat.ID || (c.Title == "Teeth" && !c.Completed) {
			t.Errorf("Teeth is due a second time: %+v", c)
		}
	}

	// Called off the same day: what was ticked under it stays too.
	tickOn(t, s, carSat.ID, kid.ID, monday)
	if err := s.EndHoliday(ctx, id, monday); err != nil {
		t.Fatal(err)
	}
	wantTitles(t, s, kid.ID, monday, "Bag,Bus,Car,Teeth")
	wantTitles(t, s, kid.ID, tuesday, "")
	if hs, _ := s.ListHolidays(ctx, monday); len(hs) != 0 {
		t.Errorf("called-off holiday still listed: %v", hs)
	}
}

func TestHolidayChangesKeepFinishedDays(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()
	kid := createTestUser(t, s, "Ava", "child")
	for title, d := range map[string]int{"Mon": 1, "Tue": 2, "Fri": 5, "Sat": 6, "Sun": 0} {
		createTestSchedule(t, s, createTestChore(t, s, title, 5, kid.ID).ID, kid.ID, d)
	}
	id := holiday(t, s, monday, model.Holiday{StartDate: monday, EndDate: friday, Everyone: true, NoPenalties: true})
	// On Tuesday it switches to Sunday's chores: Monday keeps Saturday's.
	id = holiday(t, s, tuesday, model.Holiday{ID: id, StartDate: monday, EndDate: friday, UseDay: model.HolidaySunday, Everyone: true})
	wantTitles(t, s, kid.ID, monday, "Sat")
	wantTitles(t, s, kid.ID, tuesday, "Sun")
	if w, _ := s.PenaltiesWaived(ctx, kid.ID, monday); !w {
		t.Error("Monday lost its no-penalty rule")
	}
	if w, _ := s.PenaltiesWaived(ctx, kid.ID, tuesday); w {
		t.Error("Tuesday kept the old no-penalty rule")
	}
	if err := s.EndHoliday(ctx, id, friday); err != nil {
		t.Fatal(err)
	}
	wantTitles(t, s, kid.ID, tuesday, "Sun")
	wantTitles(t, s, kid.ID, friday, "Fri")
	if err := s.EndHoliday(ctx, id, friday); !errors.Is(err, store.ErrHolidayOver) {
		t.Errorf("ending it twice: %v", err)
	}
}

func TestHolidayOverlap(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()
	a := createTestUser(t, s, "Ava", "child")
	b := createTestUser(t, s, "Ben", "child")
	id := holiday(t, s, monday, model.Holiday{Name: "One", StartDate: tuesday, EndDate: friday, UserIDs: []int64{a.ID}})
	holiday(t, s, monday, model.Holiday{Name: "Two", StartDate: friday, EndDate: sunday, UserIDs: []int64{b.ID}})
	var overlap *store.HolidayOverlapError
	for _, h := range []model.Holiday{
		{StartDate: friday, EndDate: sunday, UserIDs: []int64{a.ID}},
		{StartDate: sunday, EndDate: sunday, Everyone: true},
		{ID: id, StartDate: tuesday, EndDate: friday, Everyone: true},
	} {
		h.Name, h.UseDay = "New", model.HolidaySaturday
		if err := s.SaveHoliday(ctx, &h, monday); !errors.As(err, &overlap) {
			t.Errorf("%+v: %v, want an overlap", h, err)
		}
	}
	if h, _ := s.GetHoliday(ctx, id); h == nil || h.Everyone || len(h.UserIDs) != 1 {
		t.Errorf("a refused change touched the holiday: %+v", h)
	}
	holiday(t, s, monday, model.Holiday{ID: id, StartDate: tuesday, EndDate: sunday, UserIDs: []int64{a.ID}})
}

func TestHolidayStreak(t *testing.T) {
	for _, tc := range []struct {
		name        string
		noPenalties bool
		tickTuesday bool
		want        int
	}{
		{"missed, no penalties: skipped", true, false, 2},
		{"done, no penalties: counts", true, true, 3},
		{"missed, penalties on: breaks", false, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := setupStore(t)
			ctx := context.Background()
			kid := createTestUser(t, s, "Ava", "child")
			c := createTestChore(t, s, "Teeth", 5, kid.ID)
			sched := map[int]int64{}
			for d := range 7 {
				sched[d] = createTestSchedule(t, s, c.ID, kid.ID, d).ID
			}
			holiday(t, s, tuesday, model.Holiday{StartDate: tuesday, EndDate: tuesday, Everyone: true, NoPenalties: tc.noPenalties})
			tickOn(t, s, sched[1], kid.ID, monday)
			if tc.tickTuesday {
				tickOn(t, s, sched[6], kid.ID, tuesday)
			}
			tickOn(t, s, sched[3], kid.ID, "2026-06-03")
			if err := s.RecalculateStreak(ctx, kid.ID, "2026-06-03"); err != nil {
				t.Fatal(err)
			}
			if st, _ := s.GetUserStreak(ctx, kid.ID); st.CurrentStreak != tc.want {
				t.Errorf("streak %d, want %d", st.CurrentStreak, tc.want)
			}
		})
	}
}
