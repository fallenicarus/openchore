package store_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/pet"
	"github.com/liftedkilt/openchore/internal/store"
)

func createTestPet(t *testing.T, s *store.Store, userID int64, health, food int) *model.Pet {
	t.Helper()
	p := &model.Pet{UserID: userID, Name: "Daisy", Species: "cow", Health: health, Fullness: food, Joy: 50, LastDayChecked: "2026-12-01"}
	if err := s.CreatePet(context.Background(), p); err != nil {
		t.Fatalf("CreatePet: %v", err)
	}
	return p
}

// With nothing stored the farm is Classic with the New defaults; a saved
// partial or broken value never leaves a hole.
func TestPetRulesDefaultsAndSave(t *testing.T) {
	s, db := setupStoreWithDB(t)
	ctx := context.Background()
	r := pet.Rules(ctx, s)
	if r.IsNew() || r.Ruleset != model.PetRulesetClassic {
		t.Fatalf("default ruleset = %q, want classic", r.Ruleset)
	}
	d := model.DefaultPetNewRules()
	if r.NewRules.FullDayHealth != 15 || r.NewRules.ComebackMultiplier != 2 || r.NewRules.ComebackBelow != 40 ||
		r.NewRules.StarveHealth != 5 || r.NewRules.FullDayFood != 20 || r.NewRules.NightlyFoodDrop != 10 ||
		r.NewRules.JoyPositiveDay != 20 || r.NewRules.JoyNegativeDay != 20 || r.NewRules.JoyNeutralDay != 5 ||
		r.NewRules.JoyResetAfterPick != 40 || r.NewRules.TreatPlayUnlockJoy != 80 || r.NewRules.TreatPlayCost != 10 ||
		r.NewRules.JoyItemDays != 0 || len(r.NewRules.FreeJoyItems) != 5 {
		t.Fatalf("defaults = %+v", r.NewRules)
	}
	if msg := d.Validate(); msg != "" {
		t.Fatalf("defaults don't validate: %s", msg)
	}

	nr := d
	nr.FullDayHealth = 25
	nr.FreeJoyItems = []string{model.PetJoyHats, model.PetJoyPicture}
	if err := s.SetPetRules(ctx, model.PetRulesetNew, &nr); err != nil {
		t.Fatal(err)
	}
	r = pet.Rules(ctx, s)
	if !r.IsNew() || r.NewRules.FullDayHealth != 25 || len(r.NewRules.FreeJoyItems) != 2 {
		t.Fatalf("after save: %+v", r)
	}
	// Switching back keeps the tunables.
	if err := s.SetPetRules(ctx, model.PetRulesetClassic, nil); err != nil {
		t.Fatal(err)
	}
	if r = pet.Rules(ctx, s); r.IsNew() || r.NewRules.FullDayHealth != 25 {
		t.Fatalf("after switch back: %+v", r)
	}

	// A stored value missing a field gets that field's default; an invalid
	// one falls back to all defaults; an unknown ruleset reads as classic.
	mustExec(t, db, `UPDATE app_settings SET value = '{"full_day_health": 30}' WHERE key = 'pets_new_rules'`)
	if r = pet.Rules(ctx, s); r.NewRules.FullDayHealth != 30 || r.NewRules.FullDayFood != 20 {
		t.Fatalf("partial: %+v", r.NewRules)
	}
	mustExec(t, db, `UPDATE app_settings SET value = '{"full_day_health": 900}' WHERE key = 'pets_new_rules'`)
	if r = pet.Rules(ctx, s); r.NewRules.FullDayHealth != 15 {
		t.Fatalf("invalid not replaced by defaults: %+v", r.NewRules)
	}
	mustExec(t, db, `UPDATE app_settings SET value = 'bogus' WHERE key = 'pets_ruleset'`)
	if r = pet.Rules(ctx, s); r.Ruleset != model.PetRulesetClassic {
		t.Fatalf("unknown ruleset read as %q", r.Ruleset)
	}
}

