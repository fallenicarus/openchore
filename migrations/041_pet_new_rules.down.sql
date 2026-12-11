ALTER TABLE pets DROP COLUMN treats_unlocked;
ALTER TABLE pets DROP COLUMN joy_pick_pending;
DROP INDEX IF EXISTS idx_pet_joy_items_due;
DROP INDEX IF EXISTS idx_pet_joy_items_pet;
DROP TABLE IF EXISTS pet_joy_items;
DROP INDEX IF EXISTS idx_pet_completion_grants_pet;
DROP TABLE IF EXISTS pet_completion_grants;
DELETE FROM app_settings WHERE key IN ('pets_ruleset', 'pets_new_rules');
