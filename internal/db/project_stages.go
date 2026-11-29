package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
)

// stageColumns is the order every read of a stage keeps.
const stageColumns = `st.id, st.team_id, st.project_id, st.name, st.position, st.seconds, st.amount_cents,
	st.currency, st.starts_on, st.ends_on, st.archived, st.created_at,
	COALESCE((SELECT SUM(CASE WHEN s.accumulated_seconds > 0 THEN s.accumulated_seconds
	                          ELSE GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (s.end_at::timestamp - s.start_at::timestamp)))) END)
	   FROM sessions s JOIN activities a ON a.id = s.activity_id
	   WHERE s.team_id = st.team_id AND ` + sessionProject + ` = st.project_id
	     AND s.end_at IS NOT NULL
	     AND substr(s.start_at, 1, 10) >= st.starts_on
	     AND substr(s.start_at, 1, 10) <= st.ends_on), 0)`

// ListProjectStages lists a project's estimate stages with what the work in each
// window actually took. Every member reads them: the estimate is the
// promise a person outside the studio was given.
func (d *DB) ListProjectStages(ctx context.Context, query appmodel.ProjectStageListQuery) ([]model.ProjectStage, error) {
	if query.TeamID <= 0 || query.ProjectID <= 0 {
		return nil, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT `+stageColumns+`
		FROM project_stages st
		WHERE st.team_id = ? AND st.project_id = ?
		ORDER BY st.position, st.id`, query.TeamID, query.ProjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ProjectStage{}
	for rows.Next() {
		var stage model.ProjectStage
		var archived int
		var created string
		if err := rows.Scan(&stage.ID, &stage.TeamID, &stage.ProjectID, &stage.Name, &stage.Position,
			&stage.Seconds, &stage.AmountCents, &stage.Currency, &stage.StartsOn, &stage.EndsOn,
			&archived, &created, &stage.ActualSeconds); err != nil {
			return nil, err
		}
		stage.Archived = archived != 0
		if stage.CreatedAt, err = ScanTime(created); err != nil {
			return nil, fmt.Errorf("parse stage created_at: %w", err)
		}
		out = append(out, stage)
	}
	return out, rows.Err()
}

// CreateProjectStage files one stage of an estimate. The project's lead or a
// manager may do it, and the check runs in the transaction that writes the row.
func (d *DB) CreateProjectStage(ctx context.Context, request appmodel.ProjectStageCreateRequest) (model.ProjectStage, error) {
	if request.TeamID <= 0 || request.ProjectID <= 0 || request.CallerID <= 0 {
		return model.ProjectStage{}, ErrNotFound
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return model.ProjectStage{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockProjectWrite(ctx, tx, request.TeamID, request.ProjectID, request.CallerID); err != nil {
		return model.ProjectStage{}, err
	}
	var position int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(position), 0) + 1 FROM project_stages WHERE team_id = ? AND project_id = ?`,
		request.TeamID, request.ProjectID).Scan(&position); err != nil {
		return model.ProjectStage{}, err
	}
	now := FormatTime(d.currentTime().UTC())
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO project_stages
		(team_id, project_id, name, position, seconds, amount_cents, currency, starts_on, ends_on, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		request.TeamID, request.ProjectID, strings.TrimSpace(request.Name), position,
		request.Seconds, request.AmountCents, request.Currency, request.StartsOn, request.EndsOn,
		now, now).Scan(&id); err != nil {
		return model.ProjectStage{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.ProjectStage{}, err
	}
	return model.ProjectStage{
		ID: id, TeamID: request.TeamID, ProjectID: request.ProjectID, Name: strings.TrimSpace(request.Name),
		Position: position, Seconds: request.Seconds, AmountCents: request.AmountCents,
		Currency: request.Currency, StartsOn: request.StartsOn, EndsOn: request.EndsOn,
	}, nil
}

// DeleteProjectStage removes a stage from an estimate. Its hours were never a
// document, so nothing in a client's hands depends on it.
func (d *DB) DeleteProjectStage(ctx context.Context, request appmodel.ProjectStageDeleteRequest) error {
	if request.TeamID <= 0 || request.ProjectID <= 0 || request.StageID <= 0 || request.CallerID <= 0 {
		return ErrNotFound
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockProjectWrite(ctx, tx, request.TeamID, request.ProjectID, request.CallerID); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx,
		`DELETE FROM project_stages WHERE id = ? AND team_id = ? AND project_id = ?`,
		request.StageID, request.TeamID, request.ProjectID)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return err
	} else if changed == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// SetProjectStageArchived closes a finished stage or reopens it.
func (d *DB) SetProjectStageArchived(ctx context.Context, request appmodel.ProjectStageArchiveRequest) error {
	if request.TeamID <= 0 || request.ProjectID <= 0 || request.StageID <= 0 || request.CallerID <= 0 {
		return ErrNotFound
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockProjectWrite(ctx, tx, request.TeamID, request.ProjectID, request.CallerID); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx,
		`UPDATE project_stages SET archived = ?, updated_at = ? WHERE id = ? AND team_id = ? AND project_id = ?`,
		boolInt(request.Archived), FormatTime(d.currentTime().UTC()), request.StageID, request.TeamID, request.ProjectID)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return err
	} else if changed == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// lockProjectWrite is the permit for a project's estimate: its lead or a manager,
// checked against the rows inside the transaction that writes them.
func lockProjectWrite(ctx context.Context, tx *Tx, teamID, projectID, callerID int64) error {
	var lead int64
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(lead_user_id, 0) FROM projects WHERE id = ? AND team_id = ? FOR UPDATE`,
		projectID, teamID).Scan(&lead); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if lead == callerID {
		return nil
	}
	_, role, err := lockTeamManager(ctx, tx, teamID, callerID)
	if err == nil && role.CanManage() {
		return nil
	}
	if err == nil {
		return model.ErrForbidden
	}
	return err
}
