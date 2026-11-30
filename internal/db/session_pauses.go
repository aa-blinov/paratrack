package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/aa-blinov/paratrack/internal/model"
)

// startSessionPause records the beginning of a pause in the same transaction
// as the session transition. The partial unique index protects the one open
// gap a session can have.
func startSessionPause(ctx context.Context, tx *Tx, sessionID int64, at time.Time) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO session_pauses (session_id, started_at, ended_at) VALUES (?, ?, NULL)`,
		sessionID, FormatTime(at),
	)
	return err
}

// resumeSessionPause closes a recorded gap, or recovers the current pause of a
// legacy session from paused_at. Earlier legacy gaps remain unknown and are
// rejected by the dashboard's duration check.
func resumeSessionPause(ctx context.Context, tx *Tx, sessionID int64, pausedAt *time.Time, at time.Time) error {
	result, err := tx.ExecContext(ctx,
		`UPDATE session_pauses SET ended_at = ? WHERE session_id = ? AND ended_at IS NULL`,
		FormatTime(at), sessionID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 || pausedAt == nil || !at.After(*pausedAt) {
		return nil
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO session_pauses (session_id, started_at, ended_at) VALUES (?, ?, ?)`,
		sessionID, FormatTime(*pausedAt), FormatTime(at),
	)
	return err
}

// reconcileRunningPause closes a gap left open by an older binary that resumed
// a session without knowing about pause history. The resume instant is the
// session's last_resume_at.
func reconcileRunningPause(ctx context.Context, tx *Tx, sessionID int64, resumedAt time.Time) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE session_pauses SET ended_at = ? WHERE session_id = ? AND ended_at IS NULL`,
		FormatTime(resumedAt), sessionID,
	)
	return err
}

func deleteSessionPauses(ctx context.Context, tx *Tx, sessionID int64) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM session_pauses WHERE session_id = ?`, sessionID)
	return err
}

// ListSessionPauses returns the recorded gaps for the requested open sessions.
// The workspace and actor scope match the active-session read that supplied the
// ids, so a caller cannot use this query to inspect another person's timers.
func (d *DB) ListSessionPauses(ctx context.Context, teamID int64, sessionIDs []int64) (map[int64][]model.TimeInterval, error) {
	if teamID <= 0 {
		return nil, ErrNotFound
	}
	out := make(map[int64][]model.TimeInterval)
	if len(sessionIDs) == 0 {
		return out, nil
	}
	query := `SELECT p.session_id, p.started_at, p.ended_at
		FROM session_pauses p JOIN sessions s ON s.id = p.session_id
		WHERE s.team_id = ? AND p.session_id = ANY(?::bigint[])`
	args := []any{teamID, sessionIDs}
	scope, scopedArgs := scopeSQL(ctx, "s.user_id", args)
	query += scope + ` ORDER BY p.session_id, p.started_at`
	rows, err := d.sql.QueryContext(ctx, query, scopedArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sessionID int64
		var started string
		var ended sql.NullString
		if err := rows.Scan(&sessionID, &started, &ended); err != nil {
			return nil, err
		}
		start, err := ScanTime(started)
		if err != nil {
			return nil, fmt.Errorf("parse pause start: %w", err)
		}
		interval := model.TimeInterval{StartAt: start}
		if ended.Valid {
			stop, err := ScanTime(ended.String)
			if err != nil {
				return nil, fmt.Errorf("parse pause end: %w", err)
			}
			interval.EndAt = stop
		}
		out[sessionID] = append(out[sessionID], interval)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