func TestPetNewRulesValidate(t *testing.T) {
	bad := []func(r *model.PetNewRules){
		func(r *model.PetNewRules) { r.FullDayHealth = -1 },
		func(r *model.PetNewRules) { r.ComebackMultiplier = 0 },
		func(r *model.PetNewRules) { r.ComebackMultiplier = 6 },
		func(r *model.PetNewRules) { r.JoyResetAfterPick = 100 },
		func(r *model.PetNewRules) { r.TreatPlayUnlockJoy = 101 },
		func(r *model.PetNewRules) { r.JoyItemDays = model.MaxPetJoyItemDays + 1 },
		func(r *model.PetNewRules) { r.FreeJoyItems = nil },
		func(r *model.PetNewRules) { r.FreeJoyItems = []string{"rocket"} },
		func(r *model.PetNewRules) { r.FreeJoyItems = []string{"hats", "hats"} },
	}
	for i, f := range bad {
		r := model.DefaultPetNewRules()
		f(&r)
		if r.Validate() == "" {
			t.Errorf("case %d: %+v validated", i, r)
		}
	}
	ok := model.DefaultPetNewRules()
	ok.FreeJoyItems = append([]string{}, model.PetJoyChoices...)
	ok.JoyItemDays = 7
	if msg := ok.Validate(); msg != "" {
		t.Fatalf("all choices: %s", msg)
	}
}

