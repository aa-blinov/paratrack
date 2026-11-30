package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
)

// hourPackageColumns is the order every read of a package keeps: the three hour
// numbers together, so no caller can add them up in a different order.
const hourPackageColumns = `p.id, p.team_id, p.client_id, p.seconds, p.carried_seconds,
	COALESCE((SELECT SUM(d.seconds) FROM client_package_draws d WHERE d.package_id = p.id AND d.team_id = p.team_id), 0),
	p.amount_cents, p.currency, p.starts_on, p.ends_on, p.source_package_id, p.note, p.archived, p.created_at`

// ListClientPackages lists the packages of one client card, the newest period
// first. Every member reads them: the remainder is what a client asks about on
// the phone, and it is not a secret of the people who bill.
func (d *DB) ListClientPackages(ctx context.Context, query appmodel.HourPackageListQuery) ([]model.HourPackage, error) {
	if query.TeamID <= 0 || query.ClientID <= 0 {
		return nil, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT `+hourPackageColumns+`
		FROM client_hour_packages p
		WHERE p.team_id = ? AND p.client_id = ?
		ORDER BY p.starts_on DESC, p.id DESC`, query.TeamID, query.ClientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.HourPackage{}
	for rows.Next() {
		var pkg model.HourPackage
		var archived int
		var created string
		if err := rows.Scan(&pkg.ID, &pkg.TeamID, &pkg.ClientID, &pkg.Seconds, &pkg.CarriedSeconds,
			&pkg.DrawnSeconds, &pkg.AmountCents, &pkg.Currency, &pkg.StartsOn, &pkg.EndsOn,
			&pkg.SourcePackageID, &pkg.Note, &archived, &created); err != nil {
			return nil, err
		}
		pkg.Archived = archived != 0
		if pkg.CreatedAt, err = ScanTime(created); err != nil {
			return nil, fmt.Errorf("parse hour package created_at: %w", err)
		}
		out = append(out, pkg)
	}
	return out, rows.Err()
}

// CreateClientPackage opens a package for a client. A manager is checked in the
// transaction, and the package it continues is read there too: the carried
// remainder is the old package's balance at this moment, frozen into the new row.
func (d *DB) CreateClientPackage(ctx context.Context, request appmodel.HourPackageCreateRequest) (model.HourPackage, error) {
	if request.TeamID <= 0 || request.ClientID <= 0 || request.CallerID <= 0 {
		return model.HourPackage{}, ErrNotFound
	}
	if request.Currency == "" {
		request.Currency = "RUB"
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return model.HourPackage{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, err := lockTeamManager(ctx, tx, request.TeamID, request.CallerID); err != nil {
		return model.HourPackage{}, err
	}
	var locked int64
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM clients WHERE id = ? AND team_id = ? FOR UPDATE`,
		request.ClientID, request.TeamID).Scan(&locked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.HourPackage{}, ErrNotFound
		}
		return model.HourPackage{}, err
	}
	carried := 0
	if request.CarryFrom > 0 {
		var bought, moved, drawn int
		if err := tx.QueryRowContext(ctx, `SELECT seconds, carried_seconds,
			COALESCE((SELECT SUM(d.seconds) FROM client_package_draws d WHERE d.package_id = client_hour_packages.id AND d.team_id = client_hour_packages.team_id), 0)
			FROM client_hour_packages WHERE id = ? AND team_id = ? AND client_id = ?`,
			request.CarryFrom, request.TeamID, request.ClientID).Scan(&bought, &moved, &drawn); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return model.HourPackage{}, model.ErrPackageSource
			}
			return model.HourPackage{}, err
		}
		// Only a remainder carries over: a package the work ran past leaves
		// nothing to bring, and its overrun is billed on its own document.
		if left := bought + moved - drawn; left > 0 {
			carried = left
		}
	}
	now := FormatTime(d.currentTime().UTC())
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO client_hour_packages
		(team_id, client_id, seconds, carried_seconds, source_package_id, amount_cents, currency,
		 starts_on, ends_on, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		request.TeamID, request.ClientID, request.Seconds, carried, request.CarryFrom,
		request.AmountCents, request.Currency, request.StartsOn, request.EndsOn,
		strings.TrimSpace(request.Note), now, now).Scan(&id)
	if err != nil {
		return model.HourPackage{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.HourPackage{}, err
	}
	return model.HourPackage{
		ID: id, TeamID: request.TeamID, ClientID: request.ClientID,
		Seconds: request.Seconds, CarriedSeconds: carried, AmountCents: request.AmountCents,
		Currency: request.Currency, StartsOn: request.StartsOn, EndsOn: request.EndsOn,
		SourcePackageID: request.CarryFrom, Note: strings.TrimSpace(request.Note),
	}, nil
}

// DeleteClientPackage removes a package nobody has drawn from. Once a document
// has taken hours from it, the client has that document in hand, so the package
// is archived instead (model.ErrPackageHasDraws).
func (d *DB) DeleteClientPackage(ctx context.Context, request appmodel.HourPackageDeleteRequest) error {
	if request.TeamID <= 0 || request.ClientID <= 0 || request.PackageID <= 0 || request.CallerID <= 0 {
		return ErrNotFound
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, err := lockTeamManager(ctx, tx, request.TeamID, request.CallerID); err != nil {
		return err
	}
	var id int64
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM client_hour_packages WHERE id = ? AND team_id = ? AND client_id = ? FOR UPDATE`,
		request.PackageID, request.TeamID, request.ClientID).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	var draws int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM client_package_draws WHERE package_id = ? AND team_id = ?`,
		request.PackageID, request.TeamID).Scan(&draws); err != nil {
		return err
	}
	if draws > 0 {
		return model.ErrPackageHasDraws
	}
	// A package that was continued by a later one is history too: the hours of
	// that period were reported through the carry.
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM client_hour_packages WHERE source_package_id = ? AND team_id = ?`,
		request.PackageID, request.TeamID).Scan(&draws); err != nil {
		return err
	}
	if draws > 0 {
		return model.ErrPackageHasDraws
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM client_hour_packages WHERE id = ? AND team_id = ? AND client_id = ?`,
		request.PackageID, request.TeamID, request.ClientID); err != nil {
		return err
	}
	return tx.Commit()
}

