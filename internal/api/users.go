package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
	"github.com/liftedkilt/openchore/internal/webhook"
)

type UserHandler struct {
	store      *store.Store
	dispatcher *webhook.Dispatcher
	pins       *pinGuard
	photoMu    sync.Mutex // serializes profile photo changes
}

func NewUserHandler(s *store.Store, dispatcher *webhook.Dispatcher, pins *pinGuard) *UserHandler {
	return &UserHandler{store: s, dispatcher: dispatcher, pins: pins}
}

func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) {
	users, err := h.store.ListUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list users")
		return
	}
	if users == nil {
		users = []model.User{}
	}
	writeJSON(w, http.StatusOK, users)
}

func (h *UserHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	user, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return
	}
	if user == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

type createUserRequest struct {
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
	Role      string `json:"role"`
	Age       *int   `json:"age"`
	Theme     string `json:"theme"`
	Color     string `json:"color"`
	// TodayLayout is list, grid or big (see model.TodayLayout*); empty keeps
	// the current one (list for a new profile).
	TodayLayout string `json:"today_layout"`
	// BehavioursVisible: omitted keeps the current value (off for a new profile).
	BehavioursVisible *bool `json:"behaviours_visible"`
	// Pin sets an initial profile PIN on create. Required for admin profiles,
	// which must always have a PIN or a linked account.
	Pin string `json:"pin"`
	// PinPictures: Pin is four pictures (create only; later changes go through
	// PUT /users/{id}/pin).
	PinPictures bool `json:"pin_pictures"`
	// PinFor is what a kid's PIN is asked for (model.PinFor*); omitted keeps
	// the current choice (rewards for a new profile).
	PinFor *[]string `json:"pin_for"`
}

