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
	"github.com/aa-blinov/paratrack/internal/webhookport"
)

// Invoice persistence and reads.

// Shared invoice records are defined in the application model package.
type Invoice = model.Invoice
type InvoiceLine = model.InvoiceLine
type InvoiceOptions = appmodel.InvoiceOptions
type UnbilledProject = appmodel.UnbilledProject

// CreateInvoice builds an invoice with its lines in one shot.
func (d *DB) CreateInvoice(ctx context.Context, request appmodel.InvoiceCreateRequest) (Invoice, error) {
	teamID, callerID := request.TeamID, request.CallerID
	number, clientName := request.Number, request.Client
	start, end, notes, lines := request.Start, request.End, request.Notes, request.Lines
	if number == "" {
		return Invoice{}, fmt.Errorf("number is required")
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Invoice{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, err := lockTeamManager(ctx, tx, teamID, callerID); err != nil {
		return Invoice{}, err
	}
	currency, err := invoiceCurrency(ctx, tx, teamID, lines)
	if err != nil {
		return Invoice{}, err
	}

	// The document stands on its own here too: the buyer's реквизиты and the
	// agreement come from the card, as they do on the form's own path.
	var cardDetails, cardContract string
	if name := strings.TrimSpace(clientName); name != "" {
		err := tx.QueryRowContext(ctx, `SELECT details, contract FROM clients WHERE team_id = ? AND name = ?`, teamID, name).Scan(&cardDetails, &cardContract)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return Invoice{}, fmt.Errorf("read the client card: %w", err)
		}
	}
	now := FormatTime(d.currentTime().UTC())
	var invID int64
	err = tx.QueryRowContext(ctx,
		`INSERT INTO invoices (team_id, number, client_name, period_start, period_end, status, notes, currency, created_at, client_details, contract)
		 VALUES (?, ?, ?, ?, ?, 'draft', ?, ?, ?, ?, ?) RETURNING id`,
		teamID, number, clientName, FormatTime(start), FormatTime(end), notes, currency, now,
		strings.TrimSpace(cardDetails), strings.TrimSpace(cardContract)).Scan(&invID)
	if err != nil {
		if isUniqueViolation(err) {
			return Invoice{}, ErrDuplicate
		}
		return Invoice{}, err
	}
	if err := insertLines(ctx, tx, teamID, invID, lines); err != nil {
		return Invoice{}, err
	}
	invoice, err := getInvoice(ctx, tx, teamID, invID, true)
	if err != nil {
		return Invoice{}, err
	}
	if err := tx.Commit(); err != nil {
		return Invoice{}, err
	}
	return invoice, nil
}

// NextInvoiceNumber returns "INV-YYYY-NNN" for the team.
func (d *DB) NextInvoiceNumber(ctx context.Context, teamID int64) (string, error) {
	return d.nextInvoiceNumber(ctx, teamID, d.currentTime())
}

func (d *DB) nextInvoiceNumber(ctx context.Context, teamID int64, at time.Time) (string, error) {
	rules, err := d.TeamBilling(ctx, teamID)
	if err != nil {
		return "", err
	}
	return nextInvoiceNumberWithRules(ctx, d.sql, teamID, rules, at)
}

// billedInvoiceNumbersInPeriod lists the invoices that stamped sessions of
// this window, newest first, capped at a handful: the refusal names documents,
// it is not a report. Runs inside the creation transaction, so its answer
// matches the rows the draft builder just considered.
func billedInvoiceNumbersInPeriod(ctx context.Context, queryer invoiceQueryer, teamID int64, start, end time.Time, projectID int64) ([]string, error) {
	q := `
		SELECT DISTINCT inv.number
		FROM sessions s
		JOIN invoices inv ON inv.id = s.invoice_id
		WHERE s.start_at >= ? AND s.start_at < ? AND s.invoice_id IS NOT NULL
		  AND s.team_id = ? AND inv.team_id = ?`
	args := []any{FormatTime(start), FormatTime(end), teamID, teamID}
	if projectID > 0 {
		q += ` AND EXISTS (SELECT 1 FROM activities x WHERE x.id = s.activity_id AND x.project_id = ?)`
		args = append(args, projectID)
	}
	q += ` ORDER BY inv.number DESC LIMIT 3`
	rows, err := queryer.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var number string
		if err := rows.Scan(&number); err != nil {
			return nil, err
		}
		out = append(out, number)
	}
	return out, rows.Err()
}

