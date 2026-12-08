package wallpaper

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	stdjpeg "image/jpeg"
	_ "image/png" // decoders
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decoder

	"github.com/liftedkilt/openchore/internal/model"
)

// Folder shows the pictures in one plain folder, such as a read-only mount of
// a NAS photo folder. They belong to every time of day.
//
// A client only ever sees opaque IDs. Paths stay on the server: they are
// looked up in the list made by the last scan, never built from a request,
// and a file is only opened after its real path is checked to be inside the
// folder (symlinks are not followed). Pictures are shrunk to screen size and
// cached as JPEG, so a 20 MB original is never sent to a tablet.
type Folder struct {
	root     string
	cache    string
	enabled  func(context.Context) bool
	kick     chan struct{}
	resizing sync.Mutex

	mu    sync.RWMutex
	files map[string]string // id -> path relative to root
	order []string
	found bool
	// bad holds pictures that could not be read, so a rescan does not offer
	// them again (and every visitor does not repeat the failed decode). An ID
	// changes when its file does, which is the only way out.
	bad map[string]bool
}

const (
	folderInterval = 10 * time.Minute
	folderMaxFiles = 3000
	folderMaxDepth = 4
	folderMaxBytes = 80 << 20
	folderMinBytes = 30 << 10 // thumbnails and icons are not wall pictures
	// Decoding needs 4 to 8 bytes per pixel; a small NAS or Pi must not be
	// asked for more than a few hundred MB.
	folderMaxPixels = 40_000_000
	folderMaxEdge   = 1920
)

// NewFolder looks in root (which may not exist) and caches shrunk copies under
// cacheDir. enabled says whether the folder is switched on.
func NewFolder(root, cacheDir string, enabled func(context.Context) bool) *Folder {
	return &Folder{root: root, cache: cacheDir, enabled: enabled, kick: make(chan struct{}, 1), files: map[string]string{}, bad: map[string]bool{}}
}

// Start scans now and every few minutes, and whenever Kick is called, until
// ctx ends. While the folder is switched off it holds nothing.
func (f *Folder) Start(ctx context.Context) {
	for {
		if f.enabled(ctx) {
			f.Scan()
		} else {
			f.mu.Lock()
			f.files, f.order, f.bad = map[string]string{}, nil, map[string]bool{}
			f.mu.Unlock()
			// Switched off: the shrunk copies of private pictures go too.
			f.prune(nil)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(folderInterval):
		case <-f.kick:
		}
	}
}

// Kick asks Start for a scan without waiting for it.
func (f *Folder) Kick() {
	select {
	case f.kick <- struct{}{}:
	default:
	}
}

var folderExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true}

// Scan lists the usable pictures. Hidden and Synology housekeeping folders
// (@eaDir holds its thumbnails, #recycle its bin) are skipped, as are links.
func (f *Folder) Scan() {
	files := map[string]string{}
	info, err := os.Stat(f.root)
	found := err == nil && info.IsDir()
	if found {
		_ = filepath.WalkDir(f.root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			rel, rerr := filepath.Rel(f.root, p)
			if rerr != nil || rel == "." {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") || strings.HasPrefix(name, "#") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.Type()&fs.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() {
				if strings.Count(rel, string(filepath.Separator)) >= folderMaxDepth {
					return fs.SkipDir
				}
				return nil
			}
			if !folderExt[strings.ToLower(filepath.Ext(name))] || !d.Type().IsRegular() {
				return nil
			}
			fi, ierr := d.Info()
			if ierr != nil || fi.Size() < folderMinBytes || fi.Size() > folderMaxBytes {
				return nil
			}
			if len(files) >= folderMaxFiles {
				return fs.SkipAll
			}
			files[folderID(rel, fi)] = rel
			return nil
		})
	}
	f.mu.Lock()
	// Pictures that failed before stay out while their file is unchanged; the
	// failed list forgets any ID that is no longer in the folder.
	for id := range f.bad {
		if _, ok := files[id]; ok {
			delete(files, id)
		} else {
			delete(f.bad, id)
		}
	}
	order := make([]string, 0, len(files))
	for id := range files {
		order = append(order, id)
	}
	sort.Strings(order)
	f.files, f.order, f.found = files, order, found
	f.mu.Unlock()
	f.prune(files)
}

// folderID names a picture without telling anything about it. It changes when
// the file does, which also retires its shrunk copy.
func folderID(rel string, fi fs.FileInfo) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", rel, fi.Size(), fi.ModTime().UnixNano())))
	return "nas-" + hex.EncodeToString(sum[:8])
}

// List implements Source. No title or credit: file names are private.
func (f *Folder) List() []model.Wallpaper {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]model.Wallpaper, 0, len(f.order))
	for _, id := range f.order {
		out = append(out, model.Wallpaper{ID: id, URL: "/api/wallpapers/" + id})
	}
	return out
}

// Status says whether the folder was there at the last scan and how many
// pictures it held.
func (f *Folder) Status() (found bool, count int) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.found, len(f.order)
}

func (f *Folder) file(id string) string { return filepath.Join(f.cache, id+".jpg") }

