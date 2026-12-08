package api

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"strings"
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
	unsplashDir  = "data/wallpapers/unsplash"
	folderCache  = "data/wallpapers/folder"
	// folderEnv names the folder the wall's own photos are read from; mount a
	// NAS folder there read-only.
	folderEnv     = "WALL_PHOTOS_DIR"
	folderDefault = "/photos"
)

// Wall photos (Manage -> Settings -> Wall photos): how the wallpaper wall
// rotates its pictures, drifts them slowly and follows the time of day. All
// are plain settings; the key is the only secret.
const (
	settingPhotoInterval = "wall_photos_interval" // minutes a picture stays, 1-120, default 10
	settingPhotoPan      = "wall_photos_pan"      // "false" stops the slow drift; default on
	settingPhotoMorning  = "wall_photos_morning"  // "HH:MM" each time of day starts
	settingPhotoDay      = "wall_photos_day"
	settingPhotoEvening  = "wall_photos_evening"
	settingPhotoNight    = "wall_photos_night"
	settingUnsplashKey   = "wall_unsplash_key" // write-only; never readable or exported
	settingUnsplashQ     = "wall_unsplash_"    // + set: Unsplash search words for that time of day
	settingFolderOn      = "wall_folder"       // "true" shows the mounted photo folder; default off

	photoIntervalDefault = 10
	photoIntervalMax     = 120
	maxUnsplashQuery     = 120
)

var photoHourDefaults = [4]string{"05:00", "10:00", "17:00", "21:00"}
var photoHourKeys = [4]string{settingPhotoMorning, settingPhotoDay, settingPhotoEvening, settingPhotoNight}

// unsplashQueryDefaults are the search words each time of day starts with.
var unsplashQueryDefaults = map[string]string{
	"morning": "sunrise landscape, misty nature",
	"day":     "bright nature landscape, mountains, ocean, city skyline",
	"evening": "sunset landscape, golden hour, dusk city",
	"night":   "night sky stars, city lights at night",
}

func validUnsplashKey(v string) bool {
	if len(v) > 100 {
		return false
	}
	for _, r := range v {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func validUnsplashQuery(v string) bool {
	if len(v) > maxUnsplashQuery {
		return false
	}
	for _, r := range v {
		if r < ' ' || r == 0x7f {
			return false
		}
	}
	return true
}

func isUnsplashQueryKey(key string) bool {
	set, ok := strings.CutPrefix(key, settingUnsplashQ)
	_, known := unsplashQueryDefaults[set]
	return ok && known
}

func minutesOf(hhmm string) int {
	h, _ := strconv.Atoi(hhmm[:2])
	m, _ := strconv.Atoi(hhmm[3:])
	return h*60 + m
}

// wallPhotos reads the rotation settings. Hours that are not in order
// (morning, day, evening, night) all fall back to the defaults.
func wallPhotos(ctx context.Context, s *store.Store) model.WallPhotos {
	interval := photoIntervalDefault
	if v, _ := s.GetSetting(ctx, settingPhotoInterval); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= photoIntervalMax {
			interval = n
		}
	}
	pan, _ := s.GetSetting(ctx, settingPhotoPan)
	var hours [4]string
	ordered := true
	for i, key := range photoHourKeys {
		hours[i] = photoHourDefaults[i]
		if v, _ := s.GetSetting(ctx, key); validHHMM(v) {
			hours[i] = v
		}
		if i > 0 && minutesOf(hours[i]) <= minutesOf(hours[i-1]) {
			ordered = false
		}
	}
	if !ordered {
		hours = photoHourDefaults
	}
	return model.WallPhotos{
		IntervalMin: interval,
		Pan:         pan != "false",
		Hours:       model.WallPhotoHours{Morning: hours[0], Day: hours[1], Evening: hours[2], Night: hours[3]},
	}
}

func unsplashQueries(ctx context.Context, s *store.Store) map[string]string {
	out := map[string]string{}
	for set, def := range unsplashQueryDefaults {
		out[set] = def
		if v, err := s.GetSetting(ctx, settingUnsplashQ+set); err == nil && v != "" {
			out[set] = v
		}
	}
	return out
}

// NewUnsplashWallpapers builds the Unsplash source. Run its Start; it does
// nothing while no key is saved.
func NewUnsplashWallpapers(s *store.Store) *wallpaper.Unsplash {
	return wallpaper.NewUnsplash(unsplashDir, wallpaper.UnsplashBaseURL, nil,
		func(ctx context.Context) string { k, _ := s.GetSetting(ctx, settingUnsplashKey); return k },
		func(ctx context.Context) map[string]string { return unsplashQueries(ctx, s) })
}

// NewFolderWallpapers builds the photo-folder source. Run its Start; it
// reads nothing until the folder is switched on.
func NewFolderWallpapers(s *store.Store) *wallpaper.Folder {
	dir := os.Getenv(folderEnv)
	if dir == "" {
		dir = folderDefault
	}
	return wallpaper.NewFolder(dir, folderCache, func(ctx context.Context) bool {
		v, _ := s.GetSetting(ctx, settingFolderOn)
		return v == "true"
	})
}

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
	store    *store.Store
	bing     *wallpaper.Bing
	unsplash *wallpaper.Unsplash
	folder   *wallpaper.Folder
}

