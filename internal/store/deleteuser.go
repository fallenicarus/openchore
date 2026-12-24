package store

import (
	"context"

	"github.com/liftedkilt/openchore/internal/model"
)

// DeleteUser removes a person with their chore assignments, points and reward
// history. What others still rely on stays: chores and rewards they created
// are handed to heirID, and a chore they did on someone else's list still
// counts as done there, as an excused one so it can't pay out. Their own
// self-added chores go with them. Tables that cascade from users aren't
// listed here.
func (s *Store) DeleteUser(ctx context.Context, id, heirID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	const onOthers = ` completed_by = ? AND chore_schedule_id IN (SELECT id FROM chore_schedules WHERE assigned_to != ?)`
	steps := []struct {
		query string
		args  []any
	}{
		{`UPDATE chore_completions SET status = ?, completed_by = (SELECT assigned_to FROM chore_schedules WHERE id = chore_schedule_id)
		   WHERE status IN (?, ?) AND uncompleted_at IS NULL AND` + onOthers,
			[]any{model.StatusExcused, model.StatusApproved, model.StatusExcused, id, id}},
		{`DELETE FROM chore_completions WHERE completed_by = ?`, []any{id}},
		{`UPDATE chore_completions SET approved_by = NULL WHERE approved_by = ?`, []any{id}},
		{`DELETE FROM chore_schedules WHERE assigned_to = ?`, []any{id}},
		{`DELETE FROM chores WHERE created_by = ? AND source = ?
		   AND NOT EXISTS (SELECT 1 FROM chore_schedules cs WHERE cs.chore_id = chores.id)`,
			[]any{id, model.ChoreSourceSelf}},
		{`UPDATE chores SET created_by = ? WHERE created_by = ?`, []any{heirID, id}},
		{`UPDATE rewards SET created_by = ? WHERE created_by = ?`, []any{heirID, id}},
		{`DELETE FROM reward_redemptions WHERE user_id = ?`, []any{id}},
		{`UPDATE shared_commitment_pools SET redeemed_by_user_id = NULL WHERE redeemed_by_user_id = ?`, []any{id}},
		{`DELETE FROM users WHERE id = ?`, []any{id}},
		// A family goal only they were saving for is closed.
		{`UPDATE shared_commitment_pools SET status = ?, cancelled_at = CURRENT_TIMESTAMP
		   WHERE status = ? AND NOT EXISTS (
		     SELECT 1 FROM reward_commitments rc WHERE rc.shared_pool_id = shared_commitment_pools.id AND rc.status = ?)`,
			[]any{model.CommitmentCancelled, model.CommitmentActive, model.CommitmentActive}},
	}
	for _, st := range steps {
		if _, err := tx.ExecContext(ctx, st.query, st.args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
