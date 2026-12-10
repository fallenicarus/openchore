package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

// A person with BehavioursVisible sees the behaviour list and asks a parent
// for one (/me/...); a parent approves or declines (/behaviour-requests/...).

// behaviourViewer returns the signed-in profile if it may see behaviours, or
// writes an error.
func behaviourViewer(w http.ResponseWriter, r *http.Request) *model.User {
	u := UserFromContext(r.Context())
	if u == nil || u.ID == 0 || !u.BehavioursVisible {
		writeError(w, http.StatusForbidden, "behaviours aren't turned on for this profile")
		return nil
	}
	return u
}

// ListMine is the behaviour list as a person with the switch on sees it.
func (h *BehaviourHandler) ListMine(w http.ResponseWriter, r *http.Request) {
	if behaviourViewer(w, r) == nil {
		return
	}
	h.List(w, r)
}

func (h *BehaviourHandler) ListMyRequests(w http.ResponseWriter, r *http.Request) {
	u := behaviourViewer(w, r)
	if u == nil {
		return
	}
	list, err := h.store.ListUserBehaviourRequests(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list requests")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *BehaviourHandler) CreateMyRequest(w http.ResponseWriter, r *http.Request) {
	u := behaviourViewer(w, r)
	if u == nil {
		return
	}
	var req struct {
		BehaviourID int64 `json:"behaviour_id"`
		// Points, if sent, is the value the person was shown.
		Points *int `json:"points"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	b, err := h.store.GetBehaviour(r.Context(), req.BehaviourID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get behaviour")
		return
	}
	if b == nil {
		writeError(w, http.StatusNotFound, "behaviour not found")
		return
	}
	if b.ParentOnly {
		writeError(w, http.StatusForbidden, "only a grown-up can give that one")
		return
	}
	if req.Points != nil && *req.Points != b.Points {
		writeError(w, http.StatusConflict, "the points for that behaviour just changed, check and ask again")
		return
	}
	id, err := h.store.CreateBehaviourRequest(r.Context(), u.ID, b)
	if errors.Is(err, store.ErrTooManyRequests) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create request")
		return
	}
	h.writeRequest(w, r, id, http.StatusCreated)
}

func (h *BehaviourHandler) CancelMyRequest(w http.ResponseWriter, r *http.Request) {
	u := behaviourViewer(w, r)
	if u == nil {
		return
	}
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	err = h.store.CancelBehaviourRequest(r.Context(), u.ID, id)
	if errors.Is(err, store.ErrRequestNotPending) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to cancel request")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *BehaviourHandler) ListPendingRequests(w http.ResponseWriter, r *http.Request) {
	list, err := h.store.ListPendingBehaviourRequests(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list requests")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *BehaviourHandler) ApproveRequest(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, true)
}

func (h *BehaviourHandler) DeclineRequest(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, false)
}

func (h *BehaviourHandler) decide(w http.ResponseWriter, r *http.Request, approve bool) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	// The note is optional, and so is the body.
	if err := decodeJSON(r, &req); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	note := strings.TrimSpace(req.Note)
	if len([]rune(note)) > 200 {
		writeError(w, http.StatusBadRequest, "note must be 200 characters or fewer")
		return
	}
	var decidedBy int64
	if u := UserFromContext(r.Context()); u != nil {
		decidedBy = u.ID
	}
	err = h.store.DecideBehaviourRequest(r.Context(), id, decidedBy, approve, note)
	if errors.Is(err, store.ErrRequestNotPending) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to decide request")
		return
	}
	if approve {
		if got, err := h.store.GetBehaviourRequest(r.Context(), id); err == nil && got != nil {
			AwardBonus(r.Context(), h.store, got.UserID, time.Now())
		}
	}
	h.writeRequest(w, r, id, http.StatusOK)
}

func (h *BehaviourHandler) writeRequest(w http.ResponseWriter, r *http.Request, id int64, status int) {
	got, err := h.store.GetBehaviourRequest(r.Context(), id)
	if err != nil || got == nil {
		writeError(w, http.StatusInternalServerError, "failed to load request")
		return
	}
	writeJSON(w, status, got)
}
