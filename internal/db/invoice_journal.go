package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
)

// invoiceTotalCents is what the invoice's lines add up to: the amount owed.
func invoiceTotalCents(ctx context.Context, q queryRower, invoiceID int64) (int64, error) {
	var total int64
	err := q.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(amount_cents), 0) FROM invoice_lines WHERE invoice_id = ?`, invoiceID).Scan(&total)
	return total, err
}

// invoicePaidCentsOf is what the journal already holds for the invoice.
func invoicePaidCentsOf(ctx context.Context, q queryRower, teamID, invoiceID int64) (int64, error) {
	var paid int64
	err := q.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(amount_cents), 0) FROM invoice_payments WHERE team_id = ? AND invoice_id = ?`,
		teamID, invoiceID).Scan(&paid)
	return paid, err
}

// recordRemainingPaymentTx books what the client still owes as one journal entry,
// so marking an invoice paid leaves a payment behind (FIN-08). Nothing is booked
// when the journal already covers the invoice.
func recordRemainingPaymentTx(ctx context.Context, tx *Tx, teamID, invoiceID int64, source string, at time.Time, createdBy int64) error {
	total, err := invoiceTotalCents(ctx, tx, invoiceID)
	if err != nil {
		return err
	}
	paid, err := invoicePaidCentsOf(ctx, tx, teamID, invoiceID)
	if err != nil {
		return err
	}
	remaining := total - paid
	if remaining <= 0 {
		return nil
	}
	clientID, clientName, currency, err := invoicePaymentClientTx(ctx, tx, teamID, invoiceID)
	if err != nil {
		return err
	}
	batchID, err := insertInvoicePaymentBatchTx(ctx, tx, teamID, clientID, clientName, currency,
		at.Format("2006-01-02"), int(remaining), "", source, at, createdBy, 0)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO invoice_payments (team_id, invoice_id, paid_on, amount_cents, note, source, created_at, batch_id, created_by) VALUES (?, ?, ?, ?, '', ?, ?, ?, ?)`,
		teamID, invoiceID, at.Format("2006-01-02"), remaining, source, FormatTime(at), batchID, createdBy)
	return err
}

// RecordInvoicePayment books a payment the manager typed in. When it covers what
// is still owed, the invoice becomes paid in the same transaction (FIN-08). Only a
// sent invoice takes payments: a draft is not owed yet, a paid one is settled.
func (d *DB) RecordInvoicePayment(ctx context.Context, request appmodel.InvoicePaymentRequest) (bool, error) {
	if request.TeamID <= 0 || request.InvoiceID <= 0 || request.CallerID <= 0 {
		return false, ErrNotFound
	}
	result, err := d.recordInvoicePaymentBatch(ctx, appmodel.InvoicePaymentBatchRequest{
		TeamID: request.TeamID, CallerID: request.CallerID, PaidOn: request.PaidOn,
		AmountCents: request.AmountCents, Note: request.Note,
		Allocations: []appmodel.InvoicePaymentAllocationInput{{InvoiceID: request.InvoiceID, AmountCents: request.AmountCents}},
	}, false)
	if err != nil {
		return false, err
	}
	for _, invoiceID := range result.SettledInvoiceIDs {
		if invoiceID == request.InvoiceID {
			return true, nil
		}
	}
	return false, nil
}

// ListInvoicePayments returns the journal of one invoice, or of every invoice of
// the workspace when invoiceID is zero, in the order the money arrived.
func (d *DB) ListInvoicePayments(ctx context.Context, teamID, invoiceID int64) ([]model.InvoicePayment, error) {
	if teamID <= 0 {
		return nil, ErrNotFound
	}
	q := `SELECT id, team_id, invoice_id, paid_on, amount_cents, note, source, created_at, reverses, COALESCE(batch_id, 0), created_by FROM invoice_payments WHERE team_id = ?`
	args := []any{teamID}
	if invoiceID > 0 {
		q += ` AND invoice_id = ?`
		args = append(args, invoiceID)
	}
	q += ` ORDER BY paid_on, id`
	rows, err := d.sql.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.InvoicePayment
	for rows.Next() {
		var p model.InvoicePayment
		var created string
		if err := rows.Scan(&p.ID, &p.TeamID, &p.InvoiceID, &p.PaidOn, &p.AmountCents, &p.Note, &p.Source, &created, &p.Reverses, &p.BatchID, &p.CreatedBy); err != nil {
			return nil, err
		}
		if p.CreatedAt, err = ScanTime(created); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// attachPayments hands each invoice its journal, read once for the whole list.
func (d *DB) attachPayments(ctx context.Context, teamID int64, details []appmodel.InvoiceDetails) ([]appmodel.InvoiceDetails, error) {
	payments, err := d.ListInvoicePayments(ctx, teamID, 0)
	if err != nil {
		return nil, err
	}
	byInvoice := make(map[int64][]model.InvoicePayment)
	for _, p := range payments {
		byInvoice[p.InvoiceID] = append(byInvoice[p.InvoiceID], p)
	}
	for i := range details {
		details[i].Payments = byInvoice[details[i].Invoice.ID]
	}
	return details, nil
}

// PaidCentsInMonth sums the payment journal over a month of paid_on dates.
// The sum a person earned is the journal, not invoice status: partially paid
// documents paid partly.
func (d *DB) PaidCentsInMonth(ctx context.Context, teamID int64, fromDay, toDay string) (int, string, error) {
	if teamID <= 0 {
		return 0, "", ErrNotFound
	}
	var total int
	var currency string
	err := d.sql.QueryRowContext(ctx, `
		WITH cash AS (
			SELECT amount_cents, paid_on, currency FROM invoice_payment_batches WHERE team_id = ?
			UNION ALL
			SELECT p.amount_cents, p.paid_on, COALESCE(NULLIF(i.currency, ''), t.currency, 'RUB')
			FROM invoice_payments p
			JOIN invoices i ON i.id = p.invoice_id AND i.team_id = p.team_id
			JOIN teams t ON t.id = p.team_id
			WHERE p.team_id = ? AND p.batch_id IS NULL
		)
		SELECT COALESCE(SUM(c.amount_cents), 0), (SELECT currency FROM teams WHERE id = ?)
		FROM cash c
		WHERE c.paid_on >= ? AND c.paid_on < ?
		  AND c.currency = COALESCE(NULLIF((SELECT currency FROM teams WHERE id = ?), ''), 'RUB')`,
		teamID, teamID, teamID, fromDay, toDay, teamID).Scan(&total, &currency)
	if err != nil {
		return 0, "", fmt.Errorf("sum invoice payments for team %d: %w", teamID, err)
	}
	return total, currency, nil
}

// OutstandingCents is what the workspace is still owed: every line of a sent
// document minus what its journal holds. The overview shows it beside the
// collected money, because «заработано 22 400 ₽» alone reads as a month's
// revenue while 100 800 ₽ of issued work waits unpaid.
func (d *DB) OutstandingCents(ctx context.Context, teamID int64) (int, string, error) {
	if teamID <= 0 {
		return 0, "", ErrNotFound
	}
	var total int64
	var currency string
	err := d.sql.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(
		   (SELECT COALESCE(SUM(l.amount_cents), 0) FROM invoice_lines l WHERE l.invoice_id = i.id)
		 - (SELECT COALESCE(SUM(p.amount_cents), 0) FROM invoice_payments p WHERE p.team_id = i.team_id AND p.invoice_id = i.id)
		 ), 0), (SELECT currency FROM teams WHERE id = ?)
		 FROM invoices i WHERE i.team_id = ? AND i.status = 'sent'`,
		teamID, teamID).Scan(&total, &currency)
	if err != nil {
		return 0, "", fmt.Errorf("sum outstanding invoices for team %d: %w", teamID, err)
	}
	return int(total), currency, nil
}

