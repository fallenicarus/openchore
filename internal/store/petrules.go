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

const petGrantColumns = `id, completion_id, pet_id, user_id, health_delta, food_delta, created_at`

func scanPetGrant(row interface{ Scan(...any) error }) (*model.PetGrant, error) {
	g := &model.PetGrant{}
	if err := row.Scan(&g.ID, &g.CompletionID, &g.PetID, &g.UserID, &g.HealthDelta, &g.FoodDelta, &g.CreatedAt); err != nil {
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
// and records the amounts actually applied (after clamping to 0-100), in one
// transaction. It is idempotent: a completion that already has a grant gets
// that grant back with applied false and the animal is left alone. A person
// with no animal gets nil, false.
func (s *Store) ApplyPetGrant(ctx context.Context, completionID, userID int64, health, food int) (*model.PetGrant, bool, error) {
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
		`INSERT INTO pet_completion_grants (completion_id, pet_id, user_id, health_delta, food_delta)
		 VALUES (?, ?, ?, ?, ?) RETURNING `+petGrantColumns,
		completionID, petID, userID, nh-h, nf-f))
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
