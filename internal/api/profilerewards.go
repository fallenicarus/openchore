package api

import (
	"context"
	"net/http"

	"github.com/liftedkilt/openchore/internal/model"
)

// The rewards on a kid's card on the profile screen (/login). Like their
// points there, they can be read without signing in.

// profileRewards lists what a kid's card shows, cheapest first: rewards they
// can get by themselves. Family goals, farm items and sold-out rewards are
// left out, and one they are saving for shows only once it is paid for.
func (h *RewardHandler) profileRewards(ctx context.Context, user *model.User) ([]model.ProfileReward, error) {
	out := []model.ProfileReward{}
	if user.Role != model.RoleChild || user.Paused {
		return out, nil
	}
	rewards, err := h.store.ListRewardsForUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	commitments, err := h.store.ListCommitmentsForUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	goals := map[int64]model.RewardCommitment{}
	for _, c := range commitments {
		if c.Status == model.CommitmentActive && c.SharedPoolID == nil {
			goals[c.RewardID] = c
		}
	}
	for _, rw := range rewards {
		if rw.PetAction != "" || rw.Shareable || (rw.Stock != nil && *rw.Stock <= 0) {
			continue
		}
		item := model.ProfileReward{ID: rw.ID, Name: rw.Name, Icon: rw.Icon, Cost: rw.EffectiveCost}
		if goal, ok := goals[rw.ID]; ok {
			if goal.AmountSaved < goal.TargetCost {
				continue
			}
			item.Cost, item.Saved = goal.TargetCost, true
		}
		out = append(out, item)
	}
	return out, nil
}

// profileUser loads the person a profile-screen request is about.
func (h *RewardHandler) profileUser(w http.ResponseWriter, r *http.Request) *model.User {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return nil
	}
	user, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load user")
		return nil
	}
	if user == nil {
		writeError(w, http.StatusNotFound, "user not found")
	}
	return user
}

// ListForProfile answers GET /users/{id}/rewards (public).
func (h *RewardHandler) ListForProfile(w http.ResponseWriter, r *http.Request) {
	user := h.profileUser(w, r)
	if user == nil {
		return
	}
	rewards, err := h.profileRewards(r.Context(), user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rewards")
		return
	}
	writeJSON(w, http.StatusOK, rewards)
}

// RedeemFromProfile gets a reward from the profile screen without starting a
// session, so whoever is signed in stays signed in. It asks for whatever
// signing in as that kid and then redeeming would: their PIN if it locks
// their profile or is set for rewards. With only a linked account they have
// to sign in first.
func (h *RewardHandler) RedeemFromProfile(w http.ResponseWriter, r *http.Request) {
	user := h.profileUser(w, r)
	if user == nil {
		return
	}
	rewardID, err := urlParamInt64(r, "rewardID")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid reward id")
		return
	}
	if user.Role != model.RoleChild {
		writeError(w, http.StatusForbidden, "sign in to get a reward")
		return
	}
	if len(user.AuthProviders) > 0 && (!user.HasPin || !h.oidc.pinSignInAllowed(r.Context(), user)) {
		writeAuthError(w, http.StatusForbidden, authCodeOIDCRequired,
			"this profile signs in with a linked account", map[string]any{"providers": user.AuthProviders})
		return
	}
	if (user.PinLocksProfile() || user.PinNeededFor(model.PinForRewards)) && !h.pins.verify(w, r, user) {
		return
	}
	// Only what the card shows: no farm items or family goals from here.
	rewards, err := h.profileRewards(r.Context(), user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rewards")
		return
	}
	for _, rw := range rewards {
		if rw.ID == rewardID {
			h.redeem(w, r, user, rewardID)
			return
		}
	}
	writeError(w, http.StatusUnprocessableEntity, "that reward isn't available right now")
}
