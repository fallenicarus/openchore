package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"github.com/liftedkilt/openchore/internal/friends"
	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/pet"
	"github.com/liftedkilt/openchore/internal/store"
	"github.com/liftedkilt/openchore/internal/webhook"
)

const badStockMessage = "stock must be 0 or more, or null for unlimited"

type RewardHandler struct {
	store      *store.Store
	dispatcher *webhook.Dispatcher
	pets       *PetHandler
	pins       *pinGuard
	oidc       *OIDCService
}

func NewRewardHandler(s *store.Store, d *webhook.Dispatcher, pets *PetHandler, pins *pinGuard, oidc *OIDCService) *RewardHandler {
	return &RewardHandler{store: s, dispatcher: d, pets: pets, pins: pins, oidc: oidc}
}

// validatePetReward checks a reward's pet-care fields.
func validatePetReward(rw *model.Reward) string {
	if !model.ValidPetAction(rw.PetAction) {
		return "unknown pet_action"
	}
	if rw.PetAction == model.PetActionAccessory {
		if !model.ValidPetItem(rw.PetItem) {
			return "unknown pet_item"
		}
	} else if rw.PetAction == model.PetActionCharacter {
		if model.PetCharacterName(rw.PetItem) == "" {
			return "unknown character"
		}
	} else {
		rw.PetItem = ""
	}
	if rw.PetAction != "" && rw.Shareable {
		return "pet-care rewards can't be shared"
	}
	return ""
}

func (h *RewardHandler) List(w http.ResponseWriter, r *http.Request) {
	user := UserFromContext(r.Context())
	rewards, err := h.store.ListRewardsForUser(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rewards")
		return
	}
	// Pet-care rewards only show while farm pets are on.
	if !petsEnabled(r.Context(), h.store) {
		kept := rewards[:0]
		for _, rw := range rewards {
			if rw.PetAction == "" {
				kept = append(kept, rw)
			}
		}
		rewards = kept
	}
	// Gifts and playdates only show when there's a friend family's animal to send them to.
	if h.pets == nil || h.pets.Friends == nil || !h.pets.Friends.HasFriendAnimals(r.Context()) {
		kept := rewards[:0]
		for _, rw := range rewards {
			if rw.PetAction != model.PetActionGift && rw.PetAction != model.PetActionPlaydate {
				kept = append(kept, rw)
			}
		}
		rewards = kept
	}
	// New pet rules: food comes from chores and there are no gifts or
	// playdates, so those rewards are hidden.
	if pet.Rules(r.Context(), h.store).IsNew() {
		kept := rewards[:0]
		for _, rw := range rewards {
			if rw.PetAction != model.PetActionFeed && rw.PetAction != model.PetActionGift && rw.PetAction != model.PetActionPlaydate {
				kept = append(kept, rw)
			}
		}
		rewards = kept
	}
	if rewards == nil {
		rewards = []model.Reward{}
	}
	writeJSON(w, http.StatusOK, rewards)
}

func (h *RewardHandler) ListAll(w http.ResponseWriter, r *http.Request) {
	rewards, err := h.store.ListRewardsWithAssignments(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rewards")
		return
	}
	if rewards == nil {
		rewards = []model.Reward{}
	}
	writeJSON(w, http.StatusOK, rewards)
}