// A completion's grant is applied once, records what was really applied
// after clamping, and reverses exactly that much, once.
// liveCompletions inserts completions with the given ids (approved, today)
// for the grant tests: a grant only goes to a live completion.
func liveCompletions(t *testing.T, s *store.Store, db *sql.DB, userID int64, ids ...int64) {
	t.Helper()
	chore := createTestChore(t, s, "Chore", 5, userID)
	sched := createTestSchedule(t, s, chore.ID, userID, 1)
	for _, id := range ids {
		if _, err := db.Exec(`INSERT INTO chore_completions (id, chore_schedule_id, completed_by, status, completion_date)
			VALUES (?, ?, ?, 'approved', ?)`, id, sched.ID, userID, time.Now().Format(model.DateFormat)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPetGrantApplyRevert(t *testing.T) {
	s, db := setupStoreWithDB(t)
	ctx := context.Background()
	kid := createTestUser(t, s, "Kid", "child")
	p := createTestPet(t, s, kid.ID, 90, 50)
	liveCompletions(t, s, db, kid.ID, 101, 102, 103)

	g, applied, err := s.ApplyPetGrant(ctx, 101, kid.ID, 15, 20, 15, 20)
	if err != nil || !applied {
		t.Fatalf("apply: %v %v", applied, err)
	}
	if g.HealthDelta != 10 || g.FoodDelta != 20 || g.PetID != p.ID || g.CompletionID != 101 {
		t.Fatalf("grant = %+v, want health +10 (clamped), food +20", g)
	}
	got, _ := s.GetPetForUser(ctx, kid.ID)
	if got.Health != 100 || got.Fullness != 70 {
		t.Fatalf("pet after apply = %d/%d", got.Health, got.Fullness)
	}
	// Idempotent.
	g2, applied, err := s.ApplyPetGrant(ctx, 101, kid.ID, 15, 20, 15, 20)
	if err != nil || applied || g2.ID != g.ID {
		t.Fatalf("second apply: %+v %v %v", g2, applied, err)
	}
	if got, _ = s.GetPetForUser(ctx, kid.ID); got.Health != 100 || got.Fullness != 70 {
		t.Fatalf("second apply changed pet: %d/%d", got.Health, got.Fullness)
	}
	if gg, _ := s.GetPetGrant(ctx, 101); gg == nil || gg.HealthDelta != 10 {
		t.Fatalf("get: %+v", gg)
	}

	r, err := s.RevertPetGrant(ctx, 101)
	if err != nil || r == nil || r.HealthDelta != 10 {
		t.Fatalf("revert: %+v %v", r, err)
	}
	if got, _ = s.GetPetForUser(ctx, kid.ID); got.Health != 90 || got.Fullness != 50 {
		t.Fatalf("pet after revert = %d/%d, want 90/50", got.Health, got.Fullness)
	}
	if r, err = s.RevertPetGrant(ctx, 101); err != nil || r != nil {
		t.Fatalf("second revert: %+v %v", r, err)
	}
	if got, _ = s.GetPetForUser(ctx, kid.ID); got.Health != 90 {
		t.Fatalf("second revert changed pet: %d", got.Health)
	}

	// No animal: nothing recorded.
	other := createTestUser(t, s, "Other", "child")
	if g, applied, err = s.ApplyPetGrant(ctx, 102, other.ID, 15, 20, 15, 20); err != nil || applied || g != nil {
		t.Fatalf("no pet: %+v %v %v", g, applied, err)
	}
	// Delete forgets without touching the animal.
	if _, _, err := s.ApplyPetGrant(ctx, 103, kid.ID, 5, 0, 5, 0); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.DeletePetGrant(ctx, 103); err != nil || !ok {
		t.Fatalf("delete: %v %v", ok, err)
	}
	if got, _ = s.GetPetForUser(ctx, kid.ID); got.Health != 95 {
		t.Fatalf("delete touched pet: %d", got.Health)
	}

	// A completion un-ticked or turned down before the grant got there
	// gives nothing (an un-tick or rejection racing the tick wins).
	liveCompletions(t, s, db, kid.ID, 104, 105)
	db.Exec(`UPDATE chore_completions SET uncompleted_at = CURRENT_TIMESTAMP WHERE id = 104`)
	db.Exec(`UPDATE chore_completions SET status = 'rejected' WHERE id = 105`)
	for _, id := range []int64{104, 105, 999} {
		if g, applied, err := s.ApplyPetGrant(ctx, id, kid.ID, 5, 5, 5, 5); err != nil || applied || g != nil {
			t.Fatalf("completion %d not live: %+v %v %v", id, g, applied, err)
		}
	}
	if got, _ = s.GetPetForUser(ctx, kid.ID); got.Health != 95 {
		t.Fatalf("dead completion changed pet: %d", got.Health)
	}
}

func TestPetJoyItems(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()
	kid := createTestUser(t, s, "Kid", "child")
	p := createTestPet(t, s, kid.ID, 80, 70)
	now := time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC)

	if err := s.SetPetJoyPickPending(ctx, p.ID, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetPetForUser(ctx, kid.ID); !got.JoyPickPending {
		t.Fatal("joy pick not pending")
	}

	exp := now.Add(24 * time.Hour)
	hat := &model.PetJoyItem{PetID: p.ID, Kind: model.PetJoyKindAccessory, Item: "straw_hat",
		Replaced: model.PetLook{Accessory: "bow"}, PickedAt: now, ExpiresAt: &exp}
	coat := &model.PetJoyItem{PetID: p.ID, Kind: model.PetJoyKindCoat, Item: "jersey",
		Replaced: model.PetLook{Species: "cow", Color: "holstein"}, PickedAt: now}
	for _, it := range []*model.PetJoyItem{hat, coat} {
		if err := s.AddPetJoyItem(ctx, it); err != nil || it.ID == 0 {
			t.Fatalf("add: %v", err)
		}
	}
	if err := s.AddPetJoyItem(ctx, &model.PetJoyItem{PetID: p.ID, Kind: "rocket"}); err == nil {
		t.Fatal("bad kind accepted")
	}

	items, err := s.ListPetJoyItems(ctx, p.ID)
	if err != nil || len(items) != 2 {
		t.Fatalf("list: %v %v", items, err)
	}
	if items[0].Replaced.Accessory != "bow" || items[0].ExpiresAt == nil || items[1].ExpiresAt != nil {
		t.Fatalf("list contents: %+v", items)
	}

	if due, _ := s.ListDuePetJoyItems(ctx, now.Add(23*time.Hour)); len(due) != 0 {
		t.Fatalf("due early: %+v", due)
	}
	due, err := s.ListDuePetJoyItems(ctx, now.Add(24*time.Hour))
	if err != nil || len(due) != 1 || due[0].ID != hat.ID {
		t.Fatalf("due: %+v %v", due, err)
	}
	if ok, err := s.MarkPetJoyItemReverted(ctx, hat.ID, now.Add(25*time.Hour)); err != nil || !ok {
		t.Fatalf("revert: %v %v", ok, err)
	}
	if ok, _ := s.MarkPetJoyItemReverted(ctx, hat.ID, now.Add(26*time.Hour)); ok {
		t.Fatal("reverted twice")
	}
	if due, _ = s.ListDuePetJoyItems(ctx, now.Add(48*time.Hour)); len(due) != 0 {
		t.Fatalf("reverted item still due: %+v", due)
	}
	if items, _ = s.ListPetJoyItems(ctx, p.ID); len(items) != 1 || items[0].ID != coat.ID {
		t.Fatalf("active after revert: %+v", items)
	}

	// Records go with the animal.
	if err := s.DeletePetForUser(ctx, kid.ID); err != nil {
		t.Fatal(err)
	}
	if items, _ = s.ListPetJoyItems(ctx, p.ID); len(items) != 0 {
		t.Fatalf("items outlived pet: %+v", items)
	}
}
