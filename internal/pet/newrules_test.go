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