func (h *RewardHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Icon        string `json:"icon"`
		Cost        int    `json:"cost"`
		Stock       *int   `json:"stock"`
		Shareable   bool   `json:"shareable"`
		PetAction   string `json:"pet_action"`
		PetItem     string `json:"pet_item"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" || req.Cost <= 0 {
		writeError(w, http.StatusBadRequest, "name and positive cost required")
		return
	}
	if req.Stock != nil && *req.Stock < 0 {
		writeError(w, http.StatusBadRequest, badStockMessage)
		return
	}
	createdBy, err := recordedBy(r.Context(), h.store, UserFromContext(r.Context()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create reward")
		return
	}
	reward := &model.Reward{
		Name:        req.Name,
		Description: req.Description,
		Icon:        req.Icon,
		Cost:        req.Cost,
		Stock:       req.Stock,
		Active:      true,
		Shareable:   req.Shareable,
		PetAction:   req.PetAction,
		PetItem:     req.PetItem,
		CreatedBy:   createdBy,
	}
	if msg := validatePetReward(reward); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err := h.store.CreateReward(r.Context(), reward); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create reward")
		return
	}
	writeJSON(w, http.StatusCreated, reward)
}

func (h *RewardHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid reward id")
		return
	}
	existing, err := h.store.GetReward(r.Context(), id)
	if err != nil || existing == nil {
		writeError(w, http.StatusNotFound, "reward not found")
		return
	}
	var req struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Icon        *string `json:"icon"`
		Cost        *int    `json:"cost"`
		// Raw so null (unlimited again) differs from left out (kept).
		Stock     json.RawMessage `json:"stock"`
		Active    *bool           `json:"active"`
		Shareable *bool           `json:"shareable"`
		PetAction *string         `json:"pet_action"`
		PetItem   *string         `json:"pet_item"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name != nil {
		existing.Name = *req.Name
	}
	if req.Description != nil {
		existing.Description = *req.Description
	}
	if req.Icon != nil {
		existing.Icon = *req.Icon
	}
	if req.Cost != nil {
		if *req.Cost <= 0 {
			writeError(w, http.StatusBadRequest, "cost must be at least 1 point")
			return
		}
		existing.Cost = *req.Cost
	}
	if req.Stock != nil {
		var stock *int
		if err := json.Unmarshal(req.Stock, &stock); err != nil || (stock != nil && *stock < 0) {
			writeError(w, http.StatusBadRequest, badStockMessage)
			return
		}
		existing.Stock = stock
	}
	if req.Active != nil {
		existing.Active = *req.Active
	}
	if req.Shareable != nil {
		existing.Shareable = *req.Shareable
	}
	if req.PetAction != nil {
		existing.PetAction = *req.PetAction
	}
	if req.PetItem != nil {
		existing.PetItem = *req.PetItem
	}
	if msg := validatePetReward(existing); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err := h.store.UpdateReward(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update reward")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (h *RewardHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid reward id")
		return
	}
	if err := h.store.DeleteReward(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete reward")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *RewardHandler) SetAssignments(w http.ResponseWriter, r *http.Request) {
	rewardID, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid reward id")
		return
	}
	var req struct {
		Assignments []struct {
			UserID     int64 `json:"user_id"`
			CustomCost *int  `json:"custom_cost"`
		} `json:"assignments"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	assignments := make([]model.RewardAssignment, len(req.Assignments))
	for i, a := range req.Assignments {
		if a.CustomCost != nil && *a.CustomCost <= 0 {
			writeError(w, http.StatusBadRequest, "a custom price must be at least 1 point")
			return
		}
		assignments[i] = model.RewardAssignment{
			RewardID:   rewardID,
			UserID:     a.UserID,
			CustomCost: a.CustomCost,
		}
	}

	if err := h.store.SetRewardAssignments(r.Context(), rewardID, assignments); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update assignments")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *RewardHandler) Redeem(w http.ResponseWriter, r *http.Request) {
	rewardID, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid reward id")
		return
	}
	user := UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusForbidden, "sign in to a profile first")
		return
	}
	reward, err := h.store.GetReward(r.Context(), rewardID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load reward")
		return
	}
	if !h.pins.allow(w, r, user, pinActionFor(reward)) {
		return
	}
	h.redeem(w, r, user, rewardID)
}

// pinActionFor is what redeeming rw counts as for a kid's PIN: looking after
// their animal, or choosing a reward.
func pinActionFor(rw *model.Reward) string {
	if rw != nil {
		switch rw.PetAction {
		case model.PetActionFeed, model.PetActionTreat, model.PetActionPlay:
			return model.PinForCare
		}
	}
	return model.PinForRewards
}

// redeem gets a reward for user and answers the request. The caller has
// checked who is asking (pinGuard).
func (h *RewardHandler) redeem(w http.ResponseWriter, r *http.Request, user *model.User, rewardID int64) {
	// Pet care: refuse before any points move if it can't take effect
	// (no pet, hiding, too sick to play, accessory already owned).
	petReward, err := h.store.GetReward(r.Context(), rewardID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load reward")
		return
	}
	if petReward != nil && petReward.PetAction == "" {
		petReward = nil
	}
	// New animal / restyle carry the person's pick in the body.
	var choice *PetChoice
	if petReward != nil && (petReward.PetAction == model.PetActionNewAnimal || petReward.PetAction == model.PetActionRestyle || petReward.PetAction == model.PetActionDesign || petReward.PetAction == model.PetActionPicture ||
		petReward.PetAction == model.PetActionGift || petReward.PetAction == model.PetActionPlaydate) {
		r.Body = http.MaxBytesReader(w, r.Body, 5<<20) // room for a drawn picture
		var body struct {
			Pet *PetChoice `json:"pet"`
		}
		if err := decodeJSON(r, &body); err == nil {
			choice = body.Pet
		}
	}
	// A character needs no pick: the reward names it, and the server has the picture.
	if petReward != nil && petReward.PetAction == model.PetActionCharacter {
		choice = &PetChoice{}
	}
	if petReward != nil {
		// One pet-care redemption at a time, from the check until it has
		// taken effect: two quick taps on "Dragon" or the same hat would
		// otherwise both pass the "already has it" check and both be charged.
		h.pets.redeemMu.Lock()
		defer h.pets.redeemMu.Unlock()
		msg, err := h.pets.checkPetReward(r.Context(), user, petReward, choice)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to check pet")
			return
		}
		if msg != "" {
			writeError(w, http.StatusUnprocessableEntity, msg)
			return
		}
		// New rules: a treat or play costs joy, not points.
		if h.pets.joyCare(r.Context(), petReward) {
			h.pets.spendJoyCare(w, r, user, petReward)
			return
		}
	}
	// A drawn accessory or animal picture is saved first and removed again if paying fails.
	if choice != nil && choice.png != nil {
		id, err := savePetImage(choice.png)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save picture")
			return
		}
		choice.item = "img:" + choice.Slot + ":" + id
		if petReward.PetAction == model.PetActionPicture || petReward.PetAction == model.PetActionCharacter {
			choice.item = id
		}
		defer func() {
			if choice.item == "" {
				removePetImage(id)
			}
		}()
	}
	// A gift or playdate is recorded first, where today's limit is enforced,
	// and taken back if paying fails: never charged for and not sent.
	if choice != nil && choice.send != nil {
		msg, err := h.pets.Friends.ReserveSend(r.Context(), user.ID, choice.send)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to send")
			return
		}
		if msg != "" {
			writeError(w, http.StatusUnprocessableEntity, msg)
			return
		}
	}
	sendID := "" // a reserved gift or playdate is marked paid in the same transaction
	if choice != nil && choice.send != nil {
		sendID = choice.send.Send.ID
	}
	redemption, err := h.store.RedeemRewardFor(r.Context(), user.ID, rewardID, sendID)
	if err != nil {
		if choice != nil {
			choice.item = ""
			h.pets.Friends.CancelSend(r.Context(), choice.send)
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if choice != nil && choice.send != nil {
		h.pets.Friends.ConfirmSend(r.Context(), choice.send)
	}
	if petReward != nil {
		if err := h.pets.applyPetReward(r.Context(), user.ID, petReward, choice); err != nil {
			log.Printf("pets: redemption %d paid but effect failed: %v", redemption.ID, err)
		}
	}

	// Fire webhook
	reward, _ := h.store.GetReward(r.Context(), rewardID)
	rewardName := ""
	if reward != nil {
		rewardName = reward.Name
	}
	h.dispatcher.Fire(webhook.EventRewardRedeemed, map[string]any{
		"user_id":      user.ID,
		"user_name":    user.Name,
		"reward_id":    rewardID,
		"reward_name":  rewardName,
		"points_spent": redemption.PointsSpent,
	})

	writeJSON(w, http.StatusCreated, redemption)
}

func (h *RewardHandler) UndoRedemption(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "redemptionID")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid redemption id")
		return
	}
	var f *friends.Service
	if h.pets != nil {
		f = h.pets.Friends
	}
	if err := undoRedemption(r.Context(), h.store, f, id); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to undo redemption")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *RewardHandler) ListRedemptions(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	redemptions, err := h.store.ListRedemptionsForUser(r.Context(), id, 50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list redemptions")
		return
	}
	if redemptions == nil {
		redemptions = []store.RedemptionHistoryRow{}
	}
	writeJSON(w, http.StatusOK, redemptions)
}

// --- Commitments ---

// allowSaving checks user's PIN for putting points into a goal. A shared pot
// is spent by whoever in it redeems, with no further say from the others, so
// points going in there count as choosing a reward too.
func (h *RewardHandler) allowSaving(w http.ResponseWriter, r *http.Request, user *model.User, shared bool) bool {
	action := model.PinForGoals
	if shared && user.PinNeededFor(model.PinForRewards) {
		action = model.PinForRewards
	}
	return h.pins.allow(w, r, user, action)
}

func (h *RewardHandler) isSharedGoal(ctx context.Context, commitmentID int64) bool {
	c, err := h.store.GetCommitment(ctx, commitmentID)
	return err == nil && c != nil && c.SharedPoolID != nil
}

func (h *RewardHandler) ListCommitments(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	commitments, err := h.store.ListCommitmentsForUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list commitments")
		return
	}
	if commitments == nil {
		commitments = []model.RewardCommitment{}
	}
	writeJSON(w, http.StatusOK, commitments)
}

func (h *RewardHandler) Commit(w http.ResponseWriter, r *http.Request) {
	rewardID, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid reward id")
		return
	}
	var req struct {
		AutoContributePercent int `json:"auto_contribute_percent"`
	}
	if err := decodeJSON(r, &req); err != nil {
		// Body is optional; default to 0%.
		req.AutoContributePercent = 0
	}
	user := UserFromContext(r.Context())
	rw, _ := h.store.GetReward(r.Context(), rewardID)
	if !h.allowSaving(w, r, user, rw != nil && rw.Shareable && req.AutoContributePercent > 0) {
		return
	}
	if rw != nil && rw.PetAction != "" {
		writeError(w, http.StatusUnprocessableEntity, "pet-care rewards can't be saved for")
		return
	}
	c, err := h.store.CreateCommitment(r.Context(), user.ID, rewardID, req.AutoContributePercent)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (h *RewardHandler) Contribute(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid commitment id")
		return
	}
	var req struct {
		Amount int `json:"amount"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "amount must be positive")
		return
	}
	user := UserFromContext(r.Context())
	if !h.allowSaving(w, r, user, h.isSharedGoal(r.Context(), id)) {
		return
	}
	if err := h.store.ContributeToCommitment(r.Context(), user.ID, id, req.Amount); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	c, err := h.store.GetCommitment(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload commitment")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *RewardHandler) SetAutoContribute(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid commitment id")
		return
	}
	var req struct {
		Percent int `json:"percent"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	user := UserFromContext(r.Context())
	if !h.allowSaving(w, r, user, h.isSharedGoal(r.Context(), id)) {
		return
	}
	if err := h.store.SetCommitmentAutoContributePercent(r.Context(), user.ID, id, req.Percent); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	c, err := h.store.GetCommitment(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload commitment")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *RewardHandler) BreakCommitment(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid commitment id")
		return
	}
	user := UserFromContext(r.Context())
	if !h.pins.allow(w, r, user, model.PinForGoals) {
		return
	}
	if err := h.store.BreakCommitment(r.Context(), user.ID, id); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetSharedPool returns the up-to-date pool details: target, total saved,
// and per-contributor breakdown for the leaderboard. Used by kids' clients
// to refresh after a sibling adds points.
func (h *RewardHandler) GetSharedPool(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid pool id")
		return
	}
	pool, err := h.store.GetSharedPool(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load pool")
		return
	}
	if pool == nil {
		writeError(w, http.StatusNotFound, "pool not found")
		return
	}
	writeJSON(w, http.StatusOK, pool)
}

// undoRedemption refunds a redemption (store.UndoRedemption). A character
// it bought is taken back too, if the animal is still that character. A gift or
// playdate it paid for is taken back with it, and if one was queued the link
// is synced straight away: the hub already holds the snapshot it went out
// in, and until this family leaves a new one the other family could still
// pick it up. (If they sync in the moment before that, it has arrived.)
func undoRedemption(ctx context.Context, s *store.Store, f *friends.Service, id int64) error {
	linkID, err := s.FriendSendLink(ctx, id)
	if err != nil {
		return err
	}
	// Read before the refund, which deletes the redemption.
	charUser, character, err := s.RedemptionCharacter(ctx, id)
	if err != nil {
		return err
	}
	if err := s.UndoRedemption(ctx, id); err != nil {
		return err
	}
	// After the refund, so a refund that fails leaves the animal as it is.
	// Without this the kid would keep the character and get the points back.
	if character != "" {
		if old, err := s.UndoPetCharacter(ctx, charUser, character, id); err != nil {
			log.Printf("undo redemption %d: put back the drawn animal: %v", id, err)
		} else if old != "" {
			removePetImage(old)
		}
	}
	if linkID != 0 && f != nil {
		f.SyncSoon(ctx, linkID)
	}
	return nil
}
