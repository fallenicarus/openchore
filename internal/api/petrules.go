package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/pet"
	"github.com/liftedkilt/openchore/internal/sprite"
	"github.com/liftedkilt/openchore/internal/sprite/characters"
	"github.com/liftedkilt/openchore/internal/store"
)

// The New farm pet ruleset's API side (docs/pets.md): health and food from
// each ticked chore, the free joy pick, and treats/play paid with joy.

// RemovePetImage deletes a stored pet picture by id (the nightly check uses
// it for expired free pictures).
func RemovePetImage(id string) {
	if validPetImageID(id) {
		removePetImage(id)
	}
}

// grantPetForCompletion gives the completer's animal this chore's share of
// today's health and food under the New rules. Only a completion for today
// (the family day) that is done, waiting for a grown-up or excused counts
// (an excused chore counts as done for the animal); a late tick for an
// earlier day gives nothing, and so does a chore that doesn't count toward
// the day or a first-come chore a sibling took. One grant per completion
// (store.ApplyPetGrant), so a repeat is a no-op. Errors are logged: the pet
// never blocks a chore.
func grantPetForCompletion(ctx context.Context, s *store.Store, c *model.ChoreCompletion) {
	if c == nil || (c.Status != model.StatusApproved && c.Status != model.StatusPending && c.Status != model.StatusExcused) {
		return
	}
	if !petsEnabled(ctx, s) {
		return
	}
	rules := pet.Rules(ctx, s)
	if !rules.IsNew() {
		return
	}
	now := time.Now()
	if _, _, today := store.FamilyDay(now); c.CompletionDate != today {
		return
	}
	p, err := s.GetPetForUser(ctx, c.CompletedBy)
	if err != nil || p == nil {
		return
	}
	chores, err := s.GetScheduledChoresForUser(ctx, c.CompletedBy, []string{c.CompletionDate}, now)
	if err != nil {
		log.Printf("pets: grant for completion %d: %v", c.ID, err)
		return
	}
	var g pet.Granted
	if g.Health, g.Food, g.Schedules, err = s.PetGrantedOn(ctx, c.CompletedBy, c.CompletionDate); err != nil {
		log.Printf("pets: grant for completion %d: %v", c.ID, err)
		return
	}
	share, ok := pet.CompletionShare(chores, c.ChoreScheduleID, rules.NewRules, p.Health, g)
	if !ok {
		return
	}
	if _, _, err := s.ApplyPetGrant(ctx, c.ID, c.CompletedBy, share.Health, share.Food, share.BaseHealth, share.BaseFood); err != nil {
		log.Printf("pets: grant for completion %d: %v", c.ID, err)
	}
}

// revertPetGrants takes back exactly what each completion gave its animal
// (un-tick, rejection, undo). It runs whatever the ruleset is now, so a
// grant made under New is still reversed after switching back to Classic.
func revertPetGrants(ctx context.Context, s *store.Store, completionIDs ...int64) {
	for _, id := range completionIDs {
		if id == 0 {
			continue
		}
		if _, err := s.RevertPetGrant(ctx, id); err != nil {
			log.Printf("pets: reverting grant for completion %d: %v", id, err)
		}
	}
}

// newRulesRefusal refuses pet care the New rules don't allow ("" = allowed
// or Classic). Feeding, gifts and playdates are off; a treat or play
// unlocks at enough joy and costs joy; a treat waits while the animal is
// very sick (playing still needs the animal out of hiding and not very
// sick, which checkPetReward checks after).
func (h *PetHandler) newRulesRefusal(ctx context.Context, p *model.Pet, action string) (string, bool) {
	rules := pet.Rules(ctx, h.store)
	if !rules.IsNew() {
		return "", false
	}
	switch action {
	case model.PetActionFeed:
		return "Food comes from doing chores now, so " + p.Name + " can't be fed with points.", true
	case model.PetActionGift, model.PetActionPlaydate:
		return "Gifts and playdates aren't part of the new farm rules.", true
	case model.PetActionTreat, model.PetActionPlay:
		return pet.CanTreatOrPlay(p, rules.NewRules, action), true
	}
	return "", true
}