// nextInvoiceNumberWithRules uses its caller's queryer so invoice creation
// never checks out a second pool connection while holding the workspace lock.
func nextInvoiceNumberWithRules(ctx context.Context, queryer invoiceQueryer, teamID int64, rules BillingRules, at time.Time) (string, error) {
	return nextInvoiceNumberWithPrefix(ctx, queryer, teamID, rules.InvoicePrefix, at)
}

// nextInvoiceNumberWithPrefix allocates the next number of one series. Every
// company of a client has its own prefix, and the maximum is read per prefix,
// so two series never consume each other's numbers.
func nextInvoiceNumberWithPrefix(ctx context.Context, queryer invoiceQueryer, teamID int64, prefixName string, at time.Time) (string, error) {
	year := at.Year()
	prefix := fmt.Sprintf("%s-%d-", prefixName, year)
	var maxNum int
	err := queryer.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(CAST(SUBSTR(number, LENGTH(?) + 1) AS INTEGER)), 0)
		 FROM invoices WHERE team_id = ? AND number LIKE ?`,
		prefix, teamID, prefix+"%").Scan(&maxNum)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%03d", prefix, maxNum+1), nil
}

// invoiceEntity loads the company a draft is addressed to, and refuses one that
// belongs to another workspace or another client card: the id comes from a form.
func invoiceEntity(ctx context.Context, queryer invoiceQueryer, teamID, entityID int64) (clientEntityRow, error) {
	if entityID <= 0 {
		return clientEntityRow{}, nil
	}
	var row clientEntityRow
	err := queryer.QueryRowContext(ctx,
		`SELECT id, client_id, name, details, contract, number_prefix, archived
		   FROM client_entities WHERE id = ? AND team_id = ?`,
		entityID, teamID).Scan(&row.ID, &row.ClientID, &row.Name, &row.Details, &row.Contract, &row.NumberPrefix, &row.Archived)
	if errors.Is(err, sql.ErrNoRows) {
		return clientEntityRow{}, ErrNotFound
	}
	if err != nil {
		return clientEntityRow{}, err
	}
	if row.Archived != 0 {
		return clientEntityRow{}, model.ErrForbidden
	}
	return row, nil
}

// clientEntityRow is what an invoice takes from a company of the client.
type clientEntityRow struct {
	ID                      int64
	ClientID                int64
	Name, Details, Contract string
	NumberPrefix            string
	Archived                int
}

// ListInvoices returns the team's invoices, newest first.
func (d *DB) ListInvoices(ctx context.Context, teamID int64) ([]Invoice, error) {
	rows, err := d.sql.QueryContext(ctx,
		`SELECT id, team_id, number, client_name, period_start, period_end, status, notes, due_date, payment_url, COALESCE(NULLIF(currency, ''), (SELECT t.currency FROM teams t WHERE t.id = invoices.team_id), 'RUB'), seller_details, client_details, vat_note, vat_rate, COALESCE(project_id, 0), client_email, receipt, by_person, created_at, revision, unapproved_weeks, issued_on, contract
		 FROM invoices WHERE team_id = ? ORDER BY created_at DESC`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Invoice
	for rows.Next() {
		inv, err := scanInvoice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// GetInvoice fetches one invoice inside a team.
func (d *DB) GetInvoice(ctx context.Context, query appmodel.InvoiceLookupQuery) (Invoice, error) {
	if query.TeamID <= 0 || query.InvoiceID <= 0 {
		return Invoice{}, ErrNotFound
	}
	return getInvoice(ctx, d.sql, query.TeamID, query.InvoiceID, false)
}

func getInvoice(ctx context.Context, queryer invoiceQueryer, teamID, id int64, lock bool) (Invoice, error) {
	query := `SELECT id, team_id, number, client_name, period_start, period_end, status, notes, due_date, payment_url, COALESCE(NULLIF(currency, ''), (SELECT t.currency FROM teams t WHERE t.id = invoices.team_id), 'RUB'), seller_details, client_details, vat_note, vat_rate, COALESCE(project_id, 0), client_email, receipt, by_person, created_at, revision, unapproved_weeks, issued_on, contract
		 FROM invoices WHERE id = ? AND team_id = ?`
	if lock {
		query += ` FOR UPDATE`
	}
	row := queryer.QueryRowContext(ctx, query, id, teamID)
	inv, err := scanInvoice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Invoice{}, ErrNotFound
	}
	return inv, err
}

// listInvoiceLines loads line items for an invoice created or scoped by its caller.
func listInvoiceLines(ctx context.Context, queryer invoiceQueryer, invoiceID int64) ([]InvoiceLine, error) {
	rows, err := queryer.QueryContext(ctx,
		`SELECT id, invoice_id, label, detail, seconds, rate_cents, amount_cents
		 FROM invoice_lines WHERE invoice_id = ? ORDER BY id`, invoiceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InvoiceLine
	for rows.Next() {
		var l InvoiceLine
		if err := rows.Scan(&l.ID, &l.InvoiceID, &l.Label, &l.Detail, &l.Seconds, &l.RateCents, &l.AmountCents); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// CreateInvoiceDraft snapshots current billable time and stamps the selected
// sessions within the same transaction as the invoice and line inserts.
func (d *DB) CreateInvoiceDraft(ctx context.Context, request appmodel.InvoiceDraftRequest) (Invoice, []InvoiceLine, error) {
	teamID, callerID := request.TeamID, request.CallerID
	clientName, notes := request.Client, request.Notes
	start, end := request.Start, request.End
	options := request.Options
	projectID, byPerson := options.ProjectID, options.ByPerson
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Invoice{}, nil, fmt.Errorf("begin invoice creation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockInvoiceWorkspace(ctx, tx, teamID, callerID); err != nil {
		return Invoice{}, nil, err
	}
	now := d.currentTime()
	if err := lockClosedPeriodSpan(ctx, tx, teamID, start, end); err != nil {
		return Invoice{}, nil, err
	}
	rules, err := billingRules(ctx, tx, teamID)
	if err != nil {
		return Invoice{}, nil, fmt.Errorf("load invoice rules: %w", err)
	}
	lines, err := buildInvoiceLines(ctx, tx, rules, teamID, start, end, projectID, 0, now, invoiceLineBuildOptions{
		byPerson: byPerson, lockRows: true,
	})
	if err != nil {
		return Invoice{}, nil, fmt.Errorf("build invoice lines: %w", err)
	}
	if len(lines) == 0 || (request.UnpricedIsNothing && linesHaveNoPrice(lines)) {
		// "Nothing to bill" reads as "wrong dates" when the truth is that
		// the period was billed already. Name the invoice that holds this
		// time, so the next step is one click instead of a search. An
		// unpriced period is the other reason: neither the project nor its
		// people carry a rate, so the hours would make a document asking
		// for nothing.
		if numbers, err := billedInvoiceNumbersInPeriod(ctx, tx, teamID, start, end, projectID); err == nil && len(numbers) > 0 {
			return Invoice{}, nil, model.NewAlreadyBilledInPeriodError(numbers)
		}
		return Invoice{}, nil, model.ErrNoBillableTime
	}
	currency, err := invoiceCurrency(ctx, tx, teamID, lines)
	if err != nil {
		return Invoice{}, nil, err
	}
	// A company of the client bills under its own series: procurement matches a
	// number to the company that pays, and three companies sharing one series
	// is what the group complained about.
	entity, err := invoiceEntity(ctx, tx, teamID, options.ClientEntityID)
	if err != nil {
		return Invoice{}, nil, err
	}
	numberPrefix := rules.InvoicePrefix
	if entity.NumberPrefix != "" {
		numberPrefix = entity.NumberPrefix
	}
	number, err := nextInvoiceNumberWithPrefix(ctx, tx, teamID, numberPrefix, now)
	if err != nil {
		return Invoice{}, nil, fmt.Errorf("allocate invoice number: %w", err)
	}
	var sellerDetails, vatNote string
	var vatRate int64
	if err := tx.QueryRowContext(ctx, `SELECT requisites, vat_note, vat_rate FROM teams WHERE id = ?`, teamID).Scan(&sellerDetails, &vatNote, &vatRate); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Invoice{}, nil, ErrNotFound
		}
		return Invoice{}, nil, err
	}
	// The document is addressed to the company, not to the card: its name is the
	// buyer, its реквизиты are printed, and its agreement wins when it names one.
	if entity.ID > 0 {
		clientName = entity.Name
		if entity.Details != "" {
			options.ClientDetails = entity.Details
		}
		if entity.Contract != "" {
			options.Contract = entity.Contract
		}
	}
	// The document has to stand on its own: a buyer reads it months later, and
	// the реквизиты and the agreement in it come from the client's card when
	// the form left them empty. Measured on the stand: the card held the ИНН,
	// the КПП and the contract, and the invoice printed none of them, so the
	// accountant could not post it.
	if name := strings.TrimSpace(clientName); name != "" {
		var cardDetails, cardContract string
		err := tx.QueryRowContext(ctx,
			`SELECT details, contract FROM clients WHERE team_id = ? AND name = ?`,
			teamID, name).Scan(&cardDetails, &cardContract)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return Invoice{}, nil, fmt.Errorf("read the client card: %w", err)
		}
		if strings.TrimSpace(options.ClientDetails) == "" {
			options.ClientDetails = strings.TrimSpace(cardDetails)
		}
		if strings.TrimSpace(options.Contract) == "" {
			options.Contract = strings.TrimSpace(cardContract)
		}
	}
	createdAt := FormatTime(now.UTC())
	var invoiceID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO invoices (team_id, number, client_name, period_start, period_end, status, notes,
			currency, seller_details, client_details, contract, vat_note, vat_rate, project_id, client_email, by_person, created_at, revision, client_entity_id, due_date)
		VALUES (?, ?, ?, ?, ?, 'draft', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?) RETURNING id`,
		teamID, number, strings.TrimSpace(clientName), FormatTime(start), FormatTime(end), strings.TrimSpace(notes),
		currency, sellerDetails, strings.TrimSpace(options.ClientDetails), strings.TrimSpace(options.Contract), vatNote, vatRate,
		nullableInt64(projectID), strings.TrimSpace(options.ClientEmail), boolInt(byPerson), createdAt, nullableInt64(entity.ID),
		strings.TrimSpace(request.DueDate),
	).Scan(&invoiceID)
	if err != nil {
		if isUniqueViolation(err) {
			return Invoice{}, nil, ErrDuplicate
		}
		return Invoice{}, nil, err
	}
	if request.UnapprovedWeeks != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE invoices SET unapproved_weeks = ? WHERE id = ?`, *request.UnapprovedWeeks, invoiceID); err != nil {
			return Invoice{}, nil, fmt.Errorf("record unapproved weeks: %w", err)
		}
	}
	if err := insertLines(ctx, tx, teamID, invoiceID, lines); err != nil {
		return Invoice{}, nil, err
	}
	if options.RememberClient && projectID > 0 {
		// A project with a client card reads the client from the card, and
		// the card serves every project of that client: it changes only when
		// the manager ticks it, through the same rule as a draft edit. A
		// project without a card keeps its own copy, as before.
		hasCard, err := projectHasClientCardTx(ctx, tx, teamID, projectID)
		if err != nil {
			return Invoice{}, nil, err
		}
		switch {
		case hasCard && options.UpdateClientCard:
			if err := updateClientCardTx(ctx, tx, teamID, projectID, clientName, options.ClientEmail, options.ClientDetails, createdAt); err != nil {
				return Invoice{}, nil, err
			}
		case !hasCard:
			// No card yet: the client gets one, found by name or made, and the
			// project points at it. The card is the one place a client is
			// kept; an existing card only has its empty fields filled.
			if err := linkProjectClientCardTx(ctx, tx, teamID, projectID, clientName, options.ClientEmail, options.ClientDetails, createdAt); err != nil {
				return Invoice{}, nil, err
			}
		}
	}
	if err := d.recordWebhookEventTx(ctx, tx, teamID, webhookport.InvoiceCreatedEvent{InvoiceID: invoiceID, Number: number, Client: strings.TrimSpace(clientName)}, now); err != nil {
		return Invoice{}, nil, err
	}
	inv, err := getInvoice(ctx, tx, teamID, invoiceID, true)
	if err != nil {
		return Invoice{}, nil, err
	}
	storedLines, err := listInvoiceLines(ctx, tx, invoiceID)
	if err != nil {
		return Invoice{}, nil, err
	}
	for i := range storedLines {
		if i < len(lines) {
			storedLines[i].Currency = lines[i].Currency
			storedLines[i].ProjectID = lines[i].ProjectID
		}
	}
	if err := tx.Commit(); err != nil {
		return Invoice{}, nil, fmt.Errorf("commit invoice creation: %w", err)
	}
	return inv, storedLines, nil
}

// ListInvoiceDetails loads invoice snapshots with their lines for one team.
func (d *DB) ListInvoiceDetails(ctx context.Context, teamID int64) ([]appmodel.InvoiceDetails, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT i.id, i.team_id, i.number, i.client_name, i.period_start, i.period_end, i.status, i.notes, i.due_date,
			i.payment_url, COALESCE(NULLIF(i.currency, ''), (SELECT t.currency FROM teams t WHERE t.id = i.team_id), 'RUB'),
			i.seller_details, i.client_details, i.vat_note, i.vat_rate, COALESCE(i.project_id, 0), i.client_email,
			i.receipt, i.by_person, i.created_at, i.revision, i.issued_on, i.contract,
			l.id, l.invoice_id, l.label, l.detail, l.seconds, l.rate_cents, l.amount_cents
		FROM invoices i LEFT JOIN invoice_lines l ON l.invoice_id = i.id
		WHERE i.team_id = ? ORDER BY i.created_at DESC, l.id`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	details, err := scanInvoiceDetails(rows)
	if err != nil {
		return nil, err
	}
	return d.attachPayments(ctx, teamID, details)
}

