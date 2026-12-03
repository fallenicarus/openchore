UPDATE users SET avatar_url = '' WHERE avatar_url LIKE '/uploads/avatars/%';
ALTER TABLE users DROP COLUMN photo_url;
