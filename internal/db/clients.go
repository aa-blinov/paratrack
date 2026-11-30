package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/money"
)

const clientColumns = `id, team_id, name, email, details, currency, notes, contract, billing_day, billing_end_day, archived, created_at, updated_at`

func scanClient(r row) (model.Client, error) {
	var (
		c        model.Client
		archived int
		created  string
		updated  string
	)
	if err := r.Scan(&c.ID, &c.TeamID, &c.Name, &c.Email, &c.Details, &c.Currency, &c.Notes, &c.Contract, &c.BillingDay, &c.BillingEndDay, &archived, &created, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Client{}, ErrNotFound
		}
		return model.Client{}, err
	}
	c.Archived = archived != 0
	createdAt, err := ScanTime(created)
	if err != nil {
		return model.Client{}, fmt.Errorf("parse client creation time: %w", err)
	}
	c.CreatedAt = createdAt
	if c.UpdatedAt, err = ScanTime(updated); err != nil {
		return model.Client{}, fmt.Errorf("parse client update time: %w", err)
	}
	return c, nil
}

// checkClientInTeam guards every write that links something to a client. A
// client id arriving from a form is untrusted input: without this check a
// project could be attached to another workspace's client by guessing an id.
func checkClientInTeam(ctx context.Context, tx *Tx, clientID, teamID int64) error {
	if clientID <= 0 || teamID <= 0 {
		return ErrNotFound
	}
	var found int64
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM clients WHERE id = ? AND team_id = ?`, clientID, teamID).Scan(&found); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// ListClients returns the client directory for one workspace, archived last
// so the rows still being worked with stay on top.
func (d *DB) ListClients(ctx context.Context, query appmodel.ClientCatalogQuery) ([]model.Client, error) {
	if query.TeamID <= 0 {
		return nil, ErrNotFound
	}
	q := `SELECT ` + clientColumns + ` FROM clients WHERE team_id = ?`
	if !query.IncludeArchived {
		q += ` AND archived = 0`
	}
	q += ` ORDER BY archived ASC, name`
	rows, err := d.sql.QueryContext(ctx, q, query.TeamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Client
	for rows.Next() {
		c, err := scanClient(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetClientInTeam fetches one client scoped to its workspace.
func (d *DB) GetClientInTeam(ctx context.Context, query appmodel.ClientScopeQuery) (model.Client, error) {
	if query.TeamID <= 0 || query.ClientID <= 0 {
		return model.Client{}, ErrNotFound
	}
	return scanClient(d.sql.QueryRowContext(ctx,
		`SELECT `+clientColumns+` FROM clients WHERE id = ? AND team_id = ?`, query.ClientID, query.TeamID))
}

// GetClientForProject resolves the client card a project points at. It returns
// ErrNotFound when the project has no card, which the invoice flow treats as
// "fall back to the project's own recipient snapshot".
func (d *DB) GetClientForProject(ctx context.Context, query appmodel.ProjectScopeQuery) (model.Client, error) {
	if query.TeamID <= 0 || query.ProjectID <= 0 {
		return model.Client{}, ErrNotFound
	}
	return scanClient(d.sql.QueryRowContext(ctx,
		`SELECT `+clientColumns+` FROM clients c
		 WHERE c.id = (SELECT client_id FROM projects WHERE id = ? AND team_id = ? AND client_id IS NOT NULL)`, query.ProjectID, query.TeamID))
}

// CreateClient mints a client card. The name is unique per workspace, which
// is what stops the duplicate "Кошелька ООО" cards that the old free-text
// recipient columns invited.
func (d *DB) CreateClient(ctx context.Context, request appmodel.ClientCreateRequest) (model.Client, error) {
	if request.TeamID <= 0 || request.CallerID <= 0 {
		return model.Client{}, ErrNotFound
	}
	name := strings.TrimSpace(request.Name)
	if name == "" {
		return model.Client{}, appmodel.FieldError{Field: "name"}
	}
	if err := validClientCurrency(request.Currency); err != nil {
		return model.Client{}, err
	}
	billingDay, billingEndDay, err := validBillingPeriod(request.BillingDay, request.BillingEndDay)
	if err != nil {
		return model.Client{}, err
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return model.Client{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, err := lockTeamManager(ctx, tx, request.TeamID, request.CallerID); err != nil {
		return model.Client{}, err
	}
	now := FormatTime(d.currentTime().UTC())
	var id int64
	err = tx.QueryRowContext(ctx,
		`INSERT INTO clients (team_id, name, email, details, currency, notes, contract, billing_day, billing_end_day, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		request.TeamID, name, strings.TrimSpace(request.Email), strings.TrimSpace(request.Details),
		request.Currency, strings.TrimSpace(request.Notes), strings.TrimSpace(request.Contract),
		billingDay, billingEndDay, now, now).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return model.Client{}, ErrDuplicate
		}
		return model.Client{}, err
	}
	created, err := scanClient(tx.QueryRowContext(ctx, `SELECT `+clientColumns+` FROM clients WHERE id = ?`, id))
	if err != nil {
		return model.Client{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Client{}, err
	}
	return created, nil
}