// joyCare reports whether a pet-care reward is a treat or play paid with
// joy under the New rules (no points move).
func (h *PetHandler) joyCare(ctx context.Context, rw *model.Reward) bool {
	return rw != nil && (rw.PetAction == model.PetActionTreat || rw.PetAction == model.PetActionPlay) &&
		pet.Rules(ctx, h.store).IsNew()
}

// spendJoyCare does a treat or play under the New rules: it costs
// TreatPlayCost joy (never points or food) and only plays the animation.
// Call after checkPetReward, holding redeemMu.
func (h *PetHandler) spendJoyCare(w http.ResponseWriter, r *http.Request, u *model.User, rw *model.Reward) {
	ctx := r.Context()
	nr := pet.Rules(ctx, h.store).NewRules
	ok, err := h.store.SpendPetJoy(ctx, u.ID, nr.TreatPlayCost, nr.TreatPlayUnlockJoy)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to look after pet")
		return
	}
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "not enough joy yet")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"reward_id": rw.ID, "user_id": u.ID, "pet_action": rw.PetAction,
		"points_spent": 0, "joy_spent": nr.TreatPlayCost,
	})
}

// TreatsSeen takes down the signed-in person's "Treats unlocked!" notice
// (New rules): the kid's farm calls it once the notice has been shown.
func (h *PetHandler) TreatsSeen(w http.ResponseWriter, r *http.Request) {
	u := requirePerson(w, r)
	if u == nil {
		return
	}
	if _, err := h.store.ClearPetTreatsUnlocked(r.Context(), u.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update pet")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// joyPickRequest is the free item a kid picks when joy reached 100.
type joyPickRequest struct {
	Choice  string `json:"choice"`  // one of the parent's free_joy_items
	Item    string `json:"item"`    // accessory id (hats, glasses, ...) or character id
	Color   string `json:"color"`   // coat, or the new animal's coat
	Species string `json:"species"` // new animal
	Image   string `json:"image"`   // own picture, as a data: URL
}

// JoyPick gives the signed-in person's animal its free item (New rules):
// joy reached 100, the item must be one the parent allows, joy goes back to
// joy_reset_after_pick, and the item lasts joy_item_days (0 = forever),
// after which the nightly check puts back the look it replaced.
func (h *PetHandler) JoyPick(w http.ResponseWriter, r *http.Request) {
	u := requirePerson(w, r)
	if u == nil {
		return
	}
	if !h.pins.allow(w, r, u, model.PinForCare) {
		return
	}
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20) // room for a drawn picture
	var req joyPickRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !petsEnabled(ctx, h.store) {
		writeError(w, http.StatusForbidden, "pets are turned off")
		return
	}
	rules := pet.Rules(ctx, h.store)
	if !rules.IsNew() {
		writeError(w, http.StatusUnprocessableEntity, "free items come with the new farm rules")
		return
	}
	h.redeemMu.Lock()
	defer h.redeemMu.Unlock()
	p, err := h.store.GetPetForUser(ctx, u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load pet")
		return
	}
	if p == nil {
		writeError(w, http.StatusNotFound, "adopt a farm animal first")
		return
	}
	if !p.JoyPickPending {
		writeError(w, http.StatusUnprocessableEntity, p.Name+" doesn't have a free present waiting")
		return
	}
	if !slices.Contains(rules.NewRules.FreeJoyItems, req.Choice) {
		writeError(w, http.StatusUnprocessableEntity, "that isn't one of the free items")
		return
	}
	it, png, frames, msg, err := h.checkJoyPick(ctx, p, &req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check the pick")
		return
	}
	if msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	won, err := h.store.ClaimPetJoyPick(ctx, p.ID, rules.NewRules.JoyResetAfterPick)
	if err != nil || !won {
		writeError(w, http.StatusConflict, "that present was already picked")
		return
	}
	if days := rules.NewRules.JoyItemDays; days > 0 {
		t := h.now().AddDate(0, 0, days)
		it.ExpiresAt = &t
	}
	if err := h.giveJoyItem(ctx, p, it, req.Color, png, frames); err != nil {
		log.Printf("pets: joy pick for user %d: %v", u.ID, err)
		_ = h.store.UnclaimPetJoyPick(ctx, p.ID)
		writeError(w, http.StatusInternalServerError, "failed to give the present")
		return
	}
	p, _ = h.store.GetPetForUser(ctx, u.ID)
	if err := h.describe(ctx, p, u, 0); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to describe pet")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pet": p, "item": it})
}

