-- AI-written (or bundled fallback) text for the wall page: one row per kind
-- per day. kind: summary, coach (subject = user id), word, fun.
CREATE TABLE wall_daily (
    kind       TEXT NOT NULL,
    subject    TEXT NOT NULL DEFAULT '',
    day        TEXT NOT NULL,
    payload    TEXT NOT NULL,
    source     TEXT NOT NULL DEFAULT 'ai',
    tokens     INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (kind, subject, day)
);

-- Words, jokes and riddles already shown, so none repeats.
CREATE TABLE wall_history (
    kind    TEXT NOT NULL,
    item    TEXT NOT NULL,
    used_on TEXT NOT NULL,
    PRIMARY KEY (kind, item)
);