// UpdateClient applies the editable client fields in one statement.
func (d *DB) UpdateClient(ctx context.Context, request appmodel.ClientUpdateRequest) (model.Client, error) {
	if request.TeamID <= 0 || request.ClientID <= 0 || request.CallerID <= 0 {
		return model.Client{}, ErrNotFound
	}
	name := strings.TrimSpace(request.Update.Name)
	if name == "" {
		return model.Client{}, appmodel.FieldError{Field: "name"}
	}
	currency := ""
	if request.Update.Currency != nil {
		currency = *request.Update.Currency
		if err := validClientCurrency(currency); err != nil {
			return model.Client{}, err
		}
	}
	// A rule arriving from a form is untrusted: a day the schema cannot hold is
	// refused here rather than stored and normalized on every read.
	billingDay, billingEndDay := 0, 0
	if request.Update.BillingDay != nil || request.Update.BillingEndDay != nil {
		day, endDay := model.DefaultBillingDay, model.DefaultBillingEndDay
		if request.Update.BillingDay != nil {
			day = *request.Update.BillingDay
		}
		if request.Update.BillingEndDay != nil {
			endDay = *request.Update.BillingEndDay
		}
		start, end, err := validBillingPeriod(day, endDay)
		if err != nil {
			return model.Client{}, err
		}
		billingDay, billingEndDay = start, end
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return model.Client{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, err := lockTeamManager(ctx, tx, request.TeamID, request.CallerID); err != nil {
		return model.Client{}, err
	}
	// Lock the row first so a concurrent edit cannot slip between the read
	// and the write below.
	var locked int64
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM clients WHERE id = ? AND team_id = ? FOR UPDATE`, request.ClientID, request.TeamID).Scan(&locked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Client{}, ErrNotFound
		}
		return model.Client{}, err
	}
	now := FormatTime(d.currentTime().UTC())
	query := `UPDATE clients SET name = ?, email = ?, details = ?, notes = ?, contract = ?, updated_at = ?`
	args := []any{name, strings.TrimSpace(request.Update.Email), strings.TrimSpace(request.Update.Details),
		strings.TrimSpace(request.Update.Notes), strings.TrimSpace(request.Update.Contract), now}
	if request.Update.Currency != nil {
		query += `, currency = ?`
		args = append(args, currency)
	}
	if billingDay > 0 {
		query += `, billing_day = ?, billing_end_day = ?`
		args = append(args, billingDay, billingEndDay)
	}
	if request.Update.Archived != nil {
		query += `, archived = ?`
		args = append(args, boolInt(*request.Update.Archived))
	}
	query += ` WHERE id = ? AND team_id = ?`
	args = append(args, request.ClientID, request.TeamID)
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		if isUniqueViolation(err) {
			return model.Client{}, ErrDuplicate
		}
		return model.Client{}, err
	}
	updated, err := scanClient(tx.QueryRowContext(ctx,
		`SELECT `+clientColumns+` FROM clients WHERE id = ? AND team_id = ?`, request.ClientID, request.TeamID))
	if err != nil {
		return model.Client{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Client{}, err
	}
	return updated, nil
}

func validClientCurrency(currency string) error {
	if currency != "" && (len(currency) != 3 || strings.ToUpper(currency) != currency) {
		return fmt.Errorf("currency must be a 3-letter uppercase code")
	}
	return nil
}

// validBillingPeriod accepts the window a card may carry: the start is a day
// every month has (1 to 28), and the end is any day to 31, where 31 is the
// month's last day and 0 means "the day before the start" for a row written
// before the end existed.
func validBillingPeriod(day, endDay int) (int, int, error) {
	if day == 0 {
		day = model.DefaultBillingDay
	}
	if day < model.DefaultBillingDay || day > model.MaxBillingDay {
		return 0, 0, appmodel.FieldError{Field: "billing_day"}
	}
	if endDay != 0 && (endDay < 1 || endDay > model.DefaultBillingEndDay) {
		return 0, 0, appmodel.FieldError{Field: "billing_end_day"}
	}
	return day, model.NormalizeBillingEndDay(endDay, day), nil
}

// ProjectBudgetSummaries prices what each project has consumed so far.
//
// "Consumed" means every finished session at the project rate — not only the
// ones still waiting on an invoice — so the ceiling is measured against the
// whole job. Unbilled time is split out because that is the part a manager
// can still put on a document; the split adds up exactly to SpentCents.
//
// The per-second expression and the rounding path mirror db.Unbilled and
// buildLines on purpose: if budget and invoice disagreed by a rounding rule,
// the budget screen would be arguing with the document it is supposed to
// protect.
func (d *DB) ProjectBudgetSummaries(ctx context.Context, query appmodel.ProjectBudgetQuery) (map[int64]appmodel.ProjectBudget, error) {
	if query.TeamID <= 0 {
		return nil, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx,
		`SELECT p.id, p.budget_cents,
		        COALESCE(NULLIF(cl.currency, ''), NULLIF(p.currency, ''), t.currency, 'RUB'),
		        COALESCE(p.billable_rate_cents, 0), x.total_secs, x.unbilled_secs, COALESCE(x.bill_rate, 0), COALESCE(x.aid, 0),
		        CASE WHEN COALESCE(NULLIF(cl.currency, ''), '') <> '' THEN 'client'
		             WHEN COALESCE(NULLIF(p.currency, ''), '') <> '' THEN 'project'
		             ELSE 'team' END
		 FROM projects p
		 JOIN teams t ON t.id = p.team_id
		 LEFT JOIN clients cl ON cl.id = p.client_id AND cl.team_id = p.team_id
		 LEFT JOIN (
		     SELECT pid, aid, bill_rate, SUM(secs) AS total_secs,
		            SUM(CASE WHEN invoice_id IS NULL THEN secs ELSE 0 END) AS unbilled_secs
		     FROM (
		         SELECT `+sessionProject+` AS pid, a.id AS aid, s.invoice_id,
		                CASE WHEN s.accumulated_seconds > 0 THEN s.accumulated_seconds
		                     ELSE GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (s.end_at::timestamp - s.start_at::timestamp)))) END AS secs,
		                COALESCE(m.bill_rate_cents, 0) AS bill_rate
		         FROM sessions s
		         JOIN activities a ON a.id = s.activity_id
		         LEFT JOIN memberships m ON m.team_id = s.team_id AND m.user_id = s.user_id
		         WHERE s.team_id = ? AND s.end_at IS NOT NULL
		         UNION ALL
		         SELECT `+sessionProject+`, a.id, s.invoice_id,
		                CASE WHEN s.paused = 1 THEN s.accumulated_seconds
		                     ELSE s.accumulated_seconds + GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (?::timestamp - COALESCE(s.last_resume_at, s.start_at)::timestamp)))) END,
		                COALESCE(m.bill_rate_cents, 0)
		         FROM sessions s
		         JOIN activities a ON a.id = s.activity_id
		         LEFT JOIN memberships m ON m.team_id = s.team_id AND m.user_id = s.user_id
		         WHERE s.team_id = ? AND s.end_at IS NULL AND s.start_at < ?
		     ) measured
		     GROUP BY pid, aid, bill_rate
		 ) x ON x.pid = p.id
		 WHERE p.team_id = ?`,
		query.TeamID, FormatTime(d.currentTime()), query.TeamID, FormatTime(d.currentTime()), query.TeamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules, err := d.TeamBilling(ctx, query.TeamID)
	if err != nil {
		return nil, fmt.Errorf("load billing rules for project budgets: %w", err)
	}
	// One row per activity. Each activity is priced as its own line, rounded and
	// multiplied the way an invoice line is, and the project's figures are the
	// sum of those lines. Pricing the project's total time instead would round
	// once for all activities and disagree with the invoice by a rounding step.
	out := map[int64]appmodel.ProjectBudget{}
	type activityLine struct {
		rate            int
		total, unbilled int64
	}
	pending := map[[2]int64]activityLine{}
	var order [][2]int64
	for rows.Next() {
		var (
			projectID    int64
			budgetCents  sql.NullInt64
			currency     string
			source       string
			rate         int
			totalSecs    sql.NullInt64
			unbilledSecs sql.NullInt64
			billRate     int
			activityID   int64
		)
		if err := rows.Scan(&projectID, &budgetCents, &currency, &rate, &totalSecs, &unbilledSecs, &billRate, &activityID, &source); err != nil {
			return nil, err
		}
		budget, seen := out[projectID]
		if !seen {
			budget = appmodel.ProjectBudget{ProjectID: projectID, Currency: currency, CurrencySource: source}
			if budgetCents.Valid {
				v := int(budgetCents.Int64)
				budget.BudgetCents = &v
			}
		}
		// With a rate of its own, the project is priced line by activity as
		// the invoice prices it: the person rows are added up first and
		// priced once the rows are read. Without one, each member's rate for
		// the client prices their own line, so the budget still counts.
		if rate > 0 {
			key := [2]int64{projectID, activityID}
			if _, ok := pending[key]; !ok {
				order = append(order, key)
			}
			p := pending[key]
			p.rate, p.total, p.unbilled = rate, p.total+totalSecs.Int64, p.unbilled+unbilledSecs.Int64
			pending[key] = p
			budget.TrackedSeconds += totalSecs.Int64
			out[projectID] = budget
			continue
		}
		rate = billRate
		spent, err := priceProjectSeconds(int(totalSecs.Int64), rate, rules)
		if err != nil {
			return nil, fmt.Errorf("price project %d budget: %w", projectID, err)
		}
		unbilled, err := priceProjectSeconds(int(unbilledSecs.Int64), rate, rules)
		if err != nil {
			return nil, fmt.Errorf("price project %d unbilled: %w", projectID, err)
		}
		budget.TrackedSeconds += totalSecs.Int64
		if budget.SpentCents, err = money.AddCents(budget.SpentCents, spent); err != nil {
			return nil, err
		}
		if budget.UnbilledCents, err = money.AddCents(budget.UnbilledCents, unbilled); err != nil {
			return nil, err
		}
		out[projectID] = budget
	}
	for _, key := range order {
		line := pending[key]
		budget := out[key[0]]
		spent, err := priceProjectSeconds(int(line.total), line.rate, rules)
		if err != nil {
			return nil, fmt.Errorf("price project %d budget: %w", key[0], err)
		}
		unbilled, err := priceProjectSeconds(int(line.unbilled), line.rate, rules)
		if err != nil {
			return nil, fmt.Errorf("price project %d unbilled: %w", key[0], err)
		}
		if budget.SpentCents, err = money.AddCents(budget.SpentCents, spent); err != nil {
			return nil, err
		}
		if budget.UnbilledCents, err = money.AddCents(budget.UnbilledCents, unbilled); err != nil {
			return nil, err
		}
		out[key[0]] = budget
	}
	for projectID, budget := range out {
		budget.BilledCents = budget.SpentCents - budget.UnbilledCents
		if budget.BilledCents < 0 {
			budget.BilledCents = 0
		}
		budget.OverBudget = budget.BudgetCents != nil && budget.SpentCents > *budget.BudgetCents
		if budget.BudgetCents != nil && *budget.BudgetCents > 0 {
			budget.Percent = budget.SpentCents * 100 / *budget.BudgetCents
		}
		out[projectID] = budget
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// priceProjectSeconds runs tracked seconds through the workspace's billing
// rounding rules and the project rate, exactly as an invoice line does.
func priceProjectSeconds(seconds, rate int, rules BillingRules) (int, error) {
	if seconds <= 0 {
		return 0, nil
	}
	amount, err := PriceCents(RoundBilled(seconds, rules), rate)
	if err != nil {
		return 0, err
	}
	return money.AddCents(0, amount)
}

// ClientProjects lists the work attached to a client card.
func (d *DB) ClientProjects(ctx context.Context, query appmodel.ClientScopeQuery) ([]appmodel.ClientProject, error) {
	if query.TeamID <= 0 || query.ClientID <= 0 {
		return nil, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx,
		`SELECT id, slug, name, color, archived FROM projects
		  WHERE team_id = ? AND client_id = ? ORDER BY archived ASC, name`,
		query.TeamID, query.ClientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []appmodel.ClientProject
	for rows.Next() {
		var item appmodel.ClientProject
		var archived int
		if err := rows.Scan(&item.ID, &item.Slug, &item.Name, &item.Color, &archived); err != nil {
			return nil, err
		}
		item.Archived = archived != 0
		out = append(out, item)
	}
	return out, rows.Err()
}

// ClientInvoices lists documents addressed to a client.
//
// Two ways an invoice can belong to a customer, and both are real: it either
// points at one of that customer's projects, or it names them — the second
// covers every invoice written before client cards existed, and the one the
// backfill had to read to build the cards in the first place.
func (d *DB) ClientInvoices(ctx context.Context, query appmodel.ClientScopeQuery, clientName string) ([]appmodel.ClientInvoice, error) {
	if query.TeamID <= 0 || query.ClientID <= 0 {
		return nil, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx,
		`SELECT i.id, i.number, i.period_start, i.period_end, i.status,
		        COALESCE(NULLIF(i.currency, ''), t.currency, 'RUB'),
		        COALESCE((SELECT SUM(l.amount_cents) FROM invoice_lines l WHERE l.invoice_id = i.id), 0)
		 FROM invoices i
		 JOIN teams t ON t.id = i.team_id
		 WHERE i.team_id = ?
		   AND (i.project_id IN (SELECT id FROM projects WHERE client_id = ?)
		        OR LOWER(TRIM(i.client_name)) = LOWER(?))
		 ORDER BY i.period_end DESC, i.id DESC`,
		query.TeamID, query.ClientID, strings.TrimSpace(clientName))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []appmodel.ClientInvoice
	for rows.Next() {
		var inv appmodel.ClientInvoice
		var total int64
		var start, end string
		if err := rows.Scan(&inv.ID, &inv.Number, &start, &end,
			&inv.Status, &inv.Currency, &total); err != nil {
			return nil, err
		}
		// The same reader the invoice list uses: the stored text carries a zone.
		if inv.PeriodStart, err = ScanTime(start); err != nil {
			return nil, err
		}
		if inv.PeriodEnd, err = ScanTime(end); err != nil {
			return nil, err
		}
		inv.TotalCents = int(total)
		out = append(out, inv)
	}
	return out, rows.Err()
}
