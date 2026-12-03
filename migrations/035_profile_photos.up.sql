-- A picture a parent set for a person (a path under /uploads/avatars/).
-- avatar_url stays the picture on show: the person can switch to a generated
-- style and back without the photo being lost.
ALTER TABLE users ADD COLUMN photo_url TEXT NOT NULL DEFAULT '';
