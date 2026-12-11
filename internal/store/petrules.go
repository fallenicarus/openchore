package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

// Farm pet ruleset settings (docs/pets.md).
const (
	SettingPetRuleset  = "pets_ruleset"   // model.PetRuleset*; "" = classic
	SettingPetNewRules = "pets_new_rules" // JSON model.PetNewRules; "" = defaults
)

// petTimeLayout is how this file writes times, in UTC, so they compare as
// text the same way CURRENT_TIMESTAMP does.
const petTimeLayout = "2006-01-02 15:04:05"

func petTime(t time.Time) string { return t.UTC().Format(petTimeLayout) }

// GetPetRules reads the farm's ruleset (Classic unless set to New) and the
// New tunables over their defaults, so a missing or newer field keeps its
// default. A stored value that no longer validates falls back to defaults.
func (s *Store) GetPetRules(ctx context.Context) (model.PetRules, error) {
	out := model.PetRules{Ruleset: model.PetRulesetClassic, NewRules: model.DefaultPetNewRules()}
	rs, err := s.GetSetting(ctx, SettingPetRuleset)
	if err != nil {
		return out, err
	}
	if rs == model.PetRulesetNew {
		out.Ruleset = rs
	}
	raw, err := s.GetSetting(ctx, SettingPetNewRules)
	if err != nil || raw == "" {
		return out, err
	}
	nr := model.DefaultPetNewRules()
	if err := json.Unmarshal([]byte(raw), &nr); err != nil {
		log.Printf("pets: ignoring unreadable %s: %v", SettingPetNewRules, err)
		return out, nil
	}
	if msg := nr.Validate(); msg != "" {
		log.Printf("pets: ignoring invalid %s: %s", SettingPetNewRules, msg)
		return out, nil
	}
	out.NewRules = nr
	return out, nil
}

