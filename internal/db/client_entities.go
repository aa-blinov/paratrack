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

const clientEntityColumns = `id, team_id, client_id, name, details, contract, number_prefix, archived, created_at, updated_at`

// ListClientEntities returns the companies filed under one client card. The
// archived ones are left out unless asked for: a card's list is what the next
// invoice picks from, and a closed company is not a choice.
func (d *DB) ListClientEntities(ctx context.Context, query appmodel.ClientEntityListQuery) ([]model.ClientEntity, error) {
	if query.TeamID <= 0 || query.ClientID <= 0 {
		return nil, ErrNotFound
	}
	statement := `SELECT ` + clientEntityColumns + ` FROM client_entities WHERE team_id = ? AND client_id = ?`
	if !query.IncludeArchived {
		statement += ` AND archived = 0`
	}
	statement += ` ORDER BY archived, name`
	rows, err := d.sql.QueryContext(ctx, statement, query.TeamID, query.ClientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ClientEntity
	for rows.Next() {
		entity, err := scanClientEntity(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, entity)
	}
	return out, rows.Err()
}

// GetClientEntity resolves one company inside its card and workspace.
func (d *DB) GetClientEntity(ctx context.Context, query appmodel.ClientEntityScopeQuery) (model.ClientEntity, error) {
	if query.TeamID <= 0 || query.ClientID <= 0 || query.EntityID <= 0 {
		return model.ClientEntity{}, ErrNotFound
	}
	entity, err := scanClientEntity(d.sql.QueryRowContext(ctx,
		`SELECT `+clientEntityColumns+` FROM client_entities WHERE id = ? AND client_id = ? AND team_id = ?`,
		query.EntityID, query.ClientID, query.TeamID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.ClientEntity{}, ErrNotFound
	}
	return entity, err
}

// CreateClientEntity files a company under a client card. Only a manager may,
// like the card itself: the entity is what the invoice is addressed to.
func (d *DB) CreateClientEntity(ctx context.Context, request appmodel.ClientEntityCreateRequest) (model.ClientEntity, error) {
	name := strings.TrimSpace(request.Name)
	if name == "" {
		return model.ClientEntity{}, appmodel.FieldError{Field: "name"}
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return model.ClientEntity{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, err := lockTeamManager(ctx, tx, request.TeamID, request.CallerID); err != nil {
		return model.ClientEntity{}, err
	}
	var clientExists int64
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM clients WHERE id = ? AND team_id = ?`, request.ClientID, request.TeamID).Scan(&clientExists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ClientEntity{}, ErrNotFound
		}
		return model.ClientEntity{}, err
	}
	now := FormatTime(d.currentTime().UTC())
	var id int64
	err = tx.QueryRowContext(ctx,
		`INSERT INTO client_entities (team_id, client_id, name, details, contract, number_prefix, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		request.TeamID, request.ClientID, name,
		strings.TrimSpace(request.Details), strings.TrimSpace(request.Contract),
		model.NormalizeEntityNumberPrefix(request.NumberPrefix), now, now).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return model.ClientEntity{}, ErrDuplicate
		}
		return model.ClientEntity{}, err
	}
	entity, err := scanClientEntity(tx.QueryRowContext(ctx, `SELECT `+clientEntityColumns+` FROM client_entities WHERE id = ?`, id))
	if err != nil {
		return model.ClientEntity{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.ClientEntity{}, err
	}
	return entity, nil
}

// UpdateClientEntity rewrites a company's fields. The invoice already issued
// keeps its own copy of the name and the details, so this changes the next
// document, not the last one.
func (d *DB) UpdateClientEntity(ctx context.Context, request appmodel.ClientEntityUpdateRequest) (model.ClientEntity, error) {
	name := strings.TrimSpace(request.Name)
	if name == "" {
		return model.ClientEntity{}, appmodel.FieldError{Field: "name"}
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return model.ClientEntity{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, err := lockTeamManager(ctx, tx, request.TeamID, request.CallerID); err != nil {
		return model.ClientEntity{}, err
	}
	result, err := tx.ExecContext(ctx,
		`UPDATE client_entities SET name = ?, details = ?, contract = ?, number_prefix = ?, updated_at = ?
		  WHERE id = ? AND client_id = ? AND team_id = ?`,
		name, strings.TrimSpace(request.Details), strings.TrimSpace(request.Contract),
		model.NormalizeEntityNumberPrefix(request.NumberPrefix), FormatTime(d.currentTime().UTC()),
		request.EntityID, request.ClientID, request.TeamID)
	if err != nil {
		if isUniqueViolation(err) {
			return model.ClientEntity{}, ErrDuplicate
		}
		return model.ClientEntity{}, err
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return model.ClientEntity{}, ErrNotFound
	}
	entity, err := scanClientEntity(tx.QueryRowContext(ctx,
		`SELECT `+clientEntityColumns+` FROM client_entities WHERE id = ?`, request.EntityID))
	if err != nil {
		return model.ClientEntity{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.ClientEntity{}, err
	}
	return entity, nil
}

// ArchiveClientEntity hides a company without touching the documents it was
// billed under: an invoice keeps its own copy of the name and the details, so a
// closed company still reads correctly on the invoice it paid.
func (d *DB) ArchiveClientEntity(ctx context.Context, request appmodel.ClientEntityArchiveRequest) (model.ClientEntity, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return model.ClientEntity{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, err := lockTeamManager(ctx, tx, request.TeamID, request.CallerID); err != nil {
		return model.ClientEntity{}, err
	}
	result, err := tx.ExecContext(ctx,
		`UPDATE client_entities SET archived = ?, updated_at = ? WHERE id = ? AND client_id = ? AND team_id = ?`,
		boolInt(request.Archived), FormatTime(d.currentTime().UTC()), request.EntityID, request.ClientID, request.TeamID)
	if err != nil {
		return model.ClientEntity{}, err
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return model.ClientEntity{}, ErrNotFound
	}
	entity, err := scanClientEntity(tx.QueryRowContext(ctx,
		`SELECT `+clientEntityColumns+` FROM client_entities WHERE id = ?`, request.EntityID))
	if err != nil {
		return model.ClientEntity{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.ClientEntity{}, err
	}
	return entity, nil
}

func scanClientEntity(row interface {
	Scan(...any) error
}) (model.ClientEntity, error) {
	var entity model.ClientEntity
	var archived int
	var created, updated string
	if err := row.Scan(&entity.ID, &entity.TeamID, &entity.ClientID, &entity.Name, &entity.Details,
		&entity.Contract, &entity.NumberPrefix, &archived, &created, &updated); err != nil {
		return model.ClientEntity{}, err
	}
	entity.Archived = archived != 0
	var err error
	if entity.CreatedAt, err = ScanTime(created); err != nil {
		return model.ClientEntity{}, fmt.Errorf("parse client entity created: %w", err)
	}
	if entity.UpdatedAt, err = ScanTime(updated); err != nil {
		return model.ClientEntity{}, fmt.Errorf("parse client entity updated: %w", err)
	}
	return entity, nil
}

// ListTeamClientEntities returns every company of the workspace's cards at
// once: the invoice form needs the list of all of them, and a query per client
// there is a query per project.
func (d *DB) ListTeamClientEntities(ctx context.Context, teamID int64) ([]model.ClientEntity, error) {
	if teamID <= 0 {
		return nil, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx,
		`SELECT `+clientEntityColumns+` FROM client_entities WHERE team_id = ? AND archived = 0 ORDER BY client_id, name`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ClientEntity
	for rows.Next() {
		entity, err := scanClientEntity(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, entity)
	}
	return out, rows.Err()
}
