-- Farm pets "New" ruleset (docs/pets.md). The ruleset switch and its
-- tunables live in app_settings (pets_ruleset, pets_new_rules); nothing here
-- changes how the Classic rules behave.

-- Health and food a chore completion gave an animal under the New rules,
-- exactly as applied (after clamping), so un-ticking, a rejection or an undo
-- can take back precisely that much, once. base_health / base_food are the
-- chore's part of the full day before the comeback multiplier and clamping,
-- so later shares that day can't take the total past the setting.
-- completion_id is not a foreign
-- key on purpose: un-ticking deletes the completion, and the grant has to
-- outlive it long enough to be reversed.
CREATE TABLE pet_completion_grants (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    completion_id INTEGER NOT NULL UNIQUE,
    pet_id        INTEGER NOT NULL REFERENCES pets(id) ON DELETE CASCADE,
    user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    health_delta  INTEGER NOT NULL DEFAULT 0,
    food_delta    INTEGER NOT NULL DEFAULT 0,
    base_health   INTEGER NOT NULL DEFAULT 0,
    base_food     INTEGER NOT NULL DEFAULT 0,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_pet_completion_grants_pet ON pet_completion_grants(pet_id);

-- Free items picked when joy reached 100. They can expire: replaced holds
-- the animal's look before the pick (JSON, model.PetLook) so it can be put
-- back. Items bought with points are never recorded here and never expire.
CREATE TABLE pet_joy_items (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    pet_id      INTEGER NOT NULL REFERENCES pets(id) ON DELETE CASCADE,
    kind        TEXT    NOT NULL CHECK (kind IN ('accessory', 'coat', 'character', 'animal', 'picture')),
    item        TEXT    NOT NULL DEFAULT '',
    replaced    TEXT    NOT NULL DEFAULT '{}',
    picked_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at  DATETIME,          -- NULL = keeps it forever
    reverted_at DATETIME           -- set once it has expired and been put back
);
CREATE INDEX idx_pet_joy_items_pet ON pet_joy_items(pet_id);
CREATE INDEX idx_pet_joy_items_due ON pet_joy_items(expires_at)
    WHERE expires_at IS NOT NULL AND reverted_at IS NULL;

-- Joy reached 100 and the owner hasn't picked their free item yet.
ALTER TABLE pets ADD COLUMN joy_pick_pending INTEGER NOT NULL DEFAULT 0;

-- Joy crossed up to the treat/play unlock line and the owner hasn't seen
-- the "Treats unlocked!" notice yet.
ALTER TABLE pets ADD COLUMN treats_unlocked INTEGER NOT NULL DEFAULT 0;
