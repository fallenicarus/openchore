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

// SetWallPrefs saves the choices that are given and leaves the other as it was.
func (s *Store) SetWallPrefs(ctx context.Context, userID int64, showOnWall, showExtras *bool) (model.WallPrefs, error) {
	cur, err := s.GetWallPrefs(ctx, userID)
	if err != nil {
		return cur, err
	}
	if showOnWall != nil {
		cur.ShowOnWall = *showOnWall
	}
	if showExtras != nil {
		cur.ShowExtras = *showExtras
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO wall_prefs (user_id, show_on_wall, show_extras) VALUES (?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET show_on_wall = excluded.show_on_wall, show_extras = excluded.show_extras`,
		userID, cur.ShowOnWall, cur.ShowExtras)
	return cur, err
}
