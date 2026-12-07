package api

import (
	"context"
	"net/http"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
	"github.com/liftedkilt/openchore/internal/wallpaper"
)

const (
	// settingWallStyle: "wallpaper" shows the full-screen wallpaper wall;
	// anything else, including unset, the classic one.
	settingWallStyle = "wall_style"
	// settingWallSource: "bing" cycles Bing's recent daily pictures;
	// anything else, including unset, the bundled ones.
	settingWallSource = "wall_source"

	wallStyleClassic   = "classic"
	wallStyleWallpaper = "wallpaper"
	wallSourceBundled  = "bundled"
	wallSourceBing     = "bing"

	wallpaperDir = "data/wallpapers/bing"
)

// Wall sleep schedule (Manage -> Settings -> Wall sleep). Times are "HH:MM"
// on the wall device's own clock. A night belongs to the day it starts on:
// the weekend pair covers Friday and Saturday nights, so Saturday and Sunday
// mornings wake on the weekend time.
const (
	settingSleepOn           = "wall_sleep"               // "true" turns it on; default off
	settingSleepStart        = "wall_sleep_start"         // weekday bedtime, default 22:00
	settingSleepWake         = "wall_sleep_wake"          // weekday wake-up, default 06:00
	settingSleepWeekendStart = "wall_sleep_weekend_start" // Fri/Sat bedtime, default 23:00
	settingSleepWeekendWake  = "wall_sleep_weekend_wake"  // Sat/Sun wake-up, default 07:30
	settingSleepDim          = "wall_sleep_dim"           // "true" dims the evening; default on
	settingSleepDimStart     = "wall_sleep_dim_start"     // default 20:00
)

var sleepTimeSettings = map[string]string{
	settingSleepStart:        "22:00",
	settingSleepWake:         "06:00",
	settingSleepWeekendStart: "23:00",
	settingSleepWeekendWake:  "07:30",
	settingSleepDimStart:     "20:00",
}

func validHHMM(v string) bool {
	if len(v) != 5 || v[2] != ':' {
		return false
	}
	h, m := int(v[0]-'0')*10+int(v[1]-'0'), int(v[3]-'0')*10+int(v[4]-'0')
	for _, i := range []int{0, 1, 3, 4} {
		if v[i] < '0' || v[i] > '9' {
			return false
		}
	}
	return h < 24 && m < 60
}

func wallSleep(ctx context.Context, s *store.Store) model.WallSleep {
	get := func(key, def string) string {
		if v, _ := s.GetSetting(ctx, key); validHHMM(v) {
			return v
		}
		return def
	}
	on, _ := s.GetSetting(ctx, settingSleepOn)
	dim, _ := s.GetSetting(ctx, settingSleepDim)
	return model.WallSleep{
		Enabled:      on == "true",
		Start:        get(settingSleepStart, sleepTimeSettings[settingSleepStart]),
		Wake:         get(settingSleepWake, sleepTimeSettings[settingSleepWake]),
		WeekendStart: get(settingSleepWeekendStart, sleepTimeSettings[settingSleepWeekendStart]),
		WeekendWake:  get(settingSleepWeekendWake, sleepTimeSettings[settingSleepWeekendWake]),
		Dim:          dim != "false",
		DimStart:     get(settingSleepDimStart, sleepTimeSettings[settingSleepDimStart]),
	}
}

func wallChoice(ctx context.Context, s *store.Store) (style, source string) {
	style, source = wallStyleClassic, wallSourceBundled
	if v, _ := s.GetSetting(ctx, settingWallStyle); v == wallStyleWallpaper {
		style = v
	}
	if v, _ := s.GetSetting(ctx, settingWallSource); v == wallSourceBing {
		source = v
	}
	return style, source
}

// NewBingWallpapers builds the Bing source; it fetches only while the
// wallpaper wall is on with Bing chosen. Run its Start to refresh it.
func NewBingWallpapers(s *store.Store) *wallpaper.Bing {
	return wallpaper.NewBing(wallpaperDir, wallpaper.BingBaseURL, nil, func(ctx context.Context) bool {
		style, source := wallChoice(ctx, s)
		return style == wallStyleWallpaper && source == wallSourceBing
	})
}

type WallpaperHandler struct {
	store *store.Store
	bing  *wallpaper.Bing
}

// List tells the wall display which style to draw and which pictures to
// cycle. Public, like the rest of what the wall reads.
func (h *WallpaperHandler) List(w http.ResponseWriter, r *http.Request) {
	style, source := wallChoice(r.Context(), h.store)
	var pictures []model.Wallpaper
	if source == wallSourceBing {
		pictures = h.bing.List()
	}
	if len(pictures) == 0 {
		pictures = wallpaper.Bundled{}.List()
	}
	hidden, err := h.store.HiddenWallPeople(r.Context())
	if err != nil {
		// A failed read lists everyone rather than hiding the wall.
		hidden = []int64{}
	}
	// Only the number a parent allowed, per person; a failed read shows none.
	badges, err := h.store.BehaviourBadges(r.Context(), time.Now())
	if err != nil {
		badges = []model.BehaviourBadge{}
	}
	writeJSON(w, http.StatusOK, model.WallSettings{Style: style, Source: source, Wallpapers: pictures, HiddenPeople: hidden, Sleep: wallSleep(r.Context(), h.store), BehaviourBadges: badges})
}

// Picture serves a cached Bing picture by its ID.
func (h *WallpaperHandler) Picture(w http.ResponseWriter, r *http.Request) {
	path, ok := h.bing.Path(urlParam(r, "id"))
	if !ok {
		writeError(w, http.StatusNotFound, "no such wallpaper")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, path)
}
