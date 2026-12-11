package pet

import (
	"testing"

	"github.com/liftedkilt/openchore/internal/model"
)

func TestSplitTotalsExactly(t *testing.T) {
	for _, tc := range []struct{ total, n int }{{15, 4}, {15, 5}, {20, 5}, {20, 3}, {15, 7}, {0, 3}} {
		sum := 0
		for i := 0; i < tc.n; i++ {
			sum += Split(tc.total, tc.n, i)
		}
		if sum != tc.total {
			t.Errorf("Split(%d over %d) sums to %d", tc.total, tc.n, sum)
		}
	}
	if got := []int{Split(15, 4, 0), Split(15, 4, 1), Split(15, 4, 2), Split(15, 4, 3)}; got[0] != 4 || got[3] != 3 {
		t.Errorf("15 over 4 = %v, want 4,4,4,3", got)
	}
}

func TestApplyNewNight(t *testing.T) {
	r := model.DefaultPetNewRules()
	p := &model.Pet{Health: 50, Fullness: 5, Joy: 90, SickDays: 3}
	if reached := ApplyNewNight(p, r, NewNight{Behaviour: Behaviour{Logged: true, Net: 2}}); !reached {
		t.Fatal("joy 110 should reach 100")
	}
	if p.Health != 45 || p.Fullness != 0 || p.Joy != 100 || p.SickDays != 0 || !p.JoyPickPending {
		t.Fatalf("night: %+v", p)
	}
	ApplyNewNight(p, r, NewNight{Behaviour: Behaviour{Logged: true, Net: -4}})
	if p.Joy != 100 || p.Health != 40 {
		t.Fatalf("pending night: %+v", p)
	}
	q := &model.Pet{Health: 50, Fullness: 50, Joy: 50}
	ApplyNewNight(q, r, NewNight{Paused: true})
	if q.Fullness != 50 || q.Joy != 50 {
		t.Fatalf("paused night changed it: %+v", q)
	}
}

func sched(id int64, due string, sibling bool) model.ScheduledChore {
	d := due
	return model.ScheduledChore{ScheduleID: id, Category: model.CategoryCore, DueBy: &d, CompletedBySibling: sibling}
}

func TestCompletionSharePoolAndSiblingClaims(t *testing.T) {
	r := model.DefaultPetNewRules() // 15 health, 20 food
	day := []model.ScheduledChore{sched(1, "08:00", false), sched(2, "09:00", false), sched(3, "10:00", false), sched(4, "11:00", false)}
	none := Granted{Schedules: map[int64]bool{}}
	// Nothing granted yet: the plain split, 4,4,4,3.
	for id, want := range map[int64]int{1: 4, 2: 4, 3: 4, 4: 3} {
		if s, ok := CompletionShare(day, id, r, 80, none); !ok || s.Health != want || s.BaseHealth != want {
			t.Errorf("chore %d: %+v, want %d", id, s, want)
		}
	}
	// Ticking out of order gives the same shares as the plain split.
	g := Granted{Health: 3, Food: 5, Schedules: map[int64]bool{4: true}}
	if s, _ := CompletionShare(day, 1, r, 80, g); s.Health != 4 {
		t.Errorf("after the last chore: %+v", s)
	}
	// A sibling takes chore 3 after chore 1 gave 4: the rest share 11.
	day[2].CompletedBySibling = true
	g = Granted{Health: 4, Food: 5, Schedules: map[int64]bool{1: true}}
	if _, ok := CompletionShare(day, 3, r, 80, g); ok {
		t.Error("a chore a sibling took gave something")
	}
	s2, _ := CompletionShare(day, 2, r, 80, g)
	g.Health, g.Food, g.Schedules[2] = g.Health+s2.BaseHealth, g.Food+s2.BaseFood, true
	s4, _ := CompletionShare(day, 4, r, 80, g)
	if s2.Health != 6 || s4.Health != 5 || 4+s2.Health+s4.Health != 15 || 5+s2.Food+s4.Food != 20 {
		t.Errorf("after the claim: %+v %+v", s2, s4)
	}
	// The sibling un-ticks; chore 3 comes back but the day is already full.
	day[2].CompletedBySibling = false
	g.Health, g.Food, g.Schedules[4] = g.Health+s4.BaseHealth, g.Food+s4.BaseFood, true
	if s, ok := CompletionShare(day, 3, r, 80, g); !ok || s.Health != 0 || s.Food != 0 {
		t.Errorf("past the full day: %+v", s)
	}
	// Comeback doubles the applied share, not the base.
	if s, _ := CompletionShare(day, 1, r, 10, none); s.Health != 8 || s.BaseHealth != 4 {
		t.Errorf("comeback: %+v", s)
	}
}

func TestTreatsUnlockedNotice(t *testing.T) {
	r := model.DefaultPetNewRules() // unlocks at 80; +20 / -20 / -5
	up := NewNight{Behaviour: Behaviour{Logged: true, Net: 1}}
	down := NewNight{Behaviour: Behaviour{Logged: true, Net: -1}}
	even := NewNight{Behaviour: Behaviour{Logged: true}}
	p := &model.Pet{Health: 50, Fullness: 80, Joy: 70}
	ApplyNewNight(p, r, up) // 90: crossed
	if !p.TreatsUnlocked {
		t.Fatal("crossing up to 80 didn't raise the notice")
	}
	p.TreatsUnlocked = false  // seen
	ApplyNewNight(p, r, even) // 85: still above
	if p.TreatsUnlocked {
		t.Fatal("staying above raised it again")
	}
	ApplyNewNight(p, r, down) // 65: below
	p.TreatsUnlocked = true
	ApplyNewNight(p, r, NewNight{}) // nothing logged, still 65
	if p.TreatsUnlocked {
		t.Fatal("below the line kept the notice")
	}
	ApplyNewNight(p, r, up) // 85: crossed again
	if !p.TreatsUnlocked {
		t.Fatal("crossing again didn't raise it")
	}
}

func TestCanTreatWhenVerySick(t *testing.T) {
	r := model.DefaultPetNewRules()
	p := &model.Pet{Name: "Daisy", Health: VerySickBelow - 1, Joy: 90}
	if msg := CanTreatOrPlay(p, r, model.PetActionTreat); msg == "" {
		t.Fatal("very sick animal got a treat")
	}
	if msg := CanTreatOrPlay(p, r, model.PetActionPlay); msg != "" {
		t.Fatalf("play refused by the joy check: %s", msg) // play's sickness check is checkPetReward's
	}
	p.Health = VerySickBelow
	if msg := CanTreatOrPlay(p, r, model.PetActionTreat); msg != "" {
		t.Fatalf("treat refused at the line: %s", msg)
	}
}
