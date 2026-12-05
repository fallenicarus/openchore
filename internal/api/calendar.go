package api

import (
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/liftedkilt/openchore/internal/calendar"
	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

const (
	maxCalendarFeeds = 20
	maxCalendarLabel = 40
)

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type CalendarHandler struct {
	store    *store.Store
	calendar *calendar.Service
}

// Wall is this week's events for the wall display. Public, like the rest of
// what the wall reads: times, titles and colours only.
func (h *CalendarHandler) Wall(w http.ResponseWriter, r *http.Request) {
	view, err := h.calendar.View(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read the calendar")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// Mine is the calendar on the signed-in person's own screen, if it's switched
// on for them: parents see every feed, others their own and the family's.
func (h *CalendarHandler) Mine(w http.ResponseWriter, r *http.Request) {
	user := UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusBadRequest, "sign in as a person to see their calendar")
		return
	}
	visible, err := h.store.CalendarVisible(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read the calendar")
		return
	}
	if !visible {
		writeJSON(w, http.StatusOK, model.CalendarView{Events: []model.CalendarEvent{}})
		return
	}
	var include func(*int64) bool
	if user.Role != "admin" {
		include = func(owner *int64) bool { return owner == nil || *owner == user.ID }
	}
	view, err := h.calendar.View(r.Context(), include)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read the calendar")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *CalendarHandler) List(w http.ResponseWriter, r *http.Request) {
	feeds, err := h.store.ListCalendarFeeds(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list calendars")
		return
	}
	writeJSON(w, http.StatusOK, feeds)
}

type calendarFeedRequest struct {
	Label *string `json:"label"`
	Color *string `json:"color"`
	// UserID: 0 means the family. Omitted keeps it.
	UserID  *int64  `json:"user_id"`
	URL     *string `json:"url"`
	Enabled *bool   `json:"enabled"`
}

// apply validates the sent fields onto f. It reports whether the address
// changed.
func (h *CalendarHandler) apply(w http.ResponseWriter, r *http.Request, f *model.CalendarFeed) (newURL, ok bool) {
	var req calendarFeedRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false, false
	}
	if req.Label != nil {
		f.Label = strings.TrimSpace(*req.Label)
	}
	if req.Color != nil {
		f.Color = *req.Color
	}
	if req.Enabled != nil {
		f.Enabled = *req.Enabled
	}
	if req.UserID != nil {
		f.UserID = nil
		if *req.UserID != 0 {
			u, err := h.store.GetUser(r.Context(), *req.UserID)
			if err != nil || u == nil {
				writeError(w, http.StatusBadRequest, "no such person")
				return false, false
			}
			f.UserID = req.UserID
		}
	}
	if req.URL != nil && strings.TrimSpace(*req.URL) != "" {
		address, err := calendar.CleanURL(*req.URL)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return false, false
		}
		newURL = address != f.URL
		f.URL = address
	}
	switch {
	case f.Label == "" || utf8.RuneCountInString(f.Label) > maxCalendarLabel:
		writeError(w, http.StatusBadRequest, "give the calendar a name of up to 40 characters")
	case !hexColor.MatchString(f.Color):
		writeError(w, http.StatusBadRequest, "color must look like #1a2b3c")
	case f.URL == "":
		writeError(w, http.StatusBadRequest, "the calendar address is required")
	default:
		return newURL, true
	}
	return false, false
}

func (h *CalendarHandler) Create(w http.ResponseWriter, r *http.Request) {
	feeds, err := h.store.ListCalendarFeeds(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list calendars")
		return
	}
	if len(feeds) >= maxCalendarFeeds {
		writeError(w, http.StatusBadRequest, "that's as many calendars as can be added")
		return
	}
	f := &model.CalendarFeed{Color: "#8fc3f5", Enabled: true}
	if _, ok := h.apply(w, r, f); !ok {
		return
	}
	if err := h.store.CreateCalendarFeed(r.Context(), f); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to add the calendar")
		return
	}
	h.calendar.Kick()
	writeJSON(w, http.StatusCreated, f)
}

// find loads the feed named in the path, answering for it when it can't.
func (h *CalendarHandler) find(w http.ResponseWriter, r *http.Request) *model.CalendarFeed {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid calendar id")
		return nil
	}
	f, err := h.store.GetCalendarFeed(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get the calendar")
		return nil
	}
	if f == nil {
		writeError(w, http.StatusNotFound, "no such calendar")
	}
	return f
}

func (h *CalendarHandler) Update(w http.ResponseWriter, r *http.Request) {
	f := h.find(w, r)
	if f == nil {
		return
	}
	newURL, ok := h.apply(w, r, f)
	if !ok {
		return
	}
	if err := h.store.UpdateCalendarFeed(r.Context(), f, newURL); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save the calendar")
		return
	}
	if newURL {
		f.LastOKAt, f.LastError = nil, ""
	}
	h.calendar.Kick()
	writeJSON(w, http.StatusOK, f)
}

func (h *CalendarHandler) Delete(w http.ResponseWriter, r *http.Request) {
	f := h.find(w, r)
	if f == nil {
		return
	}
	if err := h.store.DeleteCalendarFeed(r.Context(), f.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to remove the calendar")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Refresh reads every feed now and returns them with the outcome, or as they
// stand if reading takes long.
func (h *CalendarHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	h.calendar.RefreshWithin(20 * time.Second)
	h.List(w, r)
}

func (h *CalendarHandler) Viewers(w http.ResponseWriter, r *http.Request) {
	viewers, err := h.store.ListCalendarViewers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list who sees the calendar")
		return
	}
	writeJSON(w, http.StatusOK, viewers)
}

func (h *CalendarHandler) SetViewer(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	var req struct {
		Visible *bool `json:"visible"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Visible == nil {
		writeError(w, http.StatusBadRequest, "visible must be true or false")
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
	if err := h.store.SetCalendarVisible(r.Context(), id, *req.Visible); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save")
		return
	}
	writeJSON(w, http.StatusOK, model.CalendarViewer{UserID: id, Visible: *req.Visible})
}
