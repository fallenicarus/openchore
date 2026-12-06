package api

import (
	"net/http"

	"github.com/liftedkilt/openchore/internal/store"
)

// WallPrefsHandler: who is listed on the wall, and whose own screen shows the
// word of the day and the joke or riddle.
type WallPrefsHandler struct {
	store *store.Store
}

func (h *WallPrefsHandler) List(w http.ResponseWriter, r *http.Request) {
	prefs, err := h.store.ListWallPrefs(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list the wall choices")
		return
	}
	writeJSON(w, http.StatusOK, prefs)
}

// Mine is the signed-in person's own choices.
func (h *WallPrefsHandler) Mine(w http.ResponseWriter, r *http.Request) {
	user := UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusBadRequest, "sign in as a person")
		return
	}
	p, err := h.store.GetWallPrefs(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read the wall choices")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *WallPrefsHandler) Set(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	var req struct {
		ShowOnWall *bool `json:"show_on_wall"`
		ShowExtras *bool `json:"show_extras"`
	}
	if err := decodeJSON(r, &req); err != nil || (req.ShowOnWall == nil && req.ShowExtras == nil) {
		writeError(w, http.StatusBadRequest, "give show_on_wall or show_extras as true or false")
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
	p, err := h.store.SetWallPrefs(r.Context(), id, req.ShowOnWall, req.ShowExtras)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save")
		return
	}
	writeJSON(w, http.StatusOK, p)
}
