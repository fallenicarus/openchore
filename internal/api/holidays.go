package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

const (
	maxHolidayDays = 366
	maxHolidayName = 60
)

type holidayRequest struct {
	Name         *string  `json:"name"`
	StartDate    *string  `json:"start_date"`
	EndDate      *string  `json:"end_date"`
	UseDay       *string  `json:"use_day"`
	NoPenalties  *bool    `json:"no_penalties"`
	Everyone     *bool    `json:"everyone"`
	UserIDs      *[]int64 `json:"user_ids"`
	SkipChoreIDs *[]int64 `json:"skip_chore_ids"`
}

// apply puts the given fields over h and returns what is wrong, if anything.
func (req holidayRequest) apply(h *model.Holiday, today string) string {
	begun := h.ID != 0 && h.StartDate < today
	if req.Name != nil {
		h.Name = strings.TrimSpace(*req.Name)
	}
	if h.Name == "" {
		h.Name = "Holiday"
	}
	if len([]rune(h.Name)) > maxHolidayName {
		return "the name is too long"
	}
	if req.StartDate != nil {
		if begun && *req.StartDate != h.StartDate {
			return "this holiday has already started, so its first day can't change"
		}
		h.StartDate = *req.StartDate
	}
	if req.EndDate != nil {
		h.EndDate = *req.EndDate
	}
	start, err1 := time.Parse(model.DateFormat, h.StartDate)
	end, err2 := time.Parse(model.DateFormat, h.EndDate)
	switch {
	case err1 != nil || err2 != nil:
		return "start_date and end_date must be YYYY-MM-DD"
	case !begun && h.StartDate < today:
		return "a holiday can't start in the past"
	case end.Before(start):
		return "the last day is before the first day"
	case h.EndDate < today:
		return "the last day has passed; end the holiday instead"
	case end.Sub(start) >= maxHolidayDays*24*time.Hour:
		return "a holiday can be at most a year long"
	}
	if req.UseDay != nil {
		h.UseDay = *req.UseDay
	}
	if h.UseDay != model.HolidaySaturday && h.UseDay != model.HolidaySunday {
		return "use_day must be saturday or sunday"
	}
	if req.NoPenalties != nil {
		h.NoPenalties = *req.NoPenalties
	}
	if req.UserIDs != nil {
		h.UserIDs = *req.UserIDs
		h.Everyone = false
	}
	if req.Everyone != nil {
		h.Everyone = *req.Everyone
	}
	if h.Everyone {
		h.UserIDs = []int64{}
	} else if len(h.UserIDs) == 0 {
		return "choose at least one person"
	}
	if req.SkipChoreIDs != nil {
		h.SkipChoreIDs = *req.SkipChoreIDs
	}
	return ""
}

func (h *ChoreHandler) ListHolidays(w http.ResponseWriter, r *http.Request) {
	hs, err := h.store.ListHolidays(r.Context(), time.Now().Format(model.DateFormat))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list holidays")
		return
	}
	writeJSON(w, http.StatusOK, hs)
}

func (h *ChoreHandler) CreateHoliday(w http.ResponseWriter, r *http.Request) {
	h.saveHoliday(w, r, &model.Holiday{UseDay: model.HolidaySaturday, NoPenalties: true, Everyone: true}, http.StatusCreated)
}

func (h *ChoreHandler) UpdateHoliday(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid holiday id")
		return
	}
	hol, err := h.store.GetHoliday(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get holiday")
		return
	}
	if hol == nil {
		writeError(w, http.StatusNotFound, "holiday not found")
		return
	}
	if hol.EndDate < time.Now().Format(model.DateFormat) {
		writeError(w, http.StatusConflict, store.ErrHolidayOver.Error())
		return
	}
	h.saveHoliday(w, r, hol, http.StatusOK)
}

func (h *ChoreHandler) saveHoliday(w http.ResponseWriter, r *http.Request, hol *model.Holiday, okStatus int) {
	ctx := r.Context()
	today := time.Now().Format(model.DateFormat)
	var req holidayRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if msg := req.apply(hol, today); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	users, err := h.store.ListUsers(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list users")
		return
	}
	for _, id := range hol.UserIDs {
		if !slices.ContainsFunc(users, func(u model.User) bool { return u.ID == id }) {
			writeError(w, http.StatusBadRequest, "user_ids names someone who doesn't exist")
			return
		}
	}
	if err := h.store.SaveHoliday(ctx, hol, today); err != nil {
		writeHolidayError(w, err)
		return
	}
	h.settleHolidayChange(ctx, users, today)
	saved, err := h.store.GetHoliday(ctx, hol.ID)
	if err != nil || saved == nil {
		writeError(w, http.StatusInternalServerError, "failed to get holiday")
		return
	}
	writeJSON(w, okStatus, saved)
}

func (h *ChoreHandler) EndHoliday(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid holiday id")
		return
	}
	today := time.Now().Format(model.DateFormat)
	if err := h.store.EndHoliday(r.Context(), id, today); err != nil {
		writeHolidayError(w, err)
		return
	}
	users, err := h.store.ListUsers(r.Context())
	if err != nil {
		log.Printf("error listing users after a holiday ended: %v", err)
	}
	h.settleHolidayChange(r.Context(), users, today)
	w.WriteHeader(http.StatusNoContent)
}

func writeHolidayError(w http.ResponseWriter, err error) {
	var overlap *store.HolidayOverlapError
	switch {
	case errors.As(err, &overlap), errors.Is(err, store.ErrHolidayOver):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, store.ErrHolidayNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		log.Printf("saving holiday: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to save the holiday")
	}
}

// settleHolidayChange follows a change to which chores today has: points that
// were held for a Must do that is no longer due are paid, and streaks
// recounted. Points already paid are never taken back here.
func (h *ChoreHandler) settleHolidayChange(ctx context.Context, users []model.User, today string) {
	for _, u := range users {
		h.openGates(ctx, &model.Chore{Category: model.CategoryRequired}, u.ID, today)
		h.refreshStreak(ctx, u.ID)
	}
}
