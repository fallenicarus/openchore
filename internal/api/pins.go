package api

import (
	"context"
	"log"
	"net/http"
	"slices"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
	"github.com/liftedkilt/openchore/internal/webhook"
)

// profilePinHeader carries a kid's PIN on the one request it is for.
const profilePinHeader = "X-Profile-Pin"

// pinGuard checks PINs and slows down guessing. One is shared by sign-in,
// PIN changes and every action a parent put behind a kid's PIN, so wrong
// tries add up wherever they are made.
type pinGuard struct {
	store      *store.Store
	dispatcher *webhook.Dispatcher
	limiter    *loginLimiter
}

func newPinGuard(s *store.Store, d *webhook.Dispatcher) *pinGuard {
	return &pinGuard{store: s, dispatcher: d, limiter: newLoginLimiter()}
}

// lockedOut answers 429 and returns true while user has too many wrong tries.
func (g *pinGuard) lockedOut(w http.ResponseWriter, user *model.User) bool {
	d := g.limiter.retryAfter(user.ID)
	if d <= 0 {
		return false
	}
	writeAuthError(w, http.StatusTooManyRequests, authCodeLockedOut,
		"too many attempts, try again later", map[string]any{"retry_after_seconds": int(d.Seconds()) + 1})
	return true
}

// allow reports whether user may do action (model.PinFor*): it isn't behind
// their PIN, or the request carries the right one. Otherwise it has written
// the answer. Refusals are 403, not 401: the session itself is fine.
func (g *pinGuard) allow(w http.ResponseWriter, r *http.Request, user *model.User, action string) bool {
	if !user.PinNeededFor(action) {
		return true
	}
	return g.verify(w, r, user)
}

// verify checks the request's profilePinHeader against user's PIN.
func (g *pinGuard) verify(w http.ResponseWriter, r *http.Request, user *model.User) bool {
	if g.lockedOut(w, user) {
		return false
	}
	// How to draw the PIN pad.
	pad := map[string]any{"pin_length": user.PinLength, "pin_pictures": user.PinPictures}
	pin := r.Header.Get(profilePinHeader)
	if pin == "" {
		writeAuthError(w, http.StatusForbidden, authCodePinRequired, "enter your pin to do that", pad)
		return false
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PinHash), []byte(pin)); err != nil {
		g.limiter.fail(user.ID)
		ip := clientIP(r)
		log.Printf("auth: wrong pin for an action by user %d (%s) from %s", user.ID, user.Name, ip)
		if g.dispatcher != nil {
			g.dispatcher.Fire(webhook.EventProfilePinFailed, map[string]any{
				"user_id": user.ID, "user_name": user.Name, "ip_address": ip,
			})
		}
		writeAuthError(w, http.StatusForbidden, authCodeIncorrectPin, "incorrect pin", pad)
		return false
	}
	g.limiter.succeed(user.ID)
	g.learnLength(r.Context(), user, pin)
	return true
}

// learnLength remembers how long a PIN set before lengths were recorded is,
// once it has been entered right, so the pad submits on the last digit from
// next time.
func (g *pinGuard) learnLength(ctx context.Context, user *model.User, pin string) {
	if user.PinLength != 0 {
		return
	}
	if err := g.store.SetUserPinLength(ctx, user.ID, user.PinHash, len(pin)); err != nil {
		log.Printf("auth: recording pin length for user %d: %v", user.ID, err)
		return
	}
	user.PinLength = len(pin)
}

// cleanPinFor checks what a parent chose and drops repeats.
func cleanPinFor(in []string) (model.PinActions, string) {
	out := model.PinActions{}
	for _, a := range in {
		if !model.ValidPinAction(a) {
			return nil, "pin_for may hold open, rewards, care, goals and animal"
		}
		if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out, ""
}

// validateNewPin checks a new PIN: 4-8 digits, or for pictures exactly four
// of the nine pictures (digits 1-9).
func validateNewPin(pin string, pictures bool) string {
	if !pinFormatValid(pin) {
		return "pin must be 4-8 digits"
	}
	if pictures && (len(pin) != 4 || strings.Contains(pin, "0")) {
		return "a picture pin is four pictures (digits 1-9)"
	}
	return ""
}