// checkJoyPick turns a pick into the joy item to record (Kind and Item;
// Replaced is filled in by giveJoyItem), or a refusal for the kid.
func (h *PetHandler) checkJoyPick(ctx context.Context, p *model.Pet, req *joyPickRequest) (*model.PetJoyItem, []byte, int, string, error) {
	it := &model.PetJoyItem{PetID: p.ID}
	switch req.Choice {
	case model.PetJoyCoat:
		if !model.ValidPetColor(p.Species, req.Color) {
			return nil, nil, 0, "choose a coat colour", nil
		}
		if req.Color == petColor(p) {
			return nil, nil, 0, p.Name + " already has that coat", nil
		}
		it.Kind, it.Item = model.PetJoyKindCoat, req.Color
	case model.PetJoyAnimal:
		if !model.ValidPetSpecies(req.Species) {
			return nil, nil, 0, "choose an animal", nil
		}
		if req.Color == "" {
			req.Color = model.PetColors[req.Species][0]
		}
		if !model.ValidPetColor(req.Species, req.Color) {
			return nil, nil, 0, "choose a coat colour", nil
		}
		if req.Species == p.Species {
			return nil, nil, 0, p.Name + " already is that animal", nil
		}
		it.Kind, it.Item = model.PetJoyKindAnimal, req.Species
	case model.PetJoyCharacter:
		if model.PetCharacterName(req.Item) == "" || p.Character == req.Item && p.Sprite != "" {
			return nil, nil, 0, "choose a character " + p.Name + " isn't already", nil
		}
		raw, ok := characters.PNG(req.Item)
		if !ok {
			return nil, nil, 0, "that character isn't available", nil
		}
		png, frames, err := sprite.Decode(raw)
		if err != nil {
			return nil, nil, 0, "", err
		}
		it.Kind, it.Item = model.PetJoyKindCharacter, req.Item
		return it, png, frames, "", nil
	case model.PetJoyPicture:
		if req.Image == "" {
			return nil, nil, 0, "choose a picture", nil
		}
		png, frames, err := decodeSprite(req.Image)
		if err != nil {
			return nil, nil, 0, err.Error(), nil
		}
		if id := characters.Match(png); id != "" {
			return nil, nil, 0, "that picture is the " + model.PetCharacterName(id) + "; pick the character instead", nil
		}
		it.Kind = model.PetJoyKindPicture // Item is the saved picture's id
		return it, png, frames, "", nil
	default: // an accessory choice: hats, glasses, bandana, flower crown
		if !slices.Contains(model.PetJoyAccessories[req.Choice], req.Item) {
			return nil, nil, 0, "choose one of the free accessories", nil
		}
		owned, err := h.store.PetOwnsItem(ctx, p.UserID, req.Item)
		if err != nil {
			return nil, nil, 0, "", err
		}
		if owned {
			return nil, nil, 0, p.Name + " already has that", nil
		}
		it.Kind, it.Item = model.PetJoyKindAccessory, req.Item
	}
	return it, nil, 0, "", nil
}

// lookOf is the part of an animal's look a joy item can change.
func lookOf(p *model.Pet) model.PetLook {
	return model.PetLook{Species: p.Species, Color: p.Color, Accessory: p.Accessory,
		Sprite: p.Sprite, SpriteFrames: p.SpriteFrames, SpriteApproved: p.SpriteApproved, Character: p.Character}
}

