package db

import (
	"context"
	"fmt"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
)

// RecurringWorkspaces lists the workspaces with the schedule on (UX-20) — the
// owner acts on the schedule's behalf, the zone keeps the months' bounds, and
// the clients' billing days keep each customer's own period.
func (d *DB) RecurringWorkspaces(ctx context.Context) ([]appmodel.RecurringWorkspace, error) {
	rows, err := d.sql.QueryContext(ctx,
		`SELECT id, owner_id, timezone FROM teams WHERE recurring_invoices = '1st'`)
	if err != nil {
		return nil, fmt.Errorf("list workspaces with recurring invoices: %w", err)
	}
	defer rows.Close()
	var out []appmodel.RecurringWorkspace
	for rows.Next() {
		var w appmodel.RecurringWorkspace
		var zone string
		if err := rows.Scan(&w.TeamID, &w.OwnerID, &zone); err != nil {
			return nil, err
		}
		w.Zone = time.UTC
		if zone != "" {
			if loc, err := time.LoadLocation(zone); err == nil {
				w.Zone = loc
			}
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		days, err := d.clientBillingDays(ctx, out[i].TeamID)
		if err != nil {
			return nil, err
		}
		out[i].ClientBillingDays = days
	}
	return out, nil
}

// clientBillingDays reads the period rule of every client card in a workspace.
// One query per workspace rather than per project: the schedule looks the rule
// up by the project's client id.
func (d *DB) clientBillingDays(ctx context.Context, teamID int64) (map[int64]appmodel.BillingWindow, error) {
	rows, err := d.sql.QueryContext(ctx,
		`SELECT id, billing_day, billing_end_day FROM clients WHERE team_id = ?`, teamID)
	if err != nil {
		return nil, fmt.Errorf("list client billing periods of team %d: %w", teamID, err)
	}
	defer rows.Close()
	windows := map[int64]appmodel.BillingWindow{}
	for rows.Next() {
		var clientID int64
		var window appmodel.BillingWindow
		if err := rows.Scan(&clientID, &window.StartDay, &window.EndDay); err != nil {
			return nil, err
		}
		windows[clientID] = window
	}
	return windows, rows.Err()
}

// ClaimRecurringInvoiceLetter marks the ready-to-issue letter for this month as
// due. It answers true exactly once, so a pass that retried an earlier crash
// creates the missing drafts again (the billing stamps make repeats a no-op)
// without anyone hearing twice.
func (d *DB) ClaimRecurringInvoiceLetter(ctx context.Context, request appmodel.RecurringLetterClaimRequest) (bool, error) {
	if request.TeamID <= 0 || request.Month == "" {
		return false, nil
	}
	now := FormatTime(d.currentTime().UTC())
	result, err := d.sql.ExecContext(ctx,
		`INSERT INTO recurring_invoice_letters (team_id, month, created_at) VALUES (?, ?, ?)
		 ON CONFLICT (team_id, month) DO NOTHING`,
		request.TeamID, request.Month, now)
	if err != nil {
		return false, fmt.Errorf("claim recurring invoice letter for team %d, %s: %w", request.TeamID, request.Month, err)
	}
	if rows, err := result.RowsAffected(); err != nil {
		return false, err
	} else {
		return rows == 1, nil
	}
}
