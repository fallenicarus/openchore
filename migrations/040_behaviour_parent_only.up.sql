-- A behaviour only a parent can give: kids still see it on their list but
-- can't ask for it.
ALTER TABLE behaviours ADD COLUMN parent_only INTEGER NOT NULL DEFAULT 0;
