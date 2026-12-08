package api

import (
	"net/http"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

const maxGoalPoints = 1000

// BehaviourGoalHandler: each person's daily behaviour target and bonus, what
// the wall shows for them, and a kid's own behaviour day.
type BehaviourGoalHandler struct {
	store *store.Store
	// now is the clock; tests may replace it.
	now func() time.Time
}

func NewBehaviourGoalHandler(s *store.Store) *BehaviourGoalHandler {
	return &BehaviourGoalHandler{store: s, now: time.Now}
}

// List is everyone's goal (parents).
func (h *BehaviourGoalHandler) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.store.ListBehaviourGoals(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list the behaviour targets")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// Set changes the fields that are given and leaves the rest (parents).
func (h *BehaviourGoalHandler) Set(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	var req struct {
		Target        *int    `json:"target"`
		Bonus         *int    `json:"bonus"`
		IncludeChores *bool   `json:"include_chores"`
		WallMode      *string `json:"wall_mode"`
	}
	if err := decodeJSON(r, &req); err != nil ||
		(req.Target == nil && req.Bonus == nil && req.IncludeChores == nil && req.WallMode == nil) {
		writeError(w, http.StatusBadRequest, "give target, bonus, include_chores or wall_mode")
		return
	}
	for _, v := range []*int{req.Target, req.Bonus} {
		if v != nil && (*v < 0 || *v > maxGoalPoints) {
			writeError(w, http.StatusBadRequest, "target and bonus must be between 0 and 1000")
			return
		}
	}
	if m := req.WallMode; m != nil && *m != model.WallBadgeNet && *m != model.WallBadgePositive && *m != model.WallBadgeHidden {
		writeError(w, http.StatusBadRequest, "wall_mode must be net, positive or hidden")
		return
	}
	u, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return
	}
	if u == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	g, err := h.store.SetBehaviourGoal(r.Context(), id, store.BehaviourGoalChange{
		Target: req.Target, Bonus: req.Bonus, IncludeChores: req.IncludeChores, WallMode: req.WallMode,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save")
		return
	}
	g.UserID = id
	// A target that is already met by today's points pays now.
	h.award(r, id)
	writeJSON(w, http.StatusOK, g)
}

// Today is the signed-in person's own behaviour day (when behaviours are
// switched on for them).
func (h *BehaviourGoalHandler) Today(w http.ResponseWriter, r *http.Request) {
	u := behaviourViewer(w, r)
	if u == nil {
		return
	}
	day, err := h.store.BehaviourDay(r.Context(), u.ID, h.now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read today's behaviours")
		return
	}
	writeJSON(w, http.StatusOK, day)
}

// BonusStatus tells a parent whether a person's bonus for today was paid and
// they are now under target (parents), so they can keep or take it back.
func (h *BehaviourGoalHandler) BonusStatus(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	st, err := h.store.BonusStatusFor(r.Context(), id, h.now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read the bonus")
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// award pays the bonus if the person has reached today's target.
func (h *BehaviourGoalHandler) award(r *http.Request, userID int64) {
	AwardBonus(r.Context(), h.store, userID, h.now())
}
