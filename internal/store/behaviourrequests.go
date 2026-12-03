package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/liftedkilt/openchore/internal/model"
)

var (
	// ErrTooManyRequests: the person already has the most requests allowed waiting.
	ErrTooManyRequests = errors.New("too many requests are already waiting")
	// ErrRequestNotPending: no such request, or it was already decided.
	ErrRequestNotPending = errors.New("that request is no longer waiting")
)

const behaviourRequestSelect = `SELECT br.id, br.user_id, br.behaviour_id, br.name, br.points, br.status,
	       br.parent_note, br.created_at, br.decided_at, b.points,
	       EXISTS (SELECT 1 FROM point_transactions r WHERE r.reverses_id = br.transaction_id)
	  FROM behaviour_requests br
	  LEFT JOIN behaviours b ON b.id = br.behaviour_id `

func (s *Store) queryBehaviourRequests(ctx context.Context, tail string, args ...any) ([]model.BehaviourRequest, error) {
	rows, err := s.db.QueryContext(ctx, behaviourRequestSelect+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.BehaviourRequest{}
	for rows.Next() {
		var r model.BehaviourRequest
		if err := rows.Scan(&r.ID, &r.UserID, &r.BehaviourID, &r.Name, &r.Points, &r.Status,
			&r.ParentNote, &r.CreatedAt, &r.DecidedAt, &r.CurrentPoints, &r.Undone); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetBehaviourRequest returns one request, or nil if there is none.
func (s *Store) GetBehaviourRequest(ctx context.Context, id int64) (*model.BehaviourRequest, error) {
	list, err := s.queryBehaviourRequests(ctx, `WHERE br.id = ?`, id)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// ListPendingBehaviourRequests returns everyone's waiting requests, oldest first.
func (s *Store) ListPendingBehaviourRequests(ctx context.Context) ([]model.BehaviourRequest, error) {
	return s.queryBehaviourRequests(ctx, `WHERE br.status = ? ORDER BY br.id`, model.RequestPending)
}

// ListUserBehaviourRequests returns a person's waiting requests and the ones
// decided in the last model.RecentRequestDays days, newest first.
func (s *Store) ListUserBehaviourRequests(ctx context.Context, userID int64) ([]model.BehaviourRequest, error) {
	return s.queryBehaviourRequests(ctx,
		`WHERE br.user_id = ? AND (br.status = ? OR br.decided_at >= datetime('now', ?))
		 ORDER BY br.id DESC`,
		userID, model.RequestPending, fmt.Sprintf("-%d days", model.RecentRequestDays))
}

// CreateBehaviourRequest files a request for b, copying its name and points.
// The cap is checked in the same statement, so quick taps can't pass it.
func (s *Store) CreateBehaviourRequest(ctx context.Context, userID int64, b *model.Behaviour) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO behaviour_requests (user_id, behaviour_id, name, points)
		 SELECT ?, ?, ?, ?
		  WHERE (SELECT COUNT(*) FROM behaviour_requests WHERE user_id = ? AND status = ?) < ?`,
		userID, b.ID, b.Name, b.Points, userID, model.RequestPending, model.MaxPendingBehaviourRequests)
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return 0, err
	} else if n == 0 {
		return 0, ErrTooManyRequests
	}
	return res.LastInsertId()
}

// CancelBehaviourRequest removes a person's own waiting request.
func (s *Store) CancelBehaviourRequest(ctx context.Context, userID, id int64) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM behaviour_requests WHERE id = ? AND user_id = ? AND status = ?`,
		id, userID, model.RequestPending)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrRequestNotPending
	}
	return nil
}

// DecideBehaviourRequest approves or declines a waiting request. Approving
// writes the ledger row in the same transaction, so a request pays once.
// decidedBy is 0 for an API token. The parent's note stays on the request:
// points history is readable without signing in.
func (s *Store) DecideBehaviourRequest(ctx context.Context, id, decidedBy int64, approve bool, note string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	status := model.RequestDeclined
	if approve {
		status = model.RequestApproved
	}
	by := sql.NullInt64{Int64: decidedBy, Valid: decidedBy != 0}
	res, err := tx.ExecContext(ctx,
		`UPDATE behaviour_requests SET status = ?, parent_note = ?, decided_by = ?, decided_at = CURRENT_TIMESTAMP
		  WHERE id = ? AND status = ?`, status, note, by, id, model.RequestPending)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrRequestNotPending
	}
	if approve {
		res, err = tx.ExecContext(ctx,
			`INSERT INTO point_transactions (user_id, amount, reason, reference_id, note)
			 SELECT user_id, points, ?, behaviour_id, name FROM behaviour_requests WHERE id = ?`,
			model.ReasonBehaviour, id)
		if err != nil {
			return err
		}
		txnID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE behaviour_requests SET transaction_id = ? WHERE id = ?`, txnID, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
