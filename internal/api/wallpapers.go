package api

import (
	"context"
	"net/http"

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
	writeJSON(w, http.StatusOK, model.WallSettings{Style: style, Source: source, Wallpapers: pictures, HiddenPeople: hidden})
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
