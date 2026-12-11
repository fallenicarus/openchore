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

// Granted is what a person's animal has already been given today from
// chores under the New rules: the base shares (before the comeback
// multiplier) and the schedules those grants came from.
type Granted struct {
	Health, Food int
	Schedules    map[int64]bool
}

// Share is what one ticked chore gives: Health and Food as applied (health
// multiplied during a comeback), BaseHealth and BaseFood its part of the
// full day, which is what keeps a day from going over FullDayHealth /
// FullDayFood.
type Share struct {
	Health, Food         int
	BaseHealth, BaseFood int
}

// CompletionShare is the health and food one ticked (or excused) chore
// gives under the New rules. What's left of today's FullDayHealth and
// FullDayFood (the full day less what was already granted) is split over
// the counted chores that haven't been granted yet, earliest due first, and
// this chore takes its place's share. So shares already given stay fixed,
// a full day adds up to exactly the setting, and it can never go over. A
// first-come chore a sibling has taken drops out of the split, so the
// others grow. With nothing changing during the day this is the same as
// splitting the full day over all the chores (15 over 4 = 4,4,4,3). The
// health share is multiplied while the animal is below ComebackBelow. ok is
// false when the chore doesn't count toward the day, isn't one of today's,
// or a sibling took it, so it gives nothing.
func CompletionShare(today []model.ScheduledChore, scheduleID int64, r model.PetNewRules, health int, g Granted) (s Share, ok bool) {
	var open []model.ScheduledChore
	for _, c := range CountedInDueOrder(today) {
		switch {
		case c.ScheduleID == scheduleID:
			if c.CompletedBySibling {
				return Share{}, false
			}
		case c.CompletedBySibling, g.Schedules[c.ScheduleID]:
			continue
		}
		open = append(open, c)
	}
	for i, c := range open {
		if c.ScheduleID != scheduleID {
			continue
		}
		s.BaseHealth = Split(max(0, r.FullDayHealth-g.Health), len(open), i)
		s.BaseFood = Split(max(0, r.FullDayFood-g.Food), len(open), i)
		s.Health, s.Food = s.BaseHealth, s.BaseFood
		if health < r.ComebackBelow {
			s.Health *= r.ComebackMultiplier
		}
		return s, true
	}
	return Share{}, false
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
	before := p.Joy
	defer func() { noteTreatsUnlocked(p, r, before) }()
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

// noteTreatsUnlocked keeps the "Treats unlocked!" notice in step with joy:
// it is raised when joy crosses up to TreatPlayUnlockJoy from below, and
// dropped once joy falls below it again (so the next crossing raises it
// again). Staying above leaves it as it is (seen or not).
func noteTreatsUnlocked(p *model.Pet, r model.PetNewRules, before int) {
	switch {
	case p.Joy < r.TreatPlayUnlockJoy:
		p.TreatsUnlocked = false
	case before < r.TreatPlayUnlockJoy:
		p.TreatsUnlocked = true
	}
}

// CanTreatOrPlay reports why a treat or play (action) can't happen under
// the New rules ("" = it can): it unlocks at TreatPlayUnlockJoy and costs
// TreatPlayCost joy, never points or food. A treat also waits while the
// animal is very sick (play has its own check for that).
func CanTreatOrPlay(p *model.Pet, r model.PetNewRules, action string) string {
	if p.JoyPickPending {
		return p.Name + " has a free present waiting. Pick it first!"
	}
	if action == model.PetActionTreat && p.Health < VerySickBelow {
		return p.Name + " is too poorly for treats right now. Doing your chores will help them get better."
	}
	if p.Joy < r.TreatPlayUnlockJoy || p.Joy < r.TreatPlayCost {
		return p.Name + " needs more joy first. Good behaviour brings joy."
	}
	return ""
}