// SetPetRules saves the ruleset and, when rules isn't nil, the New tunables,
// in one transaction. Switching keeps every animal's health, food and joy.
// Callers validate first.
func (s *Store) SetPetRules(ctx context.Context, ruleset string, rules *model.PetNewRules) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	set := func(key, v string) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO app_settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, v)
		return err
	}
	if err := set(SettingPetRuleset, ruleset); err != nil {
		return err
	}
	// Nothing hides under New: a missed day the Classic check recorded
	// would otherwise keep an animal hiding for the rest of today.
	if ruleset == model.PetRulesetNew {
		if _, err := tx.ExecContext(ctx, `UPDATE pets SET last_missed_date = NULL WHERE last_missed_date IS NOT NULL`); err != nil {
			return err
		}
	}
	if rules != nil {
		b, err := json.Marshal(rules)
		if err != nil {
			return err
		}
		if err := set(SettingPetNewRules, string(b)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// --- Per-completion grants (New rules) ---

const petGrantColumns = `id, completion_id, pet_id, user_id, health_delta, food_delta, base_health, base_food, created_at`

func scanPetGrant(row interface{ Scan(...any) error }) (*model.PetGrant, error) {
	g := &model.PetGrant{}
	if err := row.Scan(&g.ID, &g.CompletionID, &g.PetID, &g.UserID, &g.HealthDelta, &g.FoodDelta, &g.BaseHealth, &g.BaseFood, &g.CreatedAt); err != nil {
		return nil, err
	}
	return g, nil
}

// GetPetGrant returns what a completion gave its animal, or nil if nothing.
func (s *Store) GetPetGrant(ctx context.Context, completionID int64) (*model.PetGrant, error) {
	g, err := scanPetGrant(s.db.QueryRowContext(ctx,
		`SELECT `+petGrantColumns+` FROM pet_completion_grants WHERE completion_id = ?`, completionID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return g, err
}

// ApplyPetGrant gives the person's animal health and food for a completion
// and records the amounts actually applied (after clamping to 0-100), and
// the chore's base share of the full day (baseHealth, baseFood: see
// PetGrantedOn), in one transaction. It is idempotent: a completion that already has a grant gets
// that grant back with applied false and the animal is left alone. A person
// with no animal gets nil, false.
func (s *Store) ApplyPetGrant(ctx context.Context, completionID, userID int64, health, food, baseHealth, baseFood int) (*model.PetGrant, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	g, err := scanPetGrant(tx.QueryRowContext(ctx,
		`SELECT `+petGrantColumns+` FROM pet_completion_grants WHERE completion_id = ?`, completionID))
	if err == nil {
		return g, false, nil
	}
	if err != sql.ErrNoRows {
		return nil, false, err
	}
	// Only a live completion that is done, waiting for a grown-up or
	// excused gives anything: an un-tick or rejection that got in first wins.
	var live bool
	err = tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM chore_completions WHERE id = ? AND uncompleted_at IS NULL AND status IN ('approved', 'pending', 'excused'))`,
		completionID).Scan(&live)
	if err != nil {
		return nil, false, err
	}
	if !live {
		return nil, false, nil
	}
	var petID int64
	var h, f int
	err = tx.QueryRowContext(ctx, `SELECT id, health, fullness FROM pets WHERE user_id = ?`, userID).Scan(&petID, &h, &f)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	nh, nf := clampPet(h+health), clampPet(f+food)
	if _, err := tx.ExecContext(ctx, `UPDATE pets SET health = ?, fullness = ? WHERE id = ?`, nh, nf, petID); err != nil {
		return nil, false, err
	}
	g, err = scanPetGrant(tx.QueryRowContext(ctx,
		`INSERT INTO pet_completion_grants (completion_id, pet_id, user_id, health_delta, food_delta, base_health, base_food)
		 VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING `+petGrantColumns,
		completionID, petID, userID, nh-h, nf-f, baseHealth, baseFood))
	if err != nil {
		return nil, false, err
	}
	return g, true, tx.Commit()
}

// RevertPetGrant takes back exactly what a completion gave (clamped to
// 0-100) and removes the record, in one transaction, so it happens at most
// once. It returns the grant taken back, or nil if there was none.
func (s *Store) RevertPetGrant(ctx context.Context, completionID int64) (*model.PetGrant, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	g, err := scanPetGrant(tx.QueryRowContext(ctx,
		`DELETE FROM pet_completion_grants WHERE completion_id = ? RETURNING `+petGrantColumns, completionID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE pets SET health = MAX(0, MIN(100, health - ?)), fullness = MAX(0, MIN(100, fullness - ?)) WHERE id = ?`,
		g.HealthDelta, g.FoodDelta, g.PetID); err != nil {
		return nil, err
	}
	return g, tx.Commit()
}

// PetGrantedOn sums the base shares of a person's chores on date that still
// hold a grant (an un-tick, rejection or undo removes it), and lists the
// schedules they came from, for pet.CompletionShare.
func (s *Store) PetGrantedOn(ctx context.Context, userID int64, date string) (health, food int, schedules map[int64]bool, err error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT cc.chore_schedule_id, g.base_health, g.base_food FROM pet_completion_grants g
		 JOIN chore_completions cc ON cc.id = g.completion_id
		 WHERE g.user_id = ? AND cc.completion_date = ?`, userID, date)
	if err != nil {
		return 0, 0, nil, err
	}
	defer rows.Close()
	schedules = map[int64]bool{}
	for rows.Next() {
		var sid int64
		var h, f int
		if err := rows.Scan(&sid, &h, &f); err != nil {
			return 0, 0, nil, err
		}
		health, food = health+h, food+f
		schedules[sid] = true
	}
	return health, food, schedules, rows.Err()
}

// DeletePetGrant forgets a grant without touching the animal. It reports
// whether there was one.
func (s *Store) DeletePetGrant(ctx context.Context, completionID int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM pet_completion_grants WHERE completion_id = ?`, completionID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func clampPet(v int) int { return max(0, min(100, v)) }

// --- Free joy items (New rules) ---

const petJoyColumns = `id, pet_id, kind, item, replaced, picked_at, expires_at, reverted_at`

func scanPetJoyItem(row interface{ Scan(...any) error }) (*model.PetJoyItem, error) {
	it := &model.PetJoyItem{}
	var replaced string
	var expires, reverted sql.NullTime
	if err := row.Scan(&it.ID, &it.PetID, &it.Kind, &it.Item, &replaced, &it.PickedAt, &expires, &reverted); err != nil {
		return nil, err
	}
	if replaced != "" {
		if err := json.Unmarshal([]byte(replaced), &it.Replaced); err != nil {
			return nil, err
		}
	}
	if expires.Valid {
		t := expires.Time
		it.ExpiresAt = &t
	}
	if reverted.Valid {
		t := reverted.Time
		it.RevertedAt = &t
	}
	return it, nil
}

func (s *Store) listPetJoyItems(ctx context.Context, where string, args ...any) ([]model.PetJoyItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+petJoyColumns+` FROM pet_joy_items `+where+` ORDER BY picked_at, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.PetJoyItem{}
	for rows.Next() {
		it, err := scanPetJoyItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}

// AddPetJoyItem records a free item picked when joy reached 100. Callers
// set Kind, Item, Replaced and ExpiresAt (nil = forever); PickedAt defaults
// to now. It fills in ID.
func (s *Store) AddPetJoyItem(ctx context.Context, it *model.PetJoyItem) error {
	replaced, err := json.Marshal(it.Replaced)
	if err != nil {
		return err
	}
	if it.PickedAt.IsZero() {
		it.PickedAt = time.Now()
	}
	var expires any
	if it.ExpiresAt != nil {
		expires = petTime(*it.ExpiresAt)
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO pet_joy_items (pet_id, kind, item, replaced, picked_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
		it.PetID, it.Kind, it.Item, string(replaced), petTime(it.PickedAt), expires)
	if err != nil {
		return err
	}
	it.ID, _ = res.LastInsertId()
	return nil
}

// ListPetJoyItems returns an animal's free items that haven't been put back.
func (s *Store) ListPetJoyItems(ctx context.Context, petID int64) ([]model.PetJoyItem, error) {
	return s.listPetJoyItems(ctx, `WHERE pet_id = ? AND reverted_at IS NULL`, petID)
}

// ListDuePetJoyItems returns free items, on any animal, whose time ran out
// by now and that haven't been put back yet, oldest first.
func (s *Store) ListDuePetJoyItems(ctx context.Context, now time.Time) ([]model.PetJoyItem, error) {
	return s.listPetJoyItems(ctx,
		`WHERE expires_at IS NOT NULL AND reverted_at IS NULL AND expires_at <= ?`, petTime(now))
}

// MarkPetJoyItemReverted records that an expired item was put back. It is
// guarded so only the first caller wins; it reports whether this one did.
func (s *Store) MarkPetJoyItemReverted(ctx context.Context, id int64, at time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE pet_joy_items SET reverted_at = ? WHERE id = ? AND reverted_at IS NULL`, petTime(at), id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// SetPetJoyPickPending marks (or clears) that joy reached 100 and the owner
// has a free item to pick.
func (s *Store) SetPetJoyPickPending(ctx context.Context, petID int64, pending bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE pets SET joy_pick_pending = ? WHERE id = ?`, pending, petID)
	return err
}

// --- Nightly check and joy (New rules) ---

// SavePetNewDay stores one or more nightly checks under the New rules as
// changes on top of whatever the animal holds now, so health and food a
// chore gave meanwhile (ApplyPetGrant) aren't lost. The last_day_checked
// guard makes a concurrent or repeated run a no-op. Nothing can die under
// New, so the sick-night count is cleared, and nothing hides, so a missed
// day is cleared too. reached marks that joy just hit
// 100 (a free pick is now pending); while a pick is pending joy is left as
// it is. unlocked marks that joy crossed up to unlockJoy (the "Treats
// unlocked!" notice goes up); joy ending below unlockJoy takes it down. It
// reports whether this call wrote.
func (s *Store) SavePetNewDay(ctx context.Context, petID int64, prevDayChecked, dayChecked string, dHealth, dFood, dJoy int, reached, unlocked bool, unlockJoy int) (bool, error) {
	const newJoy = `CASE WHEN joy_pick_pending = 1 THEN joy ELSE MAX(0, MIN(100, joy + ?)) END`
	res, err := s.db.ExecContext(ctx,
		`UPDATE pets SET
			health = MAX(0, MIN(100, health + ?)),
			fullness = MAX(0, MIN(100, fullness + ?)),
			treats_unlocked = CASE WHEN `+newJoy+` < ? THEN 0 WHEN ? THEN 1 ELSE treats_unlocked END,
			joy = `+newJoy+`,
			joy_pick_pending = CASE WHEN ? THEN 1 ELSE joy_pick_pending END,
			last_day_checked = ?, sick_days = 0, last_missed_date = NULL
		 WHERE id = ? AND last_day_checked = ?`,
		dHealth, dFood, dJoy, unlockJoy, unlocked, dJoy, reached, dayChecked, petID, prevDayChecked)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// ClaimPetJoyPick takes the animal's pending free pick: joy goes to
// resetJoy and the pick is no longer pending. Guarded, so only one of two
// quick taps wins; it reports whether this one did.
func (s *Store) ClaimPetJoyPick(ctx context.Context, petID int64, resetJoy int) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE pets SET joy = ?, joy_pick_pending = 0, treats_unlocked = 0 WHERE id = ? AND joy_pick_pending = 1`, resetJoy, petID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// UnclaimPetJoyPick gives a claimed pick back (the item couldn't be given).
func (s *Store) UnclaimPetJoyPick(ctx context.Context, petID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE pets SET joy = 100, joy_pick_pending = 1 WHERE id = ?`, petID)
	return err
}

// SpendPetJoy takes cost joy for a treat or play under the New rules, only
// if the animal has at least minJoy and no free pick waiting. The kid has
// used treats, so the "Treats unlocked!" notice goes too. It reports
// whether it did.
func (s *Store) SpendPetJoy(ctx context.Context, userID int64, cost, minJoy int) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE pets SET joy = MAX(0, joy - ?), treats_unlocked = 0 WHERE user_id = ? AND joy >= ? AND joy >= ? AND joy_pick_pending = 0`,
		cost, userID, minJoy, cost)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// ClearPetTreatsUnlocked takes down the person's "Treats unlocked!" notice
// (they've seen it). It reports whether there was one.
func (s *Store) ClearPetTreatsUnlocked(ctx context.Context, userID int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE pets SET treats_unlocked = 0 WHERE user_id = ? AND treats_unlocked = 1`, userID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// RemovePetJoyAccessory takes an expired free accessory away. If the animal
// is wearing it, it goes back to back (when it still owns that) or nothing.
func (s *Store) RemovePetJoyAccessory(ctx context.Context, petID int64, item, back string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM pet_items WHERE pet_id = ? AND item = ?`, petID, item); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE pets SET accessory = CASE
			WHEN EXISTS (SELECT 1 FROM pet_items WHERE pet_id = ? AND item = ?) THEN ? ELSE '' END
		 WHERE id = ? AND accessory = ?`, petID, back, back, petID, item); err != nil {
		return err
	}
	return tx.Commit()
}

// RestorePetLookIf puts the animal's species and coat back to species,
// color, but only while it is still wantSpecies (and, if wantColor isn't
// "", that coat): a look bought since is left alone. It reports whether it
// changed anything.
func (s *Store) RestorePetLookIf(ctx context.Context, petID int64, species, color, wantSpecies, wantColor string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE pets SET species = ?, color = ? WHERE id = ? AND species = ? AND (? = '' OR color = ?)`,
		species, color, petID, wantSpecies, wantColor, wantColor)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// RestorePetSpriteIf puts back the picture an expired free character or
// picture replaced (look; an empty Sprite is the drawn animal), but only
// while the animal still shows that free item: the picture id itself
// (sprite) or, for a character, sprite_character. It returns the picture id
// it took off, for the caller to delete, and whether it changed anything.
func (s *Store) RestorePetSpriteIf(ctx context.Context, petID int64, sprite, character string, look model.PetLook) (string, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()
	var cur, curChar string
	if err := tx.QueryRowContext(ctx, `SELECT sprite, sprite_character FROM pets WHERE id = ?`, petID).Scan(&cur, &curChar); err != nil {
		if err == sql.ErrNoRows {
			return "", false, nil
		}
		return "", false, err
	}
	if cur == "" || (sprite != "" && cur != sprite) || (character != "" && curChar != character) {
		return "", false, nil
	}
	approved := look.SpriteApproved || look.Character != ""
	if _, err := tx.ExecContext(ctx,
		`UPDATE pets SET sprite = ?, sprite_frames = ?, sprite_approved = ?, sprite_character = ? WHERE id = ?`,
		look.Sprite, max(look.SpriteFrames, 1), look.Sprite != "" && approved, look.Character, petID); err != nil {
		return "", false, err
	}
	return cur, true, tx.Commit()
}

// FCFSGroupCompletionIDs lists the live completions of a first-come group
// on a date (before the group is unchecked, so their pet grants can be
// taken back).
func (s *Store) FCFSGroupCompletionIDs(ctx context.Context, groupID, date string) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT cc.id FROM chore_completions cc JOIN chore_schedules cs ON cs.id = cc.chore_schedule_id
		 WHERE cs.fcfs_group_id = ? AND cc.completion_date = ? AND cc.uncompleted_at IS NULL`, groupID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// PetImageInUse reports whether a pet picture is still needed: the animal
// shows it, or a free joy item that hasn't gone back yet would restore it
// when it expires (a forever item never restores anything, and only a
// character or picture item puts a picture back).
func (s *Store) PetImageInUse(ctx context.Context, petID int64, id string) (bool, error) {
	var used bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM pets WHERE id = ? AND sprite = ?)
		     OR EXISTS (SELECT 1 FROM pet_joy_items WHERE pet_id = ? AND reverted_at IS NULL AND expires_at IS NOT NULL
		                AND kind IN ('character', 'picture') AND json_extract(replaced, '$.sprite') = ?)`, petID, id, petID, id).Scan(&used)
	return used, err
}
