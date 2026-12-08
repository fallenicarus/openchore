package wallpaper

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	stdjpeg "image/jpeg"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// noisy makes a picture big enough in bytes to pass the thumbnail filter.
func noisy(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewSource(1))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte(r.Intn(256)), byte(r.Intn(256)), byte(r.Intn(256)), 255
	}
	return img
}

func writeJPEG(t *testing.T, path string, w, h int, exif []byte) {
	t.Helper()
	var buf bytes.Buffer
	if err := stdjpeg.Encode(&buf, noisy(w, h), &stdjpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	if exif != nil {
		// APP1 right after the start-of-image marker.
		seg := append([]byte{0xFF, 0xE1, 0, 0}, exif...)
		binary.BigEndian.PutUint16(seg[2:], uint16(len(exif)+2))
		data = append(append(append([]byte{}, data[:2]...), seg...), data[2:]...)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// exifWithOrientation is a minimal little-endian EXIF block with one tag.
func exifWithOrientation(o uint16) []byte {
	b := []byte("Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00")
	entry := make([]byte, 12)
	binary.LittleEndian.PutUint16(entry[0:], 0x0112)
	binary.LittleEndian.PutUint16(entry[2:], 3)
	binary.LittleEndian.PutUint32(entry[4:], 1)
	binary.LittleEndian.PutUint16(entry[8:], o)
	return append(append(b, entry...), 0, 0, 0, 0)
}

func newTestFolder(t *testing.T, root string) *Folder {
	t.Helper()
	return NewFolder(root, t.TempDir(), func(context.Context) bool { return true })
}

func sizeOf(t *testing.T, path string) (int, int) {
	t.Helper()
	fh, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	cfg, _, err := image.DecodeConfig(fh)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Width, cfg.Height
}

func TestFolderListsOnlyUsablePicturesUnderOpaqueIDs(t *testing.T) {
	root := t.TempDir()
	writeJPEG(t, filepath.Join(root, "Emma birthday 2024.jpg"), 400, 300, nil)
	writeJPEG(t, filepath.Join(root, "trip", "beach.JPEG"), 400, 300, nil)
	writeJPEG(t, filepath.Join(root, "@eaDir", "thumb.jpg"), 400, 300, nil)
	writeJPEG(t, filepath.Join(root, ".hidden", "x.jpg"), 400, 300, nil)
	writeJPEG(t, filepath.Join(root, "#recycle", "x.jpg"), 400, 300, nil)
	writeJPEG(t, filepath.Join(root, "tiny.jpg"), 4, 4, nil)
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), bytes.Repeat([]byte("x"), 50000), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret.jpg")
	writeJPEG(t, outside, 400, 300, nil)
	if err := os.Symlink(outside, filepath.Join(root, "link.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(root, "linkdir")); err != nil {
		t.Fatal(err)
	}

	f := newTestFolder(t, root)
	f.Scan()
	list := f.List()
	if len(list) != 2 {
		t.Fatalf("listed %d: %+v", len(list), list)
	}
	for _, w := range list {
		if !strings.HasPrefix(w.ID, "nas-") || w.Title != "" || w.Credit != "" || w.URL != "/api/wallpapers/"+w.ID {
			t.Errorf("unexpected entry %+v", w)
		}
		if strings.Contains(strings.ToLower(w.ID+w.URL), "emma") || strings.Contains(w.URL, "beach") {
			t.Errorf("file name leaked: %+v", w)
		}
	}
	if found, n := f.Status(); !found || n != 2 {
		t.Fatalf("status %v %d", found, n)
	}
}

func TestFolderMissingOrEmptyHoldsNothing(t *testing.T) {
	f := newTestFolder(t, filepath.Join(t.TempDir(), "nope"))
	f.Scan()
	if found, n := f.Status(); found || n != 0 || len(f.List()) != 0 {
		t.Fatalf("missing: %v %d", found, n)
	}
	f = newTestFolder(t, t.TempDir())
	f.Scan()
	if found, n := f.Status(); !found || n != 0 {
		t.Fatalf("empty: %v %d", found, n)
	}
}

func TestFolderServesAShrunkCopyAndOnlyListedIDs(t *testing.T) {
	root := t.TempDir()
	writeJPEG(t, filepath.Join(root, "big.jpg"), 3000, 2000, nil)
	f := newTestFolder(t, root)
	f.Scan()
	id := f.List()[0].ID
	path, ok := f.Path(id)
	if !ok {
		t.Fatal("not served")
	}
	if w, h := sizeOf(t, path); w != 1920 || h != 1280 {
		t.Fatalf("shrunk to %dx%d", w, h)
	}
	if !strings.HasPrefix(path, f.cache) {
		t.Fatalf("served from outside the cache: %s", path)
	}
	// Anything a client might send other than a listed ID is refused.
	for _, bad := range []string{"", "../../etc/passwd", "..", "big.jpg", filepath.Join(root, "big.jpg"), "nas-0000000000000000", id + "/../x", strings.ToUpper(id)} {
		if p, ok := f.Path(bad); ok {
			t.Errorf("served %q as %s", bad, p)
		}
	}
}

func TestFolderRefusesAFileThatBecameALinkOutside(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "a.jpg")
	writeJPEG(t, p, 400, 300, nil)
	f := newTestFolder(t, root)
	f.Scan()
	id := f.List()[0].ID

	// After the scan, the file is swapped for a link to something outside.
	outside := filepath.Join(t.TempDir(), "secret.jpg")
	writeJPEG(t, outside, 400, 300, nil)
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, p); err != nil {
		t.Fatal(err)
	}
	if path, ok := f.Path(id); ok {
		t.Fatalf("served %s", path)
	}
	if len(f.List()) != 0 {
		t.Fatal("still offered")
	}
}

func TestFolderDropsPicturesThatCannotBeRead(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "fake.jpg"), bytes.Repeat([]byte("notapicture"), 5000), 0o644); err != nil {
		t.Fatal(err)
	}
	var big bytes.Buffer
	if err := png.Encode(&big, image.NewGray(image.Rect(0, 0, 10, 10))); err != nil {
		t.Fatal(err)
	}
	f := newTestFolder(t, root)
	f.Scan()
	if len(f.List()) != 1 {
		t.Fatalf("listed %d", len(f.List()))
	}
	if _, ok := f.Path(f.List()[0].ID); ok {
		t.Fatal("served a non-picture")
	}
	if len(f.List()) != 0 {
		t.Fatal("still offered")
	}
	// A rescan does not offer it again, so visitors don't repeat the failed decode...
	f.Scan()
	if len(f.List()) != 0 {
		t.Fatal("offered again after a rescan")
	}
	// ...until the file changes (a new ID) or is gone.
	if err := os.WriteFile(filepath.Join(root, "fake.jpg"), bytes.Repeat([]byte("changed!!"), 5000), 0o644); err != nil {
		t.Fatal(err)
	}
	f.Scan()
	if len(f.List()) != 1 {
		t.Fatal("a changed file was not tried again")
	}
}

