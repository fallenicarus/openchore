-- Per-person wall choices. No row means the defaults: listed on the wall
-- (even with no chores), and no word of the day or joke on their own screen.
CREATE TABLE wall_prefs (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    show_on_wall INTEGER NOT NULL DEFAULT 1,
    show_extras INTEGER NOT NULL DEFAULT 0
);
