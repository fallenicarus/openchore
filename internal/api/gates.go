package api

import (
	"context"
	"log"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/webhook"
)

// Points gates: Every day (core) points count once every Must do (required)
// chore of the day is signed off, Bonus points once every Must do and Every
// day chore is. Ticking a chore can open a gate, un-ticking one closes it.

// gateOpen reports whether a chore of this category earns its points for the
// person on that date.
func (h *ChoreHandler) gateOpen(ctx context.Context, category string, userID int64, date string) bool {
	if category != model.CategoryCore && category != model.CategoryBonus {
		return true
	}
	chores, err := h.store.GetScheduledChoresForUser(ctx, userID, []string{date}, time.Now())
	if err != nil {
		return false
	}
	for _, c := range chores {
		holds := c.Category == model.CategoryRequired ||
			(category == model.CategoryBonus && c.Category == model.CategoryCore)
		if holds && !c.IsSignedOff() {
			return false
		}
	}
	return true
}

// pointsDue is what an approved completion earns, and the penalty for doing
// it late. Used for a first tick, a re-tick, an approval and a gate that
// opens, so they can't disagree. Late means ticked after the due time,
// whenever a parent approves it. A no-penalty holiday drops the late rule.
func (h *ChoreHandler) pointsDue(ctx context.Context, schedule *model.ChoreSchedule, chore *model.Chore, cc *model.ChoreCompletion) (pts, penalty int) {
	late := cc.LateTick
	if late {
		waived, err := h.store.PenaltiesWaived(ctx, schedule.AssignedTo, cc.CompletionDate)
		if err != nil {
			log.Printf("error reading holidays for user %d: %v", schedule.AssignedTo, err)
		}
		late = !waived
	}
	if late {
		switch schedule.ExpiryPenalty {
		case model.ExpiryNoPoints:
			return 0, 0
		case model.ExpiryPenalty:
			return 0, schedule.ExpiryPenaltyValue
		}
	}
	if chore != nil && !h.gateOpen(ctx, chore.Category, cc.CompletedBy, cc.CompletionDate) {
		return 0, 0
	}
	pts, err := h.store.GetChorePointsForSchedule(ctx, schedule.ID)
	if err != nil {
		log.Printf("error fetching points for schedule %d: %v", schedule.ID, err)
	}
	return pts, 0
}

// settleRetick gives a completion that was just revived the points a first
// tick would: more if a gate has opened since, none if it has closed.
func (h *ChoreHandler) settleRetick(ctx context.Context, schedule *model.ChoreSchedule, chore *model.Chore, cc *model.ChoreCompletion) {
	if chore != nil && !h.gateOpen(ctx, chore.Category, cc.CompletedBy, cc.CompletionDate) {
		if err := h.store.TakeBackCompletionCredit(ctx, cc.ID, time.Time{}); err != nil {
			log.Printf("error taking back points for completion %d: %v", cc.ID, err)
			return
		}
	}
	pts, penalty := h.pointsDue(ctx, schedule, chore, cc)
	if err := h.store.TopUpCompletion(ctx, cc.ID, pts, penalty); err != nil {
		log.Printf("error crediting re-ticked completion %d: %v", cc.ID, err)
	}
}

// openGates credits approved Every day and Bonus chores that were held at 0
// points, after a chore they were waiting for was signed off. Only what is
// missing is credited, so repeated calls can't pay twice.
func (h *ChoreHandler) openGates(ctx context.Context, changed *model.Chore, userID int64, date string) {
	h.eachUnlocked(ctx, changed, userID, date, func(sc model.ScheduledChore, open bool) {
		if !open {
			return
		}
		cc, err := h.store.GetCompletion(ctx, *sc.CompletionID)
		if err != nil || cc == nil {
			log.Printf("error fetching completion %d: %v", *sc.CompletionID, err)
			return
		}
		schedule, err := h.store.GetSchedule(ctx, sc.ScheduleID)
		if err != nil || schedule == nil {
			log.Printf("error fetching schedule %d: %v", sc.ScheduleID, err)
			return
		}
		// On a first-come chore the others get a copy done by the finisher;
		// only the finisher is paid.
		if cc.CompletedBy != userID {
			return
		}
		pts, penalty := h.pointsDue(ctx, schedule, &model.Chore{Category: sc.Category}, cc)
		if err := h.store.TopUpCompletion(ctx, cc.ID, pts, penalty); err != nil {
			log.Printf("error crediting held points for completion %d: %v", cc.ID, err)
		}
	})
}