func scanInvoiceDetails(rows *sql.Rows) ([]appmodel.InvoiceDetails, error) {
	details := make([]appmodel.InvoiceDetails, 0)
	indices := make(map[int64]int)
	var err error
	for rows.Next() {
		var inv Invoice
		var start, end, created string
		var paymentURL sql.NullString
		var byPerson int
		var lineID, lineInvoiceID, seconds, rate, amount sql.NullInt64
		var label, detail sql.NullString
		if err := rows.Scan(&inv.ID, &inv.TeamID, &inv.Number, &inv.ClientName,
			&start, &end, &inv.Status, &inv.Notes, &inv.DueDate, &paymentURL, &inv.Currency,
			&inv.SellerDetails, &inv.ClientDetails, &inv.VATNote, &inv.VATRate, &inv.ProjectID,
			&inv.ClientEmail, &inv.Receipt, &byPerson, &created, &inv.Revision, &inv.IssuedOn,
			&inv.Contract, &lineID, &lineInvoiceID, &label, &detail, &seconds, &rate, &amount); err != nil {
			return nil, err
		}
		inv.PeriodStart, err = ScanTime(start)
		if err != nil {
			return nil, fmt.Errorf("parse invoice period start: %w", err)
		}
		inv.PeriodEnd, err = ScanTime(end)
		if err != nil {
			return nil, fmt.Errorf("parse invoice period end: %w", err)
		}
		inv.CreatedAt, err = ScanTime(created)
		if err != nil {
			return nil, fmt.Errorf("parse invoice creation time: %w", err)
		}
		inv.PaymentURL = paymentURL.String
		inv.ByPerson = byPerson == 1
		index, ok := indices[inv.ID]
		if !ok {
			index = len(details)
			indices[inv.ID] = index
			details = append(details, appmodel.InvoiceDetails{Invoice: inv})
		}
		if lineID.Valid {
			details[index].Lines = append(details[index].Lines, InvoiceLine{
				ID: lineID.Int64, InvoiceID: lineInvoiceID.Int64, Label: label.String,
				Detail: detail.String, Seconds: int(seconds.Int64), RateCents: int(rate.Int64), AmountCents: int(amount.Int64),
			})
		}
	}
	return details, rows.Err()
}

