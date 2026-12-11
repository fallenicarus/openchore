package webhook

import (
	"context"
	"log"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/pet"
)

// catchUpNew applies each finished day under the New rules (docs/pets.md):
// food drops and an empty bowl costs health, joy follows the day's
// behaviour net, missed chores cost nothing, and nothing dies (no burial
// path runs). Health and food from chores were already given as they were
// ticked (store.ApplyPetGrant). The result is written as changes on top of
// the stored animal, so a grant made meanwhile isn't overwritten.
func (pc *PetChecker) catchUpNew(ctx context.Context, p *model.Pet, yesterday string, now time.Time, r model.PetNewRules) error {
	start, end, ok, err := checkWindow(p, yesterday, now)
	if err != nil || !ok {
		return err
	}
	user, err := pc.store.GetUser(ctx, p.UserID)
	if err != nil || user == nil {
		return err
	}
	prev := p.LastDayChecked
	h0, f0, j0, pending0 := p.Health, p.Fullness, p.Joy, p.JoyPickPending
	// Starting from "not raised", TreatsUnlocked ends up true only if joy
	// crossed up to the unlock line (and stayed) during these nights.
	p.TreatsUnlocked = false
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		date := d.Format(model.DateFormat)
		night := pet.NewNight{Paused: user.Paused}
		if !user.Paused {
			// Any moment inside that family day finds its behaviour log.
			noon := time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, now.Location())
			day, err := pc.store.BehaviourDay(ctx, p.UserID, noon)
			if err != nil {
				return err
			}
			night.Behaviour = pet.Behaviour{Logged: len(day.Log) > 0, Net: day.Net}
		}
		pet.ApplyNewNight(p, r, night)
		p.LastDayChecked = date
	}
	reached := p.JoyPickPending && !pending0
	_, err = pc.store.SavePetNewDay(ctx, p.ID, prev, p.LastDayChecked, p.Health-h0, p.Fullness-f0, p.Joy-j0, reached,
		p.TreatsUnlocked, r.TreatPlayUnlockJoy)
	return err
}

// expireJoyItems puts back every free joy item whose time ran out, each
// exactly once (MarkPetJoyItemReverted: the first caller wins). It runs
// whichever ruleset is in force, since the items were given with an end.
// A look bought or changed since the pick is left alone.
func (pc *PetChecker) expireJoyItems(ctx context.Context, now time.Time) {
	due, err := pc.store.ListDuePetJoyItems(ctx, now)
	if err != nil {
		log.Printf("pets: listing expired joy items: %v", err)
		return
	}
	for _, it := range due {
		won, err := pc.store.MarkPetJoyItemReverted(ctx, it.ID, now)
		if err != nil || !won {
			if err != nil {
				log.Printf("pets: joy item %d: %v", it.ID, err)
			}
			continue
		}
		if err := pc.revertJoyItem(ctx, it); err != nil {
			log.Printf("pets: putting back joy item %d: %v", it.ID, err)
		}
	}
}

func (pc *PetChecker) revertJoyItem(ctx context.Context, it model.PetJoyItem) error {
	switch it.Kind {
	case model.PetJoyKindAccessory:
		return pc.store.RemovePetJoyAccessory(ctx, it.PetID, it.Item, it.Replaced.Accessory)
	case model.PetJoyKindCoat:
		_, err := pc.store.RestorePetLookIf(ctx, it.PetID, it.Replaced.Species, it.Replaced.Color, it.Replaced.Species, it.Item)
		return err
	case model.PetJoyKindAnimal:
		_, err := pc.store.RestorePetLookIf(ctx, it.PetID, it.Replaced.Species, it.Replaced.Color, it.Item, "")
		return err
	case model.PetJoyKindCharacter, model.PetJoyKindPicture:
		sprite, character := it.Item, ""
		if it.Kind == model.PetJoyKindCharacter {
			sprite, character = "", it.Item
		}
		old, restored, err := pc.store.RestorePetSpriteIf(ctx, it.PetID, sprite, character, it.Replaced)
		if err != nil {
			return err
		}
		if restored {
			pc.removeImageIfUnused(ctx, it.PetID, old)
		} else {
			// Something else is shown now, so the kept picture won't come back.
			pc.removeImageIfUnused(ctx, it.PetID, it.Replaced.Sprite)
		}
	}
	return nil
}

// removeImageIfUnused deletes a picture unless the animal still shows it or
// a free item that hasn't gone back yet would restore it.
func (pc *PetChecker) removeImageIfUnused(ctx context.Context, petID int64, id string) {
	if id == "" || pc.RemoveImage == nil {
		return
	}
	if used, err := pc.store.PetImageInUse(ctx, petID, id); err != nil || used {
		return
	}
	pc.RemoveImage(id)
}