func TestFolderReadsPNGAndTurnsSidewaysPhotos(t *testing.T) {
	root := t.TempDir()
	// A phone photo stored sideways, 600x400, with "rotate 90° clockwise".
	writeJPEG(t, filepath.Join(root, "phone.jpg"), 600, 400, exifWithOrientation(6))
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, noisy(500, 300)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "shot.png"), pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	f := newTestFolder(t, root)
	f.Scan()
	if len(f.List()) != 2 {
		t.Fatalf("listed %d", len(f.List()))
	}
	dims := map[[2]int]bool{}
	for _, w := range f.List() {
		p, ok := f.Path(w.ID)
		if !ok {
			t.Fatalf("%s not served", w.ID)
		}
		a, b := sizeOf(t, p)
		dims[[2]int{a, b}] = true
	}
	if !dims[[2]int{400, 600}] || !dims[[2]int{500, 300}] {
		t.Fatalf("sizes %v", dims)
	}
}

func TestOrientMovesPixelsWhereTheyBelong(t *testing.T) {
	// 2x1: left red, right blue.
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	red, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}
	img.SetRGBA(0, 0, red)
	img.SetRGBA(1, 0, blue)
	cases := []struct {
		o          int
		w, h       int
		at00, atLR color.RGBA
	}{
		{1, 2, 1, red, blue},
		{2, 2, 1, blue, red}, // mirrored
		{3, 2, 1, blue, red}, // upside down
		{6, 1, 2, red, blue}, // 90° clockwise: left end goes to the top
		{8, 1, 2, blue, red}, // 90° counter-clockwise: left end goes to the bottom
	}
	for _, c := range cases {
		got := orient(img, c.o)
		if got.Bounds().Dx() != c.w || got.Bounds().Dy() != c.h {
			t.Fatalf("o=%d size %v", c.o, got.Bounds())
		}
		last := got.RGBAAt(c.w-1, c.h-1)
		if got.RGBAAt(0, 0) != c.at00 || last != c.atLR {
			t.Errorf("o=%d got %v and %v", c.o, got.RGBAAt(0, 0), last)
		}
	}
}

func TestFolderPrunesCopiesOfPicturesThatWentAway(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "a.jpg")
	writeJPEG(t, p, 400, 300, nil)
	f := newTestFolder(t, root)
	f.Scan()
	id := f.List()[0].ID
	if _, ok := f.Path(id); !ok {
		t.Fatal("not served")
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	f.Scan()
	if _, err := os.Stat(f.file(id)); err == nil {
		t.Fatal("copy kept")
	}
	if _, ok := f.Path(id); ok {
		t.Fatal("served after removal")
	}
}

func TestFolderSwitchedOffForgetsThePicturesAndTheirCopies(t *testing.T) {
	root := t.TempDir()
	writeJPEG(t, filepath.Join(root, "a.jpg"), 400, 300, nil)
	on := true
	f := NewFolder(root, t.TempDir(), func(context.Context) bool { return on })
	f.Scan()
	id := f.List()[0].ID
	if _, ok := f.Path(id); !ok {
		t.Fatal("not served")
	}
	on = false
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.Start(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for len(f.List()) != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if len(f.List()) != 0 {
		t.Fatal("still listed")
	}
	if _, err := os.Stat(f.file(id)); err == nil {
		t.Fatal("copy kept")
	}
}

func TestFolderRefusesHugePictures(t *testing.T) {
	root := t.TempDir()
	// A PNG that says it is 50,000 x 50,000 pixels (a few KB on disk).
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	binary.BigEndian.PutUint32(data[16:], 50000)
	binary.BigEndian.PutUint32(data[20:], 50000)
	data = append(data, bytes.Repeat([]byte{0}, 40000)...) // past the thumbnail filter
	if err := os.WriteFile(filepath.Join(root, "huge.png"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	f := newTestFolder(t, root)
	f.Scan()
	if len(f.List()) != 1 {
		t.Fatalf("listed %d", len(f.List()))
	}
	if _, ok := f.Path(f.List()[0].ID); ok {
		t.Fatal("decoded a picture over the pixel limit")
	}
}