// GetInvoiceDetails returns an invoice and its frozen lines, scoped to a team.
func (d *DB) GetInvoiceDetails(ctx context.Context, query appmodel.InvoiceLookupQuery) (appmodel.InvoiceDetails, error) {
	if query.TeamID <= 0 || query.InvoiceID <= 0 {
		return appmodel.InvoiceDetails{}, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx, `
		SELECT i.id, i.team_id, i.number, i.client_name, i.period_start, i.period_end, i.status, i.notes, i.due_date,
			i.payment_url, COALESCE(NULLIF(i.currency, ''), (SELECT t.currency FROM teams t WHERE t.id = i.team_id), 'RUB'),
			i.seller_details, i.client_details, i.vat_note, i.vat_rate, COALESCE(i.project_id, 0), i.client_email,
			i.receipt, i.by_person, i.created_at, i.revision, i.issued_on, i.contract,
			l.id, l.invoice_id, l.label, l.detail, l.seconds, l.rate_cents, l.amount_cents
		FROM invoices i LEFT JOIN invoice_lines l ON l.invoice_id = i.id
		WHERE i.team_id = ? AND i.id = ? ORDER BY l.id`, query.TeamID, query.InvoiceID)
	if err != nil {
		return appmodel.InvoiceDetails{}, err
	}
	defer rows.Close()
	details, err := scanInvoiceDetails(rows)
	if err != nil {
		return appmodel.InvoiceDetails{}, fmt.Errorf("load invoice details: %w", err)
	}
	if len(details) == 0 {
		return appmodel.InvoiceDetails{}, ErrNotFound
	}
	payments, err := d.ListInvoicePayments(ctx, query.TeamID, query.InvoiceID)
	if err != nil {
		return appmodel.InvoiceDetails{}, err
	}
	details[0].Payments = payments
	return details[0], nil
}

