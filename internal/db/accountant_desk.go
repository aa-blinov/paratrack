package db

import (
	"context"
	"fmt"

	"github.com/aa-blinov/paratrack/internal/appmodel"
)

// AccountantWorkspaces is the accountant's desk: the workspaces where this user
// holds the accountant's seat, each with what is still owed there. The
// debt is read from the documents themselves — lines less payments — so the
// figure matches the invoice page to the kopeck.
func (d *DB) AccountantWorkspaces(ctx context.Context, userID int64, today string) ([]appmodel.AccountantWorkspace, error) {
	if userID <= 0 {
		return nil, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx, `
		WITH owed AS (
		    SELECT i.id, i.team_id, i.status, i.due_date,
		           (SELECT COALESCE(SUM(l.amount_cents), 0) FROM invoice_lines l WHERE l.invoice_id = i.id)
		         - (SELECT COALESCE(SUM(p.amount_cents), 0) FROM invoice_payments p WHERE p.invoice_id = i.id AND p.team_id = i.team_id) AS left_cents
		    FROM invoices i
		)
		SELECT t.id, t.slug, t.name, COALESCE(NULLIF(t.currency, ''), 'RUB'),
		       COUNT(o.id) FILTER (WHERE o.status = 'sent' AND o.left_cents > 0),
		       COALESCE(SUM(o.left_cents) FILTER (WHERE o.status = 'sent' AND o.left_cents > 0), 0),
		       COUNT(o.id) FILTER (WHERE o.status = 'sent' AND o.left_cents > 0 AND o.due_date <> '' AND o.due_date < ?),
		       COALESCE(SUM(o.left_cents) FILTER (WHERE o.status = 'sent' AND o.left_cents > 0 AND o.due_date <> '' AND o.due_date < ?), 0)
		FROM teams t
		JOIN memberships m ON m.team_id = t.id AND m.user_id = ? AND m.role = 'accountant'
		LEFT JOIN owed o ON o.team_id = t.id
		GROUP BY t.id, t.slug, t.name, t.currency
		ORDER BY t.name`, today, today, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []appmodel.AccountantWorkspace{}
	for rows.Next() {
		var row appmodel.AccountantWorkspace
		if err := rows.Scan(&row.TeamID, &row.Slug, &row.Name, &row.Currency,
			&row.Unpaid, &row.UnpaidCents, &row.Overdue, &row.OverdueCents); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list accountant workspaces: %w", err)
	}
	return out, nil
}