// SetClientPackageArchived closes a package that documents have drawn from, or
// reopens it. A closed package no longer takes hours from new documents; what
// it already drew stays on the documents that drew it.
func (d *DB) SetClientPackageArchived(ctx context.Context, request appmodel.HourPackageArchiveRequest) error {
	if request.TeamID <= 0 || request.ClientID <= 0 || request.PackageID <= 0 || request.CallerID <= 0 {
		return ErrNotFound
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, err := lockTeamManager(ctx, tx, request.TeamID, request.CallerID); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx,
		`UPDATE client_hour_packages SET archived = ?, updated_at = ?
		  WHERE id = ? AND team_id = ? AND client_id = ?`,
		boolInt(request.Archived), FormatTime(d.currentTime().UTC()), request.PackageID, request.TeamID, request.ClientID)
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

// InvoicePackageDraw reads what an invoice took from a package, or nil when it
// took nothing. The document states the drawn hours and the remainder after
// them, which is the number the client's accountant asks for.
func (d *DB) InvoicePackageDraw(ctx context.Context, query appmodel.InvoiceLookupQuery) (*appmodel.InvoicePackageDraw, error) {
	if query.TeamID <= 0 || query.InvoiceID <= 0 {
		return nil, ErrNotFound
	}
	var draw appmodel.InvoicePackageDraw
	var bought, carried, drawn, rowID int64
	err := d.sql.QueryRowContext(ctx, `SELECT pkg.id, d.seconds, pkg.seconds, pkg.carried_seconds, pkg.amount_cents, pkg.currency, pkg.starts_on, pkg.ends_on,
		(SELECT COALESCE(SUM(x.seconds), 0) FROM client_package_draws x WHERE x.package_id = pkg.id AND x.team_id = pkg.team_id)
		FROM client_package_draws d
		JOIN client_hour_packages pkg ON pkg.id = d.package_id AND pkg.team_id = d.team_id
		WHERE d.invoice_id = ? AND d.team_id = ?`, query.InvoiceID, query.TeamID).Scan(
		&rowID, &draw.Seconds, &bought, &carried, &draw.AmountCents, &draw.Currency, &draw.StartsOn, &draw.EndsOn, &drawn)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	draw.PackageID = rowID
	draw.Carried = int(carried)
	draw.Hours = int(bought + carried)
	draw.Balance = int(bought + carried - drawn)
	return &draw, nil
}

// drawPackageTx takes an issued document's hours from the client's package. The
// client is the one the invoice's project belongs to, and the package is the one
// whose period covers the day the document bills from: a package is a period of
// work, so a September retainer is spent by the September invoice, whenever that
// invoice happens to be sent. This runs in the same transaction as the issue, so
// no document can be sent without its draw.
func (d *DB) drawPackageTx(ctx context.Context, tx *Tx, teamID, invoiceID int64) error {
	// The first day of the billed period decides which package pays: the
	// document covers a window, and the retainer that window belongs to is the
	// one it spends. The column is a canonical UTC instant, so its day is only
	// known once the workspace's zone is applied.
	var clientID int64
	var periodStart string
	var billable int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(p.client_id, 0), i.period_start,
		(SELECT COALESCE(SUM(l.seconds), 0) FROM invoice_lines l WHERE l.invoice_id = i.id)
		FROM invoices i
		LEFT JOIN projects p ON p.id = i.project_id AND p.team_id = i.team_id
		WHERE i.id = ? AND i.team_id = ?`, invoiceID, teamID).Scan(&clientID, &periodStart, &billable); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if clientID == 0 || billable <= 0 {
		return nil
	}
	// The period's first day is the day it starts in the workspace, not the
	// UTC day of the stored instant: midnight on the 1st in Moscow is the 31st
	// in UTC, and the package that covers the 1st was missed, so a billed
	// month was charged instead of drawn from a retainer the client had
	// already paid for.
	zone, err := workspaceZone(ctx, tx, teamID)
	if err != nil {
		return fmt.Errorf("read the workspace zone for the package draw: %w", err)
	}
	day := d.currentTime().In(zone).Format("2006-01-02")
	if at, perr := ParseTime(periodStart); perr == nil {
		day = at.In(zone).Format("2006-01-02")
	} else if at, perr := time.ParseInLocation("2006-01-02", strings.TrimSpace(periodStart), zone); perr == nil {
		// A row written when the period was kept as a plain day and not as an
		// instant names the workspace's day already.
		day = at.Format("2006-01-02")
	}
	var packageID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM client_hour_packages
		WHERE team_id = ? AND client_id = ? AND archived = 0 AND starts_on <= ? AND ends_on >= ?
		ORDER BY starts_on DESC, id DESC LIMIT 1`, teamID, clientID, day, day).Scan(&packageID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// The hours are drawn in full even when they run past the package: the
	// overrun is what the next invoice bills separately, and hiding it inside
	// the package would leave the studio unable to show it.
	_, err = tx.ExecContext(ctx, `INSERT INTO client_package_draws (team_id, package_id, invoice_id, seconds, drawn_on, created_at)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (package_id, invoice_id) DO NOTHING`,
		teamID, packageID, invoiceID, billable, day,
		FormatTime(d.currentTime().UTC()))
	return err
}