func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if req.Role == "" {
		req.Role = model.RoleChild
	}
	if req.Role != model.RoleAdmin && req.Role != model.RoleChild {
		writeError(w, http.StatusBadRequest, "role must be admin or child")
		return
	}
	if req.Pin != "" {
		if msg := validateNewPin(req.Pin, req.PinPictures); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
	}
	var pinFor model.PinActions
	if req.PinFor != nil {
		var msg string
		if pinFor, msg = cleanPinFor(*req.PinFor); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
	}
	if msg := validateThemeAndColor(req.Theme, req.Color); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if req.TodayLayout != "" && !model.ValidTodayLayout(req.TodayLayout) {
		writeError(w, http.StatusBadRequest, "today_layout must be list, grid or big")
		return
	}
	if req.Role == model.RoleAdmin && req.Pin == "" {
		writeError(w, http.StatusBadRequest, "admin profiles need a pin")
		return
	}

	if isUploadURL(req.AvatarURL) {
		writeError(w, http.StatusBadRequest, "add the photo after creating the profile")
		return
	}

	user := &model.User{
		Name:        req.Name,
		AvatarURL:   req.AvatarURL,
		Role:        req.Role,
		Age:         req.Age,
		Theme:       req.Theme,
		Color:       req.Color, // empty: the store assigns the next free colour
		TodayLayout: req.TodayLayout,

		BehavioursVisible: req.BehavioursVisible != nil && *req.BehavioursVisible,
		PinFor:            pinFor,
	}
	if req.Pin != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(req.Pin), bcrypt.DefaultCost)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to hash pin")
			return
		}
		user.PinHash = string(hash)
		user.PinLength = len(req.Pin)
		user.PinPictures = req.PinPictures
	}
	if err := h.store.CreateUser(r.Context(), user); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create user")
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (h *UserHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	existing, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return
	}
	if existing == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}

	var req createUserRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if msg := validateThemeAndColor(req.Theme, req.Color); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if req.TodayLayout != "" && !model.ValidTodayLayout(req.TodayLayout) {
		writeError(w, http.StatusBadRequest, "today_layout must be list, grid or big")
		return
	}
	var pinFor model.PinActions
	if req.PinFor != nil {
		var msg string
		if pinFor, msg = cleanPinFor(*req.PinFor); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
	}
	// A photo can only be shown by the person it was set for.
	if isUploadURL(req.AvatarURL) && req.AvatarURL != existing.PhotoURL && req.AvatarURL != existing.AvatarURL {
		writeError(w, http.StatusBadRequest, "that photo doesn't belong to this profile")
		return
	}
	if req.Name != "" {
		existing.Name = req.Name
	}
	if req.AvatarURL != "" {
		existing.AvatarURL = req.AvatarURL
	}
	roleChanged := false
	if req.Role != "" && req.Role != existing.Role {
		if req.Role != model.RoleAdmin && req.Role != model.RoleChild {
			writeError(w, http.StatusBadRequest, "role must be admin or child")
			return
		}
		if req.Role == model.RoleAdmin && !existing.HasPin && len(existing.AuthProviders) == 0 {
			writeError(w, http.StatusBadRequest, "set a pin on this profile before making it an admin")
			return
		}
		if existing.Role == model.RoleAdmin {
			last, err := h.isLastAdmin(r, existing.ID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to list users")
				return
			}
			if last {
				writeError(w, http.StatusConflict, "cannot remove the last admin")
				return
			}
		}
		existing.Role = req.Role
		roleChanged = true
	}
	if req.Age != nil {
		existing.Age = req.Age
	}
	if req.Theme != "" {
		existing.Theme = req.Theme
	}
	if req.Color != "" {
		existing.Color = req.Color
	}
	if req.TodayLayout != "" {
		existing.TodayLayout = req.TodayLayout
	}

	if err := h.store.UpdateUser(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update user")
		return
	}
	if req.AvatarURL != "" {
		if err := h.store.SetUserAvatar(r.Context(), id, req.AvatarURL); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to update avatar")
			return
		}
	}
	if req.BehavioursVisible != nil {
		if err := h.store.SetBehavioursVisible(r.Context(), existing.ID, *req.BehavioursVisible); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to update user")
			return
		}
		existing.BehavioursVisible = *req.BehavioursVisible
	}
	if req.PinFor != nil {
		if err := h.store.SetUserPinFor(r.Context(), existing.ID, pinFor); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to update user")
			return
		}
		existing.PinFor = pinFor
	}
	if roleChanged {
		// Sessions carry no role, but revoke them anyway so a demoted admin's
		// open admin screens stop working immediately and the change is
		// clearly effective.
		if err := h.store.BumpSessionVersion(r.Context(), existing.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to revoke sessions")
			return
		}
	}
	writeJSON(w, http.StatusOK, existing)
}