// Path returns the screen-size copy of a listed picture, making it first if
// needed. Only IDs from the last scan resolve.
func (f *Folder) Path(id string) (string, bool) {
	f.mu.RLock()
	rel, ok := f.files[id]
	f.mu.RUnlock()
	if !ok {
		return "", false
	}
	out := f.file(id)
	if _, err := os.Stat(out); err == nil {
		return out, true
	}
	f.resizing.Lock()
	defer f.resizing.Unlock()
	if _, err := os.Stat(out); err == nil {
		return out, true
	}
	if err := f.shrink(rel, out); err != nil {
		// Unreadable or not really a picture: stop offering it.
		log.Printf("wallpaper: folder: %s skipped: %v", id, err)
		f.mu.Lock()
		delete(f.files, id)
		f.order = removeID(f.order, id)
		f.bad[id] = true
		f.mu.Unlock()
		return "", false
	}
	return out, true
}

func removeID(ids []string, id string) []string {
	out := ids[:0:0]
	for _, v := range ids {
		if v != id {
			out = append(out, v)
		}
	}
	return out
}

var errOutside = errors.New("outside the folder")

// open opens rel only if its real path is inside the folder and it is a plain file.
func (f *Folder) open(rel string) (*os.File, error) {
	root, err := filepath.EvalSymlinks(f.root)
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(filepath.Join(root, rel))
	if err != nil {
		return nil, err
	}
	if inside, err := filepath.Rel(root, real); err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return nil, errOutside
	}
	fh, err := os.Open(real)
	if err != nil {
		return nil, err
	}
	fi, err := fh.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		fh.Close()
		return nil, errors.New("not a plain file")
	}
	return fh, nil
}

func (f *Folder) shrink(rel, out string) error {
	fh, err := f.open(rel)
	if err != nil {
		return err
	}
	defer fh.Close()

	cfg, format, err := image.DecodeConfig(fh)
	if err != nil {
		return err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > folderMaxPixels {
		return errors.New("too large to decode")
	}
	orientation := 1
	if format == "jpeg" {
		if _, err := fh.Seek(0, io.SeekStart); err == nil {
			orientation = jpegOrientation(fh)
		}
	}
	if _, err := fh.Seek(0, io.SeekStart); err != nil {
		return err
	}
	src, _, err := image.Decode(fh)
	if err != nil {
		return err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > folderMaxEdge {
		w, h = max(1, w*folderMaxEdge/long), max(1, h*folderMaxEdge/long)
	}
	small := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(small, small.Bounds(), src, b, draw.Src, nil)
	final := orient(small, orientation)

	if err := os.MkdirAll(f.cache, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(f.cache, ".shrink-*")
	if err != nil {
		return err
	}
	if err := stdjpeg.Encode(tmp, final, &stdjpeg.Options{Quality: 82}); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), out); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// prune removes shrunk copies of pictures that are gone or changed.
func (f *Folder) prune(live map[string]string) {
	entries, err := os.ReadDir(f.cache)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".shrink-") {
			if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > time.Hour {
				os.Remove(filepath.Join(f.cache, name))
			}
			continue
		}
		if _, ok := live[strings.TrimSuffix(name, ".jpg")]; !ok {
			os.Remove(filepath.Join(f.cache, name))
		}
	}
}

// jpegOrientation reads the EXIF orientation (1 to 8) of a JPEG; 1 when there
// is none. Phones store photos sideways and record how to turn them.
func jpegOrientation(r io.Reader) int {
	var soi [2]byte
	if _, err := io.ReadFull(r, soi[:]); err != nil || soi != [2]byte{0xFF, 0xD8} {
		return 1
	}
	for i := 0; i < 32; i++ {
		var m [4]byte
		if _, err := io.ReadFull(r, m[:]); err != nil || m[0] != 0xFF {
			return 1
		}
		size := int(binary.BigEndian.Uint16(m[2:])) - 2
		if size < 0 {
			return 1
		}
		if m[1] == 0xDA || m[1] == 0xD9 { // image data starts
			return 1
		}
		if m[1] != 0xE1 || size < 14 {
			if _, err := io.CopyN(io.Discard, r, int64(size)); err != nil {
				return 1
			}
			continue
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(r, data); err != nil {
			return 1
		}
		return exifOrientation(data)
	}
	return 1
}

func exifOrientation(d []byte) int {
	if len(d) < 14 || string(d[:6]) != "Exif\x00\x00" {
		return 1
	}
	t := d[6:]
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(t[2:]) != 42 {
		return 1
	}
	off := int(bo.Uint32(t[4:]))
	if off < 8 || off+2 > len(t) {
		return 1
	}
	n := int(bo.Uint16(t[off:]))
	for i := 0; i < n; i++ {
		e := off + 2 + i*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:]) == 0x0112 {
			if v := int(bo.Uint16(t[e+8:])); v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

// orient turns a picture the way its EXIF orientation says it is meant to be seen.
func orient(img *image.RGBA, o int) *image.RGBA {
	if o <= 1 || o > 8 {
		return img
	}
	sw, sh := img.Bounds().Dx(), img.Bounds().Dy()
	dw, dh := sw, sh
	if o >= 5 {
		dw, dh = sh, sw
	}
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = sw-1-x, y
			case 3:
				sx, sy = sw-1-x, sh-1-y
			case 4:
				sx, sy = x, sh-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, sh-1-x
			case 7:
				sx, sy = sw-1-y, sh-1-x
			case 8:
				sx, sy = sw-1-y, x
			}
			so, do := img.PixOffset(sx, sy), out.PixOffset(x, y)
			copy(out.Pix[do:do+4], img.Pix[so:so+4])
		}
	}
	return out
}
