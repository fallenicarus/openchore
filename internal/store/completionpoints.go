package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

// TopUpCompletion brings a completion's points up to what it is due: it
// credits what is missing up to pts, and records the late penalty if it was
// never charged. It never takes anything away and can be repeated safely.
func (s *Store) TopUpCompletion(ctx context.Context, completionID int64, pts, expiryPenalty int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.topUpCompletionTx(ctx, tx, completionID, pts, expiryPenalty); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) topUpCompletionTx(ctx context.Context, tx *sql.Tx, completionID int64, pts, expiryPenalty int) error {
	var userID int64
	var credited int
	var penalised bool
	// A penalty a parent undid still counts as charged.
	if err := tx.QueryRowContext(ctx,
		`SELECT cc.completed_by,
		        (SELECT COALESCE(SUM(amount), 0) FROM point_transactions WHERE reference_id = cc.id AND reason = ?),
		        EXISTS (SELECT 1 FROM point_transactions WHERE reference_id = cc.id AND reason = ?)
		 FROM chore_completions cc WHERE cc.id = ?`,
		model.ReasonChoreComplete, model.ReasonExpiryPenalty, completionID).Scan(&userID, &credited, &penalised); err != nil {
		return err
	}
	if delta := pts - credited; delta > 0 {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO point_transactions (user_id, amount, reason, reference_id, note) VALUES (?, ?, ?, ?, '')`,
			userID, delta, model.ReasonChoreComplete, completionID); err != nil {
			return err
		}
		if err := s.applyAutoContributeTx(ctx, tx, userID, completionID, delta); err != nil {
			return err
		}
	}
	if expiryPenalty > 0 && !penalised {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO point_transactions (user_id, amount, reason, reference_id, note)
			 VALUES (?, ?, ?, ?, 'Late completion penalty')`,
			userID, -expiryPenalty, model.ReasonExpiryPenalty, completionID); err != nil {
			return err
		}
	}
	return nil
}

// TakeBackCompletionCredit takes back the points of a completion that is
// still ticked, because the chores that unlocked them no longer all are. Each
// credit, and each auto-save it made into a goal that is still active, gets a
// linked reversal (reverses_id), which hides both from the history.
// TopUpCompletion pays them again once the gate reopens. Credits from before
// since (if set) are left alone.
func (s *Store) TakeBackCompletionCredit(ctx context.Context, completionID int64, since time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	from := since.UTC().Format(sqlTimeFormat)
	const reverse = `
		INSERT INTO point_transactions (user_id, amount, reason, reference_id, note, reverses_id)
		SELECT pt.user_id, -pt.amount, pt.reason, pt.reference_id, 'Undone', pt.id
		FROM point_transactions pt
		WHERE pt.reverses_id IS NULL AND pt.created_at >= ?
		  AND NOT EXISTS (SELECT 1 FROM point_transactions r WHERE r.reverses_id = pt.id)`
	if _, err := tx.ExecContext(ctx, reverse+` AND pt.reason = ? AND pt.reference_id = ? AND pt.amount > 0`,
		from, model.ReasonChoreComplete, completionID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, reverse+` AND pt.reason = ? AND pt.note = ?
		  AND EXISTS (SELECT 1 FROM reward_commitments rc WHERE rc.id = pt.reference_id AND rc.status = ?)`,
		from, model.ReasonCommitToGoal, fmt.Sprintf("auto:completion:%d", completionID), model.CommitmentActive); err != nil {
		return err
	}
	return tx.Commit()
}

// FCFSGroupAssignees lists everyone a first-come chore is offered to.
func (s *Store) FCFSGroupAssignees(ctx context.Context, groupID string) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT assigned_to FROM chore_schedules WHERE fcfs_group_id = ? ORDER BY assigned_to`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
