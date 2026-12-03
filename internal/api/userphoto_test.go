package api_test

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/liftedkilt/openchore/internal/model"
)

func squarePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func (e *testEnv) putPhoto(t *testing.T, userID int, data []byte, headers map[string]string, want int) model.User {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	part, err := mw.CreateFormFile("photo", "me.png")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(data)
	mw.Close()
	req, err := http.NewRequest("PUT", fmt.Sprintf("%s/api/users/%d/photo", e.server.URL, userID), &b)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("put photo: %d, want %d: %s", resp.StatusCode, want, body)
	}
	var u model.User
	if want == http.StatusOK {
		decodeBody(t, resp, &u)
	}
	return u
}

func photoOnDisk(url string) bool {
	_, err := os.Stat("data" + url)
	return err == nil
}

func TestProfilePhoto(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	other := env.createChild(t, "Other")
	setAvatar := func(url string, who map[string]string, id, want int) {
		t.Helper()
		env.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d/avatar", id), map[string]any{"avatar_url": url}, who, want).Body.Close()
	}

	// Only parents, only square JPEG/PNG pictures.
	env.putPhoto(t, kid, squarePNG(t, 32, 32), childHeaders(kid), http.StatusForbidden)
	env.putPhoto(t, kid, []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"), adminHeaders(), http.StatusBadRequest)
	env.putPhoto(t, kid, squarePNG(t, 32, 16), adminHeaders(), http.StatusBadRequest)
	env.putPhoto(t, kid, squarePNG(t, 2000, 2000), adminHeaders(), http.StatusBadRequest)
	env.putPhoto(t, 9999, squarePNG(t, 32, 32), adminHeaders(), http.StatusNotFound)

	first := env.putPhoto(t, kid, squarePNG(t, 32, 32), adminHeaders(), http.StatusOK)
	if first.PhotoURL == "" || first.AvatarURL != first.PhotoURL || !strings.HasSuffix(first.PhotoURL, ".jpg") {
		t.Fatalf("after upload: %+v", first)
	}
	t.Cleanup(func() { os.Remove("data" + first.PhotoURL) })
	saved, err := os.ReadFile("data" + first.PhotoURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := jpeg.Decode(bytes.NewReader(saved)); err != nil {
		t.Fatalf("stored photo isn't a JPEG: %v", err)
	}

	// The kid switches to a style and back; the photo stays.
	style := "https://api.dicebear.com/9.x/bottts/svg?seed=x"
	setAvatar(style, childHeaders(kid), kid, http.StatusOK)
	if !photoOnDisk(first.PhotoURL) {
		t.Fatal("switching away deleted the photo")
	}
	setAvatar(first.PhotoURL, childHeaders(kid), kid, http.StatusOK)

	// No other pictures, and nobody else's photo.
	setAvatar("/uploads/123_upload.jpg", childHeaders(kid), kid, http.StatusForbidden)
	setAvatar("https://example.com/me.png", childHeaders(kid), kid, http.StatusForbidden)
	setAvatar(first.PhotoURL, childHeaders(other), other, http.StatusForbidden)
	env.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d", other), map[string]any{"avatar_url": first.PhotoURL}, adminHeaders(), http.StatusBadRequest).Body.Close()

	env.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d", other), map[string]any{"avatar_url": "/uploads/./avatars/" + strings.TrimPrefix(first.PhotoURL, "/uploads/avatars/")}, adminHeaders(), http.StatusBadRequest).Body.Close()

	// A profile edit that sends no picture keeps both.
	resp := env.expectStatus(t, "PUT", fmt.Sprintf("/api/users/%d", kid), map[string]any{"name": "Kiddo"}, adminHeaders(), http.StatusOK)
	var edited model.User
	decodeBody(t, resp, &edited)
	if edited.AvatarURL != first.PhotoURL || edited.PhotoURL != first.PhotoURL {
		t.Fatalf("after edit: %+v", edited)
	}

	// Replacing deletes the old file; removing clears it.
	second := env.putPhoto(t, kid, squarePNG(t, 64, 64), adminHeaders(), http.StatusOK)
	t.Cleanup(func() { os.Remove("data" + second.PhotoURL) })
	if photoOnDisk(first.PhotoURL) || !photoOnDisk(second.PhotoURL) {
		t.Fatal("replace should delete only the old file")
	}
	path := fmt.Sprintf("/api/users/%d/photo", kid)
	env.expectStatus(t, "DELETE", path, nil, childHeaders(kid), http.StatusForbidden).Body.Close()
	resp = env.expectStatus(t, "DELETE", path, nil, adminHeaders(), http.StatusOK)
	var gone model.User
	decodeBody(t, resp, &gone)
	if gone.PhotoURL != "" || gone.AvatarURL != "" || photoOnDisk(second.PhotoURL) {
		t.Fatalf("after remove: %+v", gone)
	}

	// Removing while a style is on show keeps the style; deleting a person
	// deletes their photo.
	third := env.putPhoto(t, kid, squarePNG(t, 32, 32), adminHeaders(), http.StatusOK)
	setAvatar(style, childHeaders(kid), kid, http.StatusOK)
	resp = env.expectStatus(t, "DELETE", path, nil, adminHeaders(), http.StatusOK)
	var kept model.User
	decodeBody(t, resp, &kept)
	if kept.AvatarURL != style || photoOnDisk(third.PhotoURL) {
		t.Fatalf("remove with style on show: %+v", kept)
	}
	last := env.putPhoto(t, other, squarePNG(t, 32, 32), adminHeaders(), http.StatusOK)
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/users/%d", other), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if photoOnDisk(last.PhotoURL) {
		t.Fatal("deleting a person left their photo")
	}
}
