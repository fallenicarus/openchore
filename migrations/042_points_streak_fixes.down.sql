DELETE FROM app_settings WHERE key = 'streak_bonus_from';
ALTER TABLE reward_redemptions DROP COLUMN commitment_id;
ALTER TABLE chore_completions DROP COLUMN late_tick;