// inherits reports whether a new joy item of kind next takes over an
// earlier one of kind prev that is still showing: it changes the same part
// of the look, so when it expires the animal should go back to what was
// there before both. A new animal covers an earlier coat or animal; a coat
// only an earlier coat (a coat on a free animal is undone on its own, and
// the animal's own expiry still puts the old animal back); a character or
// picture covers either.
func inherits(prev, next string) bool {
	switch next {
	case model.PetJoyKindCoat:
		return prev == model.PetJoyKindCoat
	case model.PetJoyKindAnimal:
		return prev == model.PetJoyKindCoat || prev == model.PetJoyKindAnimal
	case model.PetJoyKindCharacter, model.PetJoyKindPicture:
		return prev == model.PetJoyKindCharacter || prev == model.PetJoyKindPicture
	}
	return false
}

// inEffect reports whether an earlier joy item is what the animal shows now.
func inEffect(p *model.Pet, it model.PetJoyItem) bool {
	switch it.Kind {
	case model.PetJoyKindCoat:
		return p.Species == it.Replaced.Species && p.Color == it.Item
	case model.PetJoyKindAnimal:
		return p.Species == it.Item
	case model.PetJoyKindCharacter:
		return p.Sprite != "" && p.Character == it.Item
	case model.PetJoyKindPicture:
		return p.Sprite == it.Item
	}
	return false
}

// giveJoyItem (color: the new animal's coat) records the free item with the look it replaced and puts it
// on. A free item still showing from an earlier pick of the same kind of
// change is retired, and the new one inherits the look that one replaced,
// so when it expires the animal goes back to the look from before both.
// A replaced picture file is kept while it may be restored, i.e. until the
// item expires; a forever item never restores it, so it goes now.
func (h *PetHandler) giveJoyItem(ctx context.Context, p *model.Pet, it *model.PetJoyItem, color string, png []byte, frames int) error {
	it.Replaced = lookOf(p)
	active, err := h.store.ListPetJoyItems(ctx, p.ID)
	if err != nil {
		return err
	}
	for _, old := range active {
		if !inherits(old.Kind, it.Kind) || !inEffect(p, old) {
			continue
		}
		switch {
		case old.ExpiresAt != nil:
			// An expiring item is taken over: the new one goes back to
			// the look from before both.
			won, err := h.store.MarkPetJoyItemReverted(ctx, old.ID, h.now())
			if err != nil {
				return err
			}
			if !won {
				// The nightly check is putting it back right now.
				return errors.New("free item expiring meanwhile; try again")
			}
			it.Replaced = old.Replaced
		case it.ExpiresAt == nil:
			// A forever item replaced by another forever item is gone.
			if _, err := h.store.MarkPetJoyItemReverted(ctx, old.ID, h.now()); err != nil {
				return err
			}
		default:
			// A forever item covered by an expiring one comes back when
			// that one expires (it.Replaced is the current look), so it
			// stays on the books and its picture is kept.
		}
	}
	var cleanup []string // picture files that may no longer be needed
	switch it.Kind {
	case model.PetJoyKindAccessory:
		err = h.store.AddPetItem(ctx, p.UserID, it.Item)
	case model.PetJoyKindCoat:
		err = h.store.SetPetLook(ctx, p.UserID, p.Species, it.Item)
	case model.PetJoyKindAnimal:
		err = h.store.SetPetLook(ctx, p.UserID, it.Item, color)
	case model.PetJoyKindCharacter, model.PetJoyKindPicture:
		id, serr := savePetImage(png)
		if serr != nil {
			return serr
		}
		character := ""
		if it.Kind == model.PetJoyKindCharacter {
			character = it.Item
		} else {
			it.Item = id
		}
		old, serr := h.store.SetPetSprite(ctx, p.UserID, id, frames, character)
		if serr != nil {
			removePetImage(id)
			return serr
		}
		cleanup = append(cleanup, old, p.Sprite, it.Replaced.Sprite)
	}
	if err != nil {
		return err
	}
	if err := h.store.AddPetJoyItem(ctx, it); err != nil {
		return err
	}
	for _, id := range cleanup {
		if id == "" {
			continue
		}
		used, err := h.store.PetImageInUse(ctx, p.ID, id)
		if err == nil && !used {
			removePetImage(id)
		}
	}
	return nil
}
