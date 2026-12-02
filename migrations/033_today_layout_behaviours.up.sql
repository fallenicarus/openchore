-- How a person's Today screen lays out their chores: the usual list, a grid
-- of big cards for tablets, or big buttons for little kids. Set by a parent
-- on the person (Manage -> People).
ALTER TABLE users ADD COLUMN today_layout TEXT NOT NULL DEFAULT 'list'
    CHECK (today_layout IN ('list', 'grid', 'big'));

-- Behaviours: a parent-managed list of named behaviours, each worth a fixed
-- number of points (positive for good behaviour, negative for misbehaviour).
-- Applying one writes a point_transactions row with reason 'behaviour',
-- reference_id = behaviours.id and the behaviour's name as the note, so the
-- history still reads correctly after a behaviour is renamed or deleted.
CREATE TABLE behaviours (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT    NOT NULL,
    points     INTEGER NOT NULL CHECK (points != 0),
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Widen point_transactions.reason to accept 'behaviour'. Rebuilding the
-- table would mean DROP TABLE with foreign keys on (reverses_id points at
-- the table itself), so, as in 022, edit the stored definition in place:
-- widening a CHECK doesn't change how rows are stored.
PRAGMA writable_schema = ON;
UPDATE sqlite_schema
   SET sql = replace(sql, '''goal_break''', '''goal_break'', ''behaviour''')
 WHERE type = 'table' AND name = 'point_transactions';
PRAGMA writable_schema = RESET;
