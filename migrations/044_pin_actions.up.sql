-- What a kid's PIN is asked for (comma-separated model.PinFor* keys, ''
-- = nothing) and whether it is made of pictures. Kids who already have a PIN
-- move to the default: only choosing a reward asks for it, and their profile
-- opens with one tap. A parent's PIN always locks the whole profile.
ALTER TABLE users ADD COLUMN pin_for TEXT NOT NULL DEFAULT 'rewards';
ALTER TABLE users ADD COLUMN pin_pictures INTEGER NOT NULL DEFAULT 0;
