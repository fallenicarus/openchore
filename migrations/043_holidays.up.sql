-- Holiday mode: on Monday to Friday inside a holiday, the people it covers get
-- the chosen weekend day's weekly chores instead of that weekday's own.
-- The holiday that applied to a finished day stays on record, so streaks and
-- the leaderboard can be recounted later.
CREATE TABLE holidays (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    start_date TEXT NOT NULL,
    end_date TEXT NOT NULL,
    use_day TEXT NOT NULL DEFAULT 'saturday' CHECK (use_day IN ('saturday', 'sunday')),
    no_penalties INTEGER NOT NULL DEFAULT 1,
    -- Apart from holiday_users: "nobody listed" must never mean everyone.
    everyone INTEGER NOT NULL DEFAULT 1,
    -- Called off on the day it started. It changes nothing any more, but
    -- chores ticked under it that day still show.
    cancelled INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (end_date >= start_date)
);

CREATE TABLE holiday_users (
    holiday_id INTEGER NOT NULL REFERENCES holidays(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (holiday_id, user_id)
);

-- Weekend-only chores that shouldn't repeat on the holiday's weekdays.
CREATE TABLE holiday_skipped_chores (
    holiday_id INTEGER NOT NULL REFERENCES holidays(id) ON DELETE CASCADE,
    chore_id INTEGER NOT NULL REFERENCES chores(id) ON DELETE CASCADE,
    PRIMARY KEY (holiday_id, chore_id)
);