// closeGates takes back the Every day and Bonus points a chore had unlocked,
// after it was un-ticked. Ticking it again returns them (openGates). since is
// when the un-ticked chore was scheduled: points paid before it existed
// weren't unlocked by it, so they stay.
func (h *ChoreHandler) closeGates(ctx context.Context, unticked *model.Chore, since time.Time, userID int64, date string) {
	h.eachUnlocked(ctx, unticked, userID, date, func(sc model.ScheduledChore, open bool) {
		if open {
			return
		}
		cc, err := h.store.GetCompletion(ctx, *sc.CompletionID)
		if err != nil || cc == nil || cc.CompletedBy != userID {
			return
		}
		if err := h.store.TakeBackCompletionCredit(ctx, cc.ID, since); err != nil {
			log.Printf("error taking back points for completion %d: %v", cc.ID, err)
		}
	})
}

// eachUnlocked calls f for the person's approved chores that day whose
// points depend on the changed chore, with whether their gate is open now.
func (h *ChoreHandler) eachUnlocked(ctx context.Context, changed *model.Chore, userID int64, date string, f func(sc model.ScheduledChore, open bool)) {
	if changed == nil || !model.CountsTowardDay(changed.Category) {
		return
	}
	chores, err := h.store.GetScheduledChoresForUser(ctx, userID, []string{date}, time.Now())
	if err != nil {
		log.Printf("error fetching chores to settle for user %d date %s: %v", userID, date, err)
		return
	}
	for _, category := range []string{model.CategoryCore, model.CategoryBonus} {
		if category == model.CategoryCore && changed.Category != model.CategoryRequired {
			continue
		}
		open := h.gateOpen(ctx, category, userID, date)
		for _, sc := range chores {
			if sc.Category != category || sc.CompletionID == nil ||
				sc.CompletionStatus == nil || *sc.CompletionStatus != model.StatusApproved {
				continue
			}
			f(sc, open)
		}
	}
}

// refreshStreak recounts a person's streak up to today and pays the
// milestones it reached.
func (h *ChoreHandler) refreshStreak(ctx context.Context, userID int64) {
	webhook.RefreshStreak(ctx, h.store, h.dispatcher, userID, time.Now())
}

// refreshStreaks does so for everyone whose day a tick or a rejection can
// change: on a first-come chore, that is everyone it is offered to.
func (h *ChoreHandler) refreshStreaks(ctx context.Context, schedule *model.ChoreSchedule, completedBy int64) {
	people := peopleFor(schedule, completedBy)
	if schedule != nil && schedule.AssignmentType == model.AssignmentFCFS && schedule.FcfsGroupID != nil {
		group, err := h.store.FCFSGroupAssignees(ctx, *schedule.FcfsGroupID)
		if err != nil {
			log.Printf("error listing FCFS group %s: %v", *schedule.FcfsGroupID, err)
		}
		people = append(people, group...)
	}
	seen := map[int64]bool{}
	for _, uid := range people {
		if uid > 0 && !seen[uid] {
			seen[uid] = true
			h.refreshStreak(ctx, uid)
		}
	}
}

// peopleFor is whoever's day a completion can change: the person the chore
// is assigned to and, if different, the one who did it.
func peopleFor(schedule *model.ChoreSchedule, completedBy int64) []int64 {
	if schedule == nil || schedule.AssignedTo == completedBy {
		return []int64{completedBy}
	}
	return []int64{schedule.AssignedTo, completedBy}
}

// scheduledAt is when a schedule was created, or the zero time if that can't
// be read (then nothing counts as older than it).
func scheduledAt(schedule *model.ChoreSchedule) time.Time {
	for _, layout := range []string{time.RFC3339, time.DateTime} {
		if t, err := time.Parse(layout, schedule.CreatedAt); err == nil {
			return t
		}
	}
	return time.Time{}
}
