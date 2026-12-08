-- Per-person daily behaviour target, its bonus, and what the wall shows.
-- No row means: no target, no bonus, nothing on the wall (wall_mode hidden).
-- target and bonus of 0 mean off. include_chores: chore points count toward
-- the target as well as behaviour points. The bonus itself is an ordinary
-- point_transactions row (reason 'behaviour', idempotency key
-- behaviour_bonus:<user>:<date>), so it is paid once a day and shows in history.
CREATE TABLE behaviour_goals (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    target INTEGER NOT NULL DEFAULT 0 CHECK (target >= 0 AND target <= 1000),
    bonus INTEGER NOT NULL DEFAULT 0 CHECK (bonus >= 0 AND bonus <= 1000),
    include_chores INTEGER NOT NULL DEFAULT 0,
    wall_mode TEXT NOT NULL DEFAULT 'hidden' CHECK (wall_mode IN ('net', 'positive', 'hidden'))
);