func lockInvoiceWorkspace(ctx context.Context, tx *Tx, teamID, callerID int64) error {
	if _, _, err := lockTeamManager(ctx, tx, teamID, callerID); err != nil {
		return err
	}
	return nil
}

func scanInvoice(row interface{ Scan(...any) error }) (Invoice, error) {
	var inv Invoice
	var start, end, created string
	var paymentURL sql.NullString
	var byPerson int
	var unapproved sql.NullInt64
	err := row.Scan(&inv.ID, &inv.TeamID, &inv.Number, &inv.ClientName,
		&start, &end, &inv.Status, &inv.Notes, &inv.DueDate, &paymentURL, &inv.Currency,
		&inv.SellerDetails, &inv.ClientDetails, &inv.VATNote, &inv.VATRate, &inv.ProjectID,
		&inv.ClientEmail, &inv.Receipt, &byPerson, &created, &inv.Revision, &unapproved, &inv.IssuedOn,
		&inv.Contract)
	if err != nil {
		return Invoice{}, err
	}
	inv.PeriodStart, err = ScanTime(start)
	if err != nil {
		return Invoice{}, fmt.Errorf("parse invoice period start: %w", err)
	}
	inv.PeriodEnd, err = ScanTime(end)
	if err != nil {
		return Invoice{}, fmt.Errorf("parse invoice period end: %w", err)
	}
	inv.CreatedAt, err = ScanTime(created)
	if err != nil {
		return Invoice{}, fmt.Errorf("parse invoice creation time: %w", err)
	}
	inv.PaymentURL = paymentURL.String
	inv.ByPerson = byPerson == 1
	if unapproved.Valid {
		weeks := int(unapproved.Int64)
		inv.UnapprovedWeeks = &weeks
	}
	return inv, nil
}

