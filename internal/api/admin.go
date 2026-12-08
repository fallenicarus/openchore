package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/liftedkilt/openchore/internal/config"
	"github.com/liftedkilt/openchore/internal/friends"
	"github.com/liftedkilt/openchore/internal/store"
	"github.com/liftedkilt/openchore/internal/webhook"
)

// writableSettings is the allowlist of setting keys that can be written via
// the admin API.  Keys not in this set are rejected with 400.
var writableSettings = map[string]bool{
	"ai_photo_review":            true,
	"ai_auto_approve":            true,
	"ai_auto_approve_threshold":  true,
	"ai_weekly_summary":          true,
	"tts_voice":                  true,
	"base_url":                   true,
	"discord_webhook_url":        true,
	settingTodayLayoutMode:       true,
	settingBehavioursOnToday:     true,
	settingWallStyle:             true,
	settingWallSource:            true,
	settingWallSummary:           true,
	settingWallCoach:             true,
	settingWallWord:              true,
	settingWallTitles:            true,
	settingWallTime:              true,
	settingWallFun:               true,
	settingWallReveal:            true,
	settingWallRevealTime:        true,
	settingSleepOn:               true,
	settingSleepStart:            true,
	settingSleepWake:             true,
	settingSleepWeekendStart:     true,
	settingSleepWeekendWake:      true,
	settingSleepDim:              true,
	settingSleepDimStart:         true,
	settingPhotoInterval:         true,
	settingPhotoPan:              true,
	settingPhotoMorning:          true,
	settingPhotoDay:              true,
	settingPhotoEvening:          true,
	settingPhotoNight:            true,
	settingUnsplashKey:           true,
	settingUnsplashQ + "morning": true,
	settingUnsplashQ + "day":     true,
	settingUnsplashQ + "evening": true,
	settingUnsplashQ + "night":   true,
	settingFolderOn:              true,
}

// Display settings (Manage -> Settings), readable by anyone signed in.
const (
	// settingTodayLayoutMode: "parent" (default) - each person's Today
	// layout is set by a parent; "toggle" - a list/grid switch on the
	// Today screen (remembered per device), with Big buttons still set by
	// a parent.
	settingTodayLayoutMode = "today_layout_mode"
	// settingBehavioursOnToday: "false" hides the behaviours panel from a
	// signed-in parent's Today screen (they stay on Manage -> Points).
	// Anything else, including unset, shows it.
	settingBehavioursOnToday = "behaviours_on_today"
)

// DisplaySettings returns the family-wide choices that shape the person
// screens. Nothing in it is secret.
func (h *AdminHandler) DisplaySettings(w http.ResponseWriter, r *http.Request) {
	mode, _ := h.store.GetSetting(r.Context(), settingTodayLayoutMode)
	if mode != "toggle" {
		mode = "parent"
	}
	onToday, _ := h.store.GetSetting(r.Context(), settingBehavioursOnToday)
	writeJSON(w, http.StatusOK, map[string]any{
		"today_layout_mode":   mode,
		"behaviours_on_today": onToday != "false",
	})
}

type AdminHandler struct {
	store      *store.Store
	dispatcher *webhook.Dispatcher
	// wallChanged, when set, is told which wall setting was saved.
	wallChanged func(key string)
}

func NewAdminHandler(s *store.Store, dispatcher *webhook.Dispatcher) *AdminHandler {
	return &AdminHandler{store: s, dispatcher: dispatcher}
}

// secretSettings are never readable through the settings API.
var secretSettings = map[string]bool{
	legacyPasscodeSetting: true,
	sessionSecretSetting:  true,
	settingAIAPIKey:       true,
	settingTTSAPIKey:      true,
	friends.SettingHubKey: true,
	settingUnsplashKey:    true,
}