func (h *UserHandler) UpdateTheme(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	// Users can only update their own theme
	caller := UserFromContext(r.Context())
	if caller.ID != id {
		writeError(w, http.StatusForbidden, "can only update your own theme")
		return
	}

	var req struct {
		Theme string `json:"theme"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if !model.ValidTheme(req.Theme) {
		writeError(w, http.StatusBadRequest, "invalid theme")
		return
	}

	existing, err := h.store.GetUser(r.Context(), id)
	if err != nil || existing == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	existing.Theme = req.Theme
	if err := h.store.UpdateUser(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update theme")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (h *UserHandler) UpdateAvatar(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	caller := UserFromContext(r.Context())
	if caller.ID != id {
		writeError(w, http.StatusForbidden, "can only update your own avatar")
		return
	}

	var req struct {
		AvatarURL string `json:"avatar_url"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AvatarURL == "" {
		writeError(w, http.StatusBadRequest, "avatar_url is required")
		return
	}

	existing, err := h.store.GetUser(r.Context(), id)
	if err != nil || existing == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	// People pick a generated style or the photo a parent set for them. Their
	// own pictures and files come from a parent (SetPhoto).
	allowed := strings.HasPrefix(req.AvatarURL, generatedAvatarPrefix) ||
		req.AvatarURL == existing.AvatarURL ||
		(existing.PhotoURL != "" && req.AvatarURL == existing.PhotoURL)
	if !allowed {
		writeError(w, http.StatusForbidden, "only a parent can add a photo")
		return
	}
	existing.AvatarURL = req.AvatarURL
	if err := h.store.SetUserAvatar(r.Context(), id, req.AvatarURL); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update avatar")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (h *UserHandler) UpdateLineColor(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	caller := UserFromContext(r.Context())
	if caller.ID != id {
		writeError(w, http.StatusForbidden, "can only update your own line color")
		return
	}

	var req struct {
		LineColor string `json:"line_color"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.LineColor == "" {
		writeError(w, http.StatusBadRequest, "line_color is required")
		return
	}

	existing, err := h.store.GetUser(r.Context(), id)
	if err != nil || existing == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	existing.LineColor = req.LineColor
	if err := h.store.UpdateUser(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update line color")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

// UpdateColor sets the caller's own person colour (a key from
// model.PersonColors). Admins change other people's colour via Update.
func (h *UserHandler) UpdateColor(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	caller := UserFromContext(r.Context())
	if caller.ID != id {
		writeError(w, http.StatusForbidden, "can only update your own color")
		return
	}

	var req struct {
		Color string `json:"color"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !model.ValidPersonColor(req.Color) {
		writeError(w, http.StatusBadRequest, "invalid color")
		return
	}

	existing, err := h.store.GetUser(r.Context(), id)
	if err != nil || existing == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	existing.Color = req.Color
	if err := h.store.UpdateUser(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update color")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

// validateThemeAndColor checks optional theme/color fields on create and
// update requests. Empty values are allowed (they mean "leave as is" or
// "assign a default"). It returns an error message, or "" when valid.
func validateThemeAndColor(theme, color string) string {
	if theme != "" && !model.ValidTheme(theme) {
		return "invalid theme"
	}
	if color != "" && !model.ValidPersonColor(color) {
		return "invalid color"
	}
	return ""
}

func (h *UserHandler) Pause(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	existing, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return
	}
	if existing == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	existing.Paused = true
	if err := h.store.UpdateUser(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to pause user")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (h *UserHandler) Unpause(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	existing, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return
	}
	if existing == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	existing.Paused = false
	if err := h.store.UpdateUser(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to unpause user")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (h *UserHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	// Prevent deleting the last admin
	user, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return
	}
	if user == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if user.Role == model.RoleAdmin {
		last, err := h.isLastAdmin(r, user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list users")
			return
		}
		if last {
			writeError(w, http.StatusConflict, "cannot delete the last admin user")
			return
		}
	}
	// Deleting yourself would sign you out mid-click and take your history
	// with you; another parent can do it if it's really meant.
	if caller := UserFromContext(r.Context()); caller != nil && caller.ID == user.ID {
		writeError(w, http.StatusConflict, "you can't delete your own profile while signed in to it")
		return
	}

	// Not while their photo is being changed, or the new file would be left.
	h.photoMu.Lock()
	defer h.photoMu.Unlock()
	if latest, err := h.store.GetUser(r.Context(), id); err == nil && latest != nil {
		user = latest
	}

	// Their farm animal goes with them (the rows cascade); so should its pictures.
	pet, _ := h.store.GetPetForUser(r.Context(), id)
	// Chores and rewards they set up are handed to the parent deleting them.
	heir, err := recordedBy(r.Context(), h.store, UserFromContext(r.Context()))
	if err == nil && heir == id {
		// An API token acts as the first parent, who may be this one.
		heir, err = h.otherAdmin(r.Context(), id)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	if err := h.store.DeleteUser(r.Context(), id, heir); err != nil {
		log.Printf("deleting user %d: %v", id, err)
		writeError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	removePetFiles(pet)
	removePhotoFile(user.PhotoURL)
	w.WriteHeader(http.StatusNoContent)
}

// --- Profile PIN ---

// pinFormatValid checks that a PIN is 4-8 numeric digits.
func pinFormatValid(pin string) bool {
	if len(pin) < 4 || len(pin) > 8 {
		return false
	}
	for _, c := range pin {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

type setPinRequest struct {
	CurrentPin string `json:"current_pin"`
	NewPin     string `json:"new_pin"`
	// Pictures: NewPin is four pictures, each standing for a digit 1-9.
	Pictures bool `json:"pictures"`
}

// SetPin sets or updates a user's profile PIN. A user changing their own PIN
// (whether admin or child) must supply the current PIN if one is already set.
// Admins can reset another user's PIN without supplying the current value
// (used for forgotten-PIN recovery from the admin dashboard).
func (h *UserHandler) SetPin(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	caller := UserFromContext(r.Context())
	if caller == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	isAdmin := caller.Role == model.RoleAdmin
	targetIsSelf := caller.ID == id
	if !isAdmin && !targetIsSelf {
		writeError(w, http.StatusForbidden, "can only change your own pin")
		return
	}
	// Only an admin acting on a *different* user may bypass the current-PIN
	// check. An admin changing their own PIN must still prove they know it.
	adminOverride := isAdmin && !targetIsSelf

	var req setPinRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if msg := validateNewPin(req.NewPin, req.Pictures); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	ip := clientIP(r)
	targetUser, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return
	}
	if targetUser == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	targetName := targetUser.Name

	existingHash, err := h.store.GetUserPinHash(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check pin")
		return
	}
	if existingHash != "" && !adminOverride {
		// Caller is changing their own PIN — must supply the current value.
		if h.pins.lockedOut(w, targetUser) {
			return
		}
		if err := bcrypt.CompareHashAndPassword([]byte(existingHash), []byte(req.CurrentPin)); err != nil {
			h.pins.limiter.fail(id)
			log.Printf("auth: failed pin change attempt for user %d (%s) by user %d (%s) from %s", id, targetName, caller.ID, caller.Name, ip)
			if h.dispatcher != nil {
				h.dispatcher.Fire(webhook.EventProfilePinFailed, map[string]any{
					"user_id":    id,
					"user_name":  targetName,
					"actor_id":   caller.ID,
					"actor_name": caller.Name,
					"ip_address": ip,
				})
			}
			writeError(w, http.StatusUnauthorized, "incorrect current pin")
			return
		}
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPin), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash pin")
		return
	}
	if err := h.store.SetUserPinAs(r.Context(), id, string(newHash), len(req.NewPin), req.Pictures); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save pin")
		return
	}
	h.pins.limiter.succeed(id) // a new PIN starts with a clean slate

	log.Printf("auth: user %d (%s) pin set by user %d (%s) from %s (admin_override=%v)", id, targetName, caller.ID, caller.Name, ip, adminOverride)
	if h.dispatcher != nil {
		h.dispatcher.Fire(webhook.EventProfilePinChanged, map[string]any{
			"user_id":        id,
			"user_name":      targetName,
			"actor_id":       caller.ID,
			"actor_name":     caller.Name,
			"admin_override": adminOverride,
			"is_new":         existingHash == "",
			"ip_address":     ip,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"has_pin": true, "pin_length": len(req.NewPin), "pin_pictures": req.Pictures})
}

type clearPinRequest struct {
	CurrentPin string `json:"current_pin"`
}

// ClearPin removes the PIN from a user's profile. A user clearing their own
// PIN (whether admin or child) must supply the current value. Admins clearing
// another user's PIN can do so without it (used to reset a forgotten kid PIN
// from the admin dashboard).
func (h *UserHandler) ClearPin(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	caller := UserFromContext(r.Context())
	if caller == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	isAdmin := caller.Role == model.RoleAdmin
	targetIsSelf := caller.ID == id
	if !isAdmin && !targetIsSelf {
		writeError(w, http.StatusForbidden, "can only change your own pin")
		return
	}
	adminOverride := isAdmin && !targetIsSelf

	ip := clientIP(r)
	targetUser, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return
	}
	if targetUser == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	targetName := targetUser.Name

	existingHash, err := h.store.GetUserPinHash(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check pin")
		return
	}
	if existingHash == "" {
		// Already clear — idempotent success.
		writeJSON(w, http.StatusOK, map[string]bool{"has_pin": false})
		return
	}

	if !adminOverride {
		var req clearPinRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if h.pins.lockedOut(w, targetUser) {
			return
		}
		if err := bcrypt.CompareHashAndPassword([]byte(existingHash), []byte(req.CurrentPin)); err != nil {
			h.pins.limiter.fail(id)
			log.Printf("auth: failed pin clear attempt for user %d (%s) by user %d (%s) from %s", id, targetName, caller.ID, caller.Name, ip)
			if h.dispatcher != nil {
				h.dispatcher.Fire(webhook.EventProfilePinFailed, map[string]any{
					"user_id":    id,
					"user_name":  targetName,
					"actor_id":   caller.ID,
					"actor_name": caller.Name,
					"ip_address": ip,
				})
			}
			writeError(w, http.StatusUnauthorized, "incorrect current pin")
			return
		}
	}

	if targetUser.Role == model.RoleAdmin && len(targetUser.AuthProviders) == 0 {
		writeError(w, http.StatusConflict, "admin profiles need a pin or linked account; link an account before removing the pin")
		return
	}

	if err := h.store.SetUserPin(r.Context(), id, "", 0); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to clear pin")
		return
	}
	h.pins.limiter.succeed(id)

	log.Printf("auth: user %d (%s) pin cleared by user %d (%s) from %s (admin_override=%v)", id, targetName, caller.ID, caller.Name, ip, adminOverride)
	if h.dispatcher != nil {
		h.dispatcher.Fire(webhook.EventProfilePinCleared, map[string]any{
			"user_id":        id,
			"user_name":      targetName,
			"actor_id":       caller.ID,
			"actor_name":     caller.Name,
			"admin_override": adminOverride,
			"ip_address":     ip,
		})
	}

	writeJSON(w, http.StatusOK, map[string]bool{"has_pin": false})
}

func (h *UserHandler) GetChores(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	view := r.URL.Query().Get("view")
	dateStr := r.URL.Query().Get("date")
	if dateStr == "" {
		dateStr = time.Now().Format(model.DateFormat)
	}

	date, err := time.Parse(model.DateFormat, dateStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid date format, use YYYY-MM-DD")
		return
	}

	var dates []string
	switch view {
	case "weekly":
		dates = weekDates(date)
	default: // daily
		dates = []string{dateStr}
	}

	chores, err := h.store.GetScheduledChoresForUser(r.Context(), id, dates, time.Now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get chores")
		return
	}
	if chores == nil {
		chores = []model.ScheduledChore{}
	}
	writeJSON(w, http.StatusOK, chores)
}

// isLastAdmin reports whether userID is the only admin profile.
func (h *UserHandler) isLastAdmin(r *http.Request, userID int64) (bool, error) {
	users, err := h.store.ListUsers(r.Context())
	if err != nil {
		return false, err
	}
	for _, u := range users {
		if u.Role == model.RoleAdmin && u.ID != userID {
			return false, nil
		}
	}
	return true, nil
}

// otherAdmin returns the first parent other than userID.
func (h *UserHandler) otherAdmin(ctx context.Context, userID int64) (int64, error) {
	users, err := h.store.ListUsers(ctx)
	if err != nil {
		return 0, err
	}
	for _, u := range users {
		if u.Role == model.RoleAdmin && u.ID != userID {
			return u.ID, nil
		}
	}
	return 0, errors.New("no other parent profile")
}

// weekDates returns the Monday-to-Sunday dates of the week containing date.
func weekDates(date time.Time) []string {
	offset := int(date.Weekday() - time.Monday)
	if offset < 0 {
		offset += 7
	}
	monday := date.AddDate(0, 0, -offset)
	dates := make([]string, 7)
	for i := range dates {
		dates[i] = monday.AddDate(0, 0, i).Format(model.DateFormat)
	}
	return dates
}
