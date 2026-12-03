package api

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // accept PNG as well as JPEG
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/liftedkilt/openchore/internal/model"
)

// Profile photos. Only a parent sets or removes one; the person can switch
// between it and the generated styles (UpdateAvatar). The app crops and
// shrinks the picture before sending it, and it is decoded and saved again
// here, so only pixels are kept: no location data and no other file type.

const (
	avatarDir       = uploadDir + "/avatars"
	avatarURLPrefix = "/uploads/avatars/"
	maxPhotoBytes   = 2 << 20
	maxPhotoSide    = 1024
	// generatedAvatarPrefix is where the picture styles a person picks
	// themselves come from.
	generatedAvatarPrefix = "https://api.dicebear.com/"
)

func isPhotoURL(u string) bool { return strings.HasPrefix(u, avatarURLPrefix) }

// isUploadURL reports whether a picture address points into this server's
// files, however the path is written. Web addresses are not.
func isUploadURL(u string) bool {
	l := strings.ToLower(u)
	if strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") {
		return false
	}
	return strings.Contains(l, "uploads") || strings.Contains(l, "%")
}

// removePhotoFile deletes a stored profile photo; other URLs are left alone.
func removePhotoFile(photoURL string) {
	if !isPhotoURL(photoURL) {
		return
	}
	path := filepath.Join(avatarDir, filepath.Base(photoURL))
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		log.Printf("removing profile photo %s: %v", path, err)
	}
}

// reencodePhoto checks an uploaded picture and returns it as a fresh JPEG.
func reencodePhoto(data []byte) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, fmt.Errorf("the photo must be a JPEG or PNG picture")
	}
	// Checked before decoding: a small file can claim a huge picture.
	if cfg.Width != cfg.Height || cfg.Width < 1 || cfg.Width > maxPhotoSide {
		return nil, fmt.Errorf("the photo must be square, at most %d pixels a side", maxPhotoSide)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the photo could not be read")
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func savePhotoFile(userID int64, data []byte) (string, error) {
	if err := os.MkdirAll(avatarDir, 0750); err != nil {
		return "", err
	}
	random := make([]byte, 12)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%d_%s.jpg", userID, hex.EncodeToString(random))
	if err := os.WriteFile(filepath.Join(avatarDir, name), data, 0640); err != nil {
		return "", err
	}
	return avatarURLPrefix + name, nil
}

func (h *UserHandler) photoTarget(w http.ResponseWriter, r *http.Request) *model.User {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return nil
	}
	user, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get user")
		return nil
	}
	if user == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return nil
	}
	return user
}

// SetPhoto stores a parent-chosen photo for a person and shows it.
func (h *UserHandler) SetPhoto(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxPhotoBytes)
	if err := r.ParseMultipartForm(maxPhotoBytes); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusBadRequest, "photo too large (max 2MB)")
		} else {
			writeError(w, http.StatusBadRequest, "invalid photo upload")
		}
		return
	}
	file, _, err := r.FormFile("photo")
	if err != nil {
		writeError(w, http.StatusBadRequest, "no photo provided")
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read the photo")
		return
	}
	data, err := reencodePhoto(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// One change at a time, so two uploads can't leave a stray file.
	h.photoMu.Lock()
	defer h.photoMu.Unlock()
	user := h.photoTarget(w, r)
	if user == nil {
		return
	}
	url, err := savePhotoFile(user.ID, data)
	if err != nil {
		log.Printf("saving profile photo: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to save the photo")
		return
	}
	if err := h.store.SetUserPhoto(r.Context(), user.ID, url, url); err != nil {
		removePhotoFile(url)
		writeError(w, http.StatusInternalServerError, "failed to save the photo")
		return
	}
	removePhotoFile(user.PhotoURL)
	user.PhotoURL, user.AvatarURL = url, url
	writeJSON(w, http.StatusOK, user)
}

// RemovePhoto deletes a person's photo. If it was on show they go back to
// their initial until a picture is picked.
func (h *UserHandler) RemovePhoto(w http.ResponseWriter, r *http.Request) {
	h.photoMu.Lock()
	defer h.photoMu.Unlock()

	user := h.photoTarget(w, r)
	if user == nil {
		return
	}
	avatar := user.AvatarURL
	if isPhotoURL(avatar) {
		avatar = ""
	}
	if err := h.store.SetUserPhoto(r.Context(), user.ID, "", avatar); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to remove the photo")
		return
	}
	removePhotoFile(user.PhotoURL)
	user.PhotoURL, user.AvatarURL = "", avatar
	writeJSON(w, http.StatusOK, user)
}
