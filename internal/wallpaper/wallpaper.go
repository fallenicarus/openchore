// Package wallpaper provides the background pictures of the wall display.
// Each Source lists pictures under opaque IDs; a later source (such as a
// NAS folder) implements the same interface.
package wallpaper

import "github.com/liftedkilt/openchore/internal/model"

// Source lists the pictures it can currently show.
type Source interface {
	List() []model.Wallpaper
}

// Bundled is the set shipped with the web app (web/public/wallpapers; see
// CREDITS.md there). It works offline.
type Bundled struct{}

var bundled = []struct{ file, title, park string }{
	{"valley", "Swiftcurrent Valley", "Glacier"},
	{"river-sunset", "Sunset over the Firehole River", "Yellowstone"},
	{"lake-clouds", "Clearing storm on Yellowstone Lake", "Yellowstone"},
	{"dunes-sunset", "Fall sunset over the dunes", "Great Sand Dunes"},
	{"forest-fog", "Lodgepole pine forest in the fog", "Yellowstone"},
	{"morning-hills", "Morning light near Tower Junction", "Yellowstone"},
}

// List implements Source.
func (Bundled) List() []model.Wallpaper {
	out := make([]model.Wallpaper, 0, len(bundled))
	for _, b := range bundled {
		out = append(out, model.Wallpaper{
			ID:     b.file,
			URL:    "/wallpapers/" + b.file + ".webp",
			Title:  b.title,
			Credit: b.park + " National Park · National Park Service",
		})
	}
	return out
}