// pool is every picture the wall may show. The bundled set is the fallback
// for when nothing else is on or reachable, so a wall always has a picture.
func (h *WallpaperHandler) pool(ctx context.Context, source string) []model.Wallpaper {
	var pictures []model.Wallpaper
	if source == wallSourceBing {
		pictures = append(pictures, h.bing.List()...)
	}
	if key, _ := h.store.GetSetting(ctx, settingUnsplashKey); key != "" {
		pictures = append(pictures, h.unsplash.List()...)
	}
	if on, _ := h.store.GetSetting(ctx, settingFolderOn); on == "true" {
		pictures = append(pictures, h.folder.List()...)
	}
	if len(pictures) == 0 {
		pictures = wallpaper.Bundled{}.List()
	}
	return pictures
}

// PhotosStatus tells a parent what the photo sources hold. Counts and flags
// only: no key, no folder path, no file name.
func (h *WallpaperHandler) PhotosStatus(w http.ResponseWriter, r *http.Request) {
	key, _ := h.store.GetSetting(r.Context(), settingUnsplashKey)
	on, _ := h.store.GetSetting(r.Context(), settingFolderOn)
	counts, problem := h.unsplash.Counts()
	found, n := h.folder.Status()
	writeJSON(w, http.StatusOK, model.WallPhotosStatus{
		UnsplashKeySet: key != "", Unsplash: counts, UnsplashError: problem,
		FolderEnabled: on == "true", FolderFound: found, FolderCount: n,
	})
}

// List tells the wall display which style to draw and which pictures to
// cycle. Public, like the rest of what the wall reads.
func (h *WallpaperHandler) List(w http.ResponseWriter, r *http.Request) {
	style, source := wallChoice(r.Context(), h.store)
	pictures := h.pool(r.Context(), source)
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
	writeJSON(w, http.StatusOK, model.WallSettings{Style: style, Source: source, Wallpapers: pictures, HiddenPeople: hidden, Sleep: wallSleep(r.Context(), h.store), BehaviourBadges: badges, Photos: wallPhotos(r.Context(), h.store)})
}

// Picture serves a cached Bing picture, or a screen-size copy of one from the
// photo folder, by its ID. Only IDs the sources listed resolve.
func (h *WallpaperHandler) Picture(w http.ResponseWriter, r *http.Request) {
	id := urlParam(r, "id")
	cache := "public, max-age=86400"
	path, ok := h.bing.Path(id)
	if !ok {
		if on, _ := h.store.GetSetting(r.Context(), settingFolderOn); on == "true" {
			path, ok = h.folder.Path(id)
			// The family's own photos: the wall's browser may keep them, a shared proxy may not.
			cache = "private, max-age=3600"
		}
	}
	if !ok {
		writeError(w, http.StatusNotFound, "no such wallpaper")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", cache)
	http.ServeFile(w, r, path)
}