// ReverseInvoicePayment books a storno of a payment entered by mistake: a
// negative entry of the same amount, dated today, with the reason as its note.
// The journal only grows, so the mistake stays visible. A payment dated into
// a closed month is not reversed, and a paid invoice goes back to sent.
func (d *DB) ReverseInvoicePayment(ctx context.Context, request appmodel.InvoicePaymentReverseRequest) error {
	if request.TeamID <= 0 || request.InvoiceID <= 0 || request.PaymentID <= 0 || request.CallerID <= 0 {
		return ErrNotFound
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockTeamFinance(ctx, tx, request.TeamID, request.CallerID); err != nil {
		return err
	}
	var batchID int64
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(batch_id, 0) FROM invoice_payments WHERE id = ? AND invoice_id = ? AND team_id = ?`,
		request.PaymentID, request.InvoiceID, request.TeamID).Scan(&batchID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if batchID > 0 {
		if _, err := lockInvoicePaymentBatchTx(ctx, tx, request.TeamID, batchID); err != nil {
			return err
		}
	}
	var locked int
	if err := tx.QueryRowContext(ctx,
		`SELECT 1 FROM invoices WHERE id = ? AND team_id = ? FOR UPDATE`, request.InvoiceID, request.TeamID).Scan(&locked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	var paidOnText, source string
	var amount int64
	if err := tx.QueryRowContext(ctx,
		`SELECT paid_on, amount_cents, source FROM invoice_payments WHERE id = ? AND invoice_id = ? AND team_id = ?`,
		request.PaymentID, request.InvoiceID, request.TeamID).Scan(&paidOnText, &amount, &source); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	var reversed int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM invoice_payments WHERE team_id = ? AND reverses = ?`, request.TeamID, request.PaymentID).Scan(&reversed); err != nil {
		return err
	}
	if amount <= 0 || source == "reversal" || reversed > 0 {
		return model.ErrPaymentAmount
	}
	loc, err := workspaceZone(ctx, tx, request.TeamID)
	if err != nil {
		return err
	}
	paidOn, err := time.ParseInLocation("2006-01-02", paidOnText, loc)
	if err != nil {
		return fmt.Errorf("parse payment day %q: %w", paidOnText, err)
	}
	if err := lockClosedPeriodSpan(ctx, tx, request.TeamID, paidOn, paidOn.AddDate(0, 0, 1)); err != nil {
		return err
	}
	// The storno is dated the day of the payment it reverses: the mistake is
	// taken out of the month it was booked in (open, as checked above), not
	// moved into this one, so the cash book of that month nets to zero.
	now := d.currentTime()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO invoice_payments (team_id, invoice_id, paid_on, amount_cents, note, source, created_at, reverses, batch_id, created_by)
		 VALUES (?, ?, ?, ?, ?, 'reversal', ?, ?, ?, ?)`,
		request.TeamID, request.InvoiceID, paidOnText, -amount, request.Note, FormatTime(now.UTC()), request.PaymentID, batchID, request.CallerID); err != nil {
		return err
	}
	if err := recomputeInvoicePaymentStateTx(ctx, tx, request.TeamID, request.InvoiceID, now); err != nil {
		return err
	}
	return tx.Commit()
}
