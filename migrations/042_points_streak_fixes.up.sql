-- Remember that a chore was ticked after its due time, so un-ticking and
-- re-ticking it, approving it later or finishing the Must dos afterwards
-- can't turn it into full points.
ALTER TABLE chore_completions ADD COLUMN late_tick INTEGER NOT NULL DEFAULT 0;

-- Completions from before this: the ones charged a late penalty, and the
-- ones recorded on the day after the due time that earned nothing.
UPDATE chore_completions SET late_tick = 1
 WHERE id IN (SELECT reference_id FROM point_transactions
               WHERE reason = 'expiry_penalty' AND reference_id IS NOT NULL);
UPDATE chore_completions SET late_tick = 1
 WHERE status IN ('approved', 'pending')
   AND date(completed_at, 'localtime') = date(completion_date)
   AND EXISTS (SELECT 1 FROM chore_schedules cs
                WHERE cs.id = chore_completions.chore_schedule_id
                  AND cs.due_by IS NOT NULL AND cs.due_by != ''
                  AND strftime('%H:%M', chore_completions.completed_at, 'localtime') > cs.due_by)
   AND NOT EXISTS (SELECT 1 FROM point_transactions pt
                    WHERE pt.reason = 'chore_complete' AND pt.reference_id = chore_completions.id);

-- Which savings goal a redemption was paid from (NULL: bought directly), so
-- undoing it can't reopen another goal for the same reward. Redeeming writes
-- the goal's goal_break row and the reward_redeem row one after the other.
ALTER TABLE reward_redemptions ADD COLUMN commitment_id INTEGER;
UPDATE reward_redemptions SET commitment_id = (
    SELECT g.reference_id
      FROM point_transactions p
      JOIN point_transactions g ON g.id = p.id - 1
     WHERE p.reason = 'reward_redeem' AND p.reference_id = reward_redemptions.id
       AND g.reason = 'goal_break' AND g.user_id = p.user_id
       AND g.note IN ('redeemed via commitment', 'redeemed via family goal'));

-- Streak milestones pay from here on; nothing for days before this one.
INSERT OR IGNORE INTO app_settings (key, value) VALUES ('streak_bonus_from', date('now', 'localtime'));