func (h *AdminHandler) GetSetting(w http.ResponseWriter, r *http.Request) {
	key := urlParam(r, "key")
	if key == "" {
		writeError(w, http.StatusBadRequest, "key required")
		return
	}
	if secretSettings[key] {
		writeError(w, http.StatusForbidden, "setting is not readable")
		return
	}
	val, err := h.store.GetSetting(r.Context(), key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get setting")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": key, "value": val})
}

func (h *AdminHandler) SetSetting(w http.ResponseWriter, r *http.Request) {
	key := urlParam(r, "key")
	if key == "" {
		writeError(w, http.StatusBadRequest, "key required")
		return
	}
	if !writableSettings[key] {
		writeError(w, http.StatusBadRequest, "unknown setting key")
		return
	}
	var req struct {
		Value string `json:"value"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	switch key {
	case settingTodayLayoutMode:
		if req.Value != "parent" && req.Value != "toggle" {
			writeError(w, http.StatusBadRequest, "today_layout_mode must be parent or toggle")
			return
		}
	case settingBehavioursOnToday:
		if req.Value != "true" && req.Value != "false" {
			writeError(w, http.StatusBadRequest, "behaviours_on_today must be true or false")
			return
		}
	case settingWallStyle:
		if req.Value != wallStyleClassic && req.Value != wallStyleWallpaper {
			writeError(w, http.StatusBadRequest, "wall_style must be classic or wallpaper")
			return
		}
	case settingSleepOn, settingSleepDim:
		if req.Value != "true" && req.Value != "false" {
			writeError(w, http.StatusBadRequest, key+" must be true or false")
			return
		}
	case settingSleepStart, settingSleepWake, settingSleepWeekendStart, settingSleepWeekendWake, settingSleepDimStart:
		if !validHHMM(req.Value) {
			writeError(w, http.StatusBadRequest, key+" must be a time like 22:00")
			return
		}
	case settingPhotoPan, settingFolderOn:
		if req.Value != "true" && req.Value != "false" {
			writeError(w, http.StatusBadRequest, key+" must be true or false")
			return
		}
	case settingPhotoInterval:
		if n, err := strconv.Atoi(req.Value); err != nil || n < 1 || n > photoIntervalMax {
			writeError(w, http.StatusBadRequest, key+" must be a number of minutes from 1 to 120")
			return
		}
	case settingPhotoMorning, settingPhotoDay, settingPhotoEvening, settingPhotoNight:
		if !validHHMM(req.Value) {
			writeError(w, http.StatusBadRequest, key+" must be a time like 05:00")
			return
		}
	case settingUnsplashKey:
		if !validUnsplashKey(req.Value) {
			writeError(w, http.StatusBadRequest, "the Unsplash key has letters, digits, - and _ only")
			return
		}
	case settingWallSource:
		if req.Value != wallSourceBundled && req.Value != wallSourceBing {
			writeError(w, http.StatusBadRequest, "wall_source must be bundled or bing")
			return
		}
	}
	if isUnsplashQueryKey(key) && !validUnsplashQuery(req.Value) {
		writeError(w, http.StatusBadRequest, "search words can be up to 120 characters")
		return
	}
	if err := h.store.SetSetting(r.Context(), key, req.Value); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update setting")
		return
	}
	if h.wallChanged != nil {
		h.wallChanged(key)
	}
	echo := req.Value
	if secretSettings[key] {
		echo = "" // a saved secret is never sent back, not even to the person who set it
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": key, "value": echo})
}

func (h *AdminHandler) ExportConfig(w http.ResponseWriter, r *http.Request) {
	allSections := []string{"users", "chores", "rewards", "streak_rewards", "settings"}
	sections := allSections
	if q := r.URL.Query().Get("sections"); q != "" {
		sections = strings.Split(q, ",")
	}

	cfg, err := config.Export(r.Context(), h.store, sections)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export config")
		return
	}

	data, err := config.Marshal(cfg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to marshal config")
		return
	}

	w.Header().Set("Content-Type", "application/x-yaml")
	w.Header().Set("Content-Disposition", `attachment; filename="config.yaml"`)
	w.Write(data)
}
