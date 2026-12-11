package pet

import (
	"sort"

	"github.com/liftedkilt/openchore/internal/model"
)

// The New ruleset (pets_ruleset = "new", docs/pets.md). Health and food come
// from each chore as it's ticked (a full day of chores adds up to exactly
// FullDayHealth / FullDayFood), joy comes from the day's behaviour, and the
// only health loss is going hungry. Nothing dies.

// Split shares total out over n chores so the shares add up to exactly
// total: the first total%n chores get one more (15 over 4 = 4,4,4,3).
// i is the chore's place (0-based) in due-time order.
func Split(total, n, i int) int {
	if n <= 0 || i < 0 || i >= n {
		return 0
	}
	share := total / n
	if i < total%n {
		share++
	}
	return share
}

// dueKey sorts chores with no due time after those with one.
func dueKey(c model.ScheduledChore) string {
	if c.DueBy == nil || *c.DueBy == "" {
		return "99:99"
	}
	return *c.DueBy
}

// CountedInDueOrder returns the chores that count toward the day
// (model.CountsTowardDay: Must-do and Every-day; Optional and Bonus never
// do), earliest due first, then by schedule id, so the split is stable.
func CountedInDueOrder(chores []model.ScheduledChore) []model.ScheduledChore {
	var out []model.ScheduledChore
	for _, c := range chores {
		if model.CountsTowardDay(c.Category) {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		ka, kb := dueKey(out[a]), dueKey(out[b])
		if ka != kb {
			return ka < kb
		}
		return out[a].ScheduleID < out[b].ScheduleID
	})
	return out
}

// CompletionShare is the health and food one ticked chore gives under the
// New rules: its share of the day's FullDayHealth and FullDayFood among the
// day's counted chores (today), with the health share multiplied while the
// animal is below ComebackBelow. ok is false when the chore doesn't count
// toward the day (or isn't one of today's), so it gives nothing.
func CompletionShare(today []model.ScheduledChore, scheduleID int64, r model.PetNewRules, health int) (h, f int, ok bool) {
	counted := CountedInDueOrder(today)
	for i, c := range counted {
		if c.ScheduleID != scheduleID {
			continue
		}
		h = Split(r.FullDayHealth, len(counted), i)
		if health < r.ComebackBelow {
			h *= r.ComebackMultiplier
		}
		return h, Split(r.FullDayFood, len(counted), i), true
	}
	return 0, 0, false
}

// Behaviour is what a person's behaviour log looked like on one day.
type Behaviour struct {
	Logged bool // anything was logged (positive or negative)
	Net    int  // behaviour points, positives plus negatives
}

// NewNight is one night's check under the New rules.
type NewNight struct {
	Paused    bool
	Behaviour Behaviour
}

// ApplyNewNight changes the animal for one finished day under the New rules:
// food drops, an empty bowl costs health (the only health loss), and joy
// follows the day's behaviour net. Missed chores cost nothing and nothing
// can die, so the sick-night count is cleared. While a free item is waiting
// to be picked joy stays at 100. It reports whether joy just reached 100
// (the caller marks the free pick pending).
func ApplyNewNight(p *model.Pet, r model.PetNewRules, n NewNight) (reached bool) {
	p.SickDays = 0
	if n.Paused {
		return false
	}
	p.Fullness = clamp(p.Fullness - r.NightlyFoodDrop)
	if p.Fullness == 0 {
		p.Health = clamp(p.Health - r.StarveHealth)
	}
	if p.JoyPickPending {
		p.Joy = 100
		return false
	}
	switch b := n.Behaviour; {
	case !b.Logged:
	case b.Net > 0:
		p.Joy += r.JoyPositiveDay
	case b.Net < 0:
		p.Joy -= r.JoyNegativeDay
	default:
		p.Joy -= r.JoyNeutralDay
	}
	p.Joy = clamp(p.Joy)
	if p.Joy >= 100 {
		p.JoyPickPending = true
		return true
	}
	return false
}

// CanTreatOrPlay reports why a treat or play can't happen under the New
// rules ("" = it can): it unlocks at TreatPlayUnlockJoy and costs
// TreatPlayCost joy, never points or food.
func CanTreatOrPlay(p *model.Pet, r model.PetNewRules) string {
	if p.JoyPickPending {
		return p.Name + " has a free present waiting. Pick it first!"
	}
	if p.Joy < r.TreatPlayUnlockJoy || p.Joy < r.TreatPlayCost {
		return p.Name + " needs more joy first. Good behaviour brings joy."
	}
	return ""
}
