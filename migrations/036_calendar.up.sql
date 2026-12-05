-- Read-only calendar subscriptions (iCal addresses) and their cached events.
-- A person's feed goes with them, so it never turns into a family one.
CREATE TABLE calendar_feeds (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    label TEXT NOT NULL,
    color TEXT NOT NULL,
    user_id INTEGER REFERENCES users(id) ON DELETE CASCADE,
    url TEXT NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 1,
    last_ok_at DATETIME,
    last_error TEXT NOT NULL DEFAULT ''
);

CREATE TABLE calendar_events (
    feed_id INTEGER NOT NULL REFERENCES calendar_feeds(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    all_day INTEGER NOT NULL,
    start_at DATETIME,
    end_at DATETIME,
    start_date TEXT NOT NULL,
    end_date TEXT NOT NULL
);
CREATE INDEX calendar_events_feed ON calendar_events(feed_id);

-- Whose own screen shows the calendar. No row: parents yes, children no.
CREATE TABLE calendar_viewers (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    visible INTEGER NOT NULL
);
