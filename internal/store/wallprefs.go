package store

import (
	"context"
	"database/sql"

	"github.com/liftedkilt/openchore/internal/model"
)

// ListWallPrefs is everyone's wall choices, defaults filled in.
func (s *Store) ListWallPrefs(ctx context.Context) ([]model.WallPrefs, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, COALESCE(p.show_on_wall, 1), COALESCE(p.show_extras, 0)
		FROM users u LEFT JOIN wall_prefs p ON p.user_id = u.id
		ORDER BY u.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.WallPrefs{}
	for rows.Next() {
		var p model.WallPrefs
		if err := rows.Scan(&p.UserID, &p.ShowOnWall, &p.ShowExtras); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetWallPrefs is one person's wall choices, or the defaults for someone unset.
func (s *Store) GetWallPrefs(ctx context.Context, userID int64) (model.WallPrefs, error) {
	p := model.WallPrefs{UserID: userID, ShowOnWall: true}
	err := s.db.QueryRowContext(ctx,
		`SELECT show_on_wall, show_extras FROM wall_prefs WHERE user_id = ?`, userID).Scan(&p.ShowOnWall, &p.ShowExtras)
	if err == sql.ErrNoRows {
		return p, nil
	}
	return p, err
}

// HiddenWallPeople are the people switched off the wall's chore list.
func (s *Store) HiddenWallPeople(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id FROM wall_prefs WHERE show_on_wall = 0 ORDER BY user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SetWallPrefs saves the choices that are given and leaves the other as it was,
// in one statement so two changes made at once can't undo each other.
func (s *Store) SetWallPrefs(ctx context.Context, userID int64, showOnWall, showExtras *bool) (model.WallPrefs, error) {
	p := model.WallPrefs{UserID: userID}
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO wall_prefs (user_id, show_on_wall, show_extras) VALUES (?, COALESCE(?, 1), COALESCE(?, 0))
		ON CONFLICT(user_id) DO UPDATE SET
			show_on_wall = COALESCE(?, show_on_wall),
			show_extras = COALESCE(?, show_extras)
		RETURNING show_on_wall, show_extras`,
		userID, nullBool(showOnWall), nullBool(showExtras), nullBool(showOnWall), nullBool(showExtras),
	).Scan(&p.ShowOnWall, &p.ShowExtras)
	return p, err
}

// nullBool is a *bool as a SQL value: NULL when not given.
func nullBool(b *bool) sql.NullBool {
	if b == nil {
		return sql.NullBool{}
	}
	return sql.NullBool{Bool: *b, Valid: true}
}
