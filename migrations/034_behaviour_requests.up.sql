-- Whether a person sees the behaviour list on their own screens and can ask
-- a parent for one. Off by default; set on the person (Manage -> People).
ALTER TABLE users ADD COLUMN behaviours_visible INTEGER NOT NULL DEFAULT 0;

-- A person's request for a behaviour, waiting for a parent. name and points
-- are copied when asked, so editing or deleting the behaviour doesn't change
-- what was requested. Points move only on approval; transaction_id is that
-- ledger row.
CREATE TABLE behaviour_requests (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id        INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    behaviour_id   INTEGER REFERENCES behaviours(id) ON DELETE SET NULL,
    name           TEXT    NOT NULL,
    points         INTEGER NOT NULL CHECK (points != 0),
    status         TEXT    NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'approved', 'declined')),
    parent_note    TEXT    NOT NULL DEFAULT '',
    decided_by     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    decided_at     DATETIME,
    transaction_id INTEGER REFERENCES point_transactions(id) ON DELETE SET NULL,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_behaviour_requests_user ON behaviour_requests(user_id, status);
CREATE INDEX idx_behaviour_requests_status ON behaviour_requests(status);