func projectHasClientCardTx(ctx context.Context, tx *Tx, teamID, projectID int64) (bool, error) {
	var has bool
	err := tx.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM projects p JOIN clients cl ON cl.id = p.client_id AND cl.team_id = p.team_id WHERE p.id = ? AND p.team_id = ?)`,
		projectID, teamID).Scan(&has)
	return has, err
}

// updateClientCardTx writes an invoice's email and details to the client card
// of its project. The invoice must name that client: another name typed into
// the form would otherwise put a different company's numbers on this card,
// and every later invoice to it would carry them. Empty fields leave the
// card's own, and the card is never renamed from an invoice.
func updateClientCardTx(ctx context.Context, tx *Tx, teamID, projectID int64, clientName, email, details, at string) error {
	res, err := tx.ExecContext(ctx,
		`UPDATE clients SET email = COALESCE(NULLIF(?, ''), email), details = COALESCE(NULLIF(?, ''), details), updated_at = ?
		  WHERE team_id = ? AND id = (SELECT client_id FROM projects WHERE id = ? AND team_id = ?) AND name = ?`,
		strings.TrimSpace(email), strings.TrimSpace(details), at, teamID, projectID, teamID, strings.TrimSpace(clientName))
	if err != nil {
		return fmt.Errorf("update client card: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	var cardName string
	if err := tx.QueryRowContext(ctx,
		`SELECT cl.name FROM projects p JOIN clients cl ON cl.id = p.client_id AND cl.team_id = p.team_id WHERE p.id = ? AND p.team_id = ?`,
		projectID, teamID).Scan(&cardName); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ErrNoClientCard
		}
		return err
	}
	return &model.ClientCardMismatchError{Card: cardName}
}

// linkProjectClientCardTx gives a project without a client card the card of
// the client an invoice named: the existing card of that name, or a new one.
// It writes only the card's empty fields, so a card serving other projects is
// never overwritten from here.
func linkProjectClientCardTx(ctx context.Context, tx *Tx, teamID, projectID int64, clientName, email, details, at string) error {
	name := strings.TrimSpace(clientName)
	if name == "" {
		return nil
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO clients (team_id, name, email, details, currency, notes, created_at, updated_at)
		 VALUES (?, ?, ?, ?, '', '', ?, ?)
		 ON CONFLICT (team_id, name) DO UPDATE SET
		   email = CASE WHEN clients.email = '' THEN excluded.email ELSE clients.email END,
		   details = CASE WHEN clients.details = '' THEN excluded.details ELSE clients.details END`,
		teamID, name, strings.TrimSpace(email), strings.TrimSpace(details), at, at); err != nil {
		return fmt.Errorf("find or make the client card: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE projects SET client_id = (SELECT id FROM clients WHERE team_id = ? AND name = ?) WHERE id = ? AND team_id = ? AND client_id IS NULL`,
		teamID, name, projectID, teamID); err != nil {
		return fmt.Errorf("link the project to its client card: %w", err)
	}
	return nil
}
