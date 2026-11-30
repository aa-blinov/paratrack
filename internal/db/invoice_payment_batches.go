package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/money"
	"github.com/aa-blinov/paratrack/internal/webhookport"
)

// RecordInvoicePaymentBatch records money received and optionally allocates
// part of it to several invoices. The unallocated remainder stays on the batch.
func (d *DB) RecordInvoicePaymentBatch(ctx context.Context, request appmodel.InvoicePaymentBatchRequest) (appmodel.InvoicePaymentBatchResult, error) {
	return d.recordInvoicePaymentBatch(ctx, request, true)
}

func (d *DB) recordInvoicePaymentBatch(ctx context.Context, request appmodel.InvoicePaymentBatchRequest, audit bool) (appmodel.InvoicePaymentBatchResult, error) {
	if request.TeamID <= 0 || request.CallerID <= 0 || request.AmountCents <= 0 {
		return appmodel.InvoicePaymentBatchResult{}, model.ErrPaymentAmount
	}
	allocations, err := normalizePaymentAllocations(request.Allocations)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	allocated, err := paymentAllocationTotal(allocations)
	if err != nil || allocated > request.AmountCents {
		return appmodel.InvoicePaymentBatchResult{}, model.ErrPaymentAmount
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockTeamFinance(ctx, tx, request.TeamID, request.CallerID); err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	when := d.currentTime().UTC()
	if _, err := paymentDateTx(ctx, tx, request.TeamID, request.PaidOn, when); err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	firstInvoice := int64(0)
	if len(allocations) > 0 {
		firstInvoice = allocations[0].InvoiceID
	}
	clientID, clientName, currency, err := paymentClientTx(ctx, tx, request.TeamID, request.ClientID, request.ClientName, request.Currency, firstInvoice)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	batchID, err := insertInvoicePaymentBatchTx(ctx, tx, request.TeamID, clientID, clientName, currency,
		request.PaidOn, request.AmountCents, request.Note, "manual", when, request.CallerID, 0)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	settled, err := applyInvoiceAllocationsTx(ctx, tx, d, request.TeamID, batchID, clientID, clientName, currency,
		request.PaidOn, request.Note, "manual", request.CallerID, when, allocations)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	if audit {
		meta := paymentAuditMeta(batchID, request.AmountCents, request.AmountCents-allocated, allocations)
		if err := auditInTx(ctx, tx, request.TeamID, request.CallerID, "invoice.payment", fmt.Sprintf("payment:%d", batchID), meta, FormatTime(when)); err != nil {
			return appmodel.InvoicePaymentBatchResult{}, err
		}
	}
	batch, err := invoicePaymentBatchViewTx(ctx, tx, request.TeamID, batchID)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	return appmodel.InvoicePaymentBatchResult{Batch: batch, SettledInvoiceIDs: settled}, nil
}

// AllocateInvoicePaymentBatch assigns part of a previously unallocated
// remainder without changing the original cash receipt.
func (d *DB) AllocateInvoicePaymentBatch(ctx context.Context, request appmodel.InvoicePaymentAllocationRequest) (appmodel.InvoicePaymentBatchResult, error) {
	if request.TeamID <= 0 || request.CallerID <= 0 || request.BatchID <= 0 {
		return appmodel.InvoicePaymentBatchResult{}, ErrNotFound
	}
	allocations, err := normalizePaymentAllocations(request.Allocations)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	if len(allocations) == 0 {
		return appmodel.InvoicePaymentBatchResult{}, model.ErrPaymentAmount
	}
	allocated, err := paymentAllocationTotal(allocations)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, model.ErrPaymentAmount
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockTeamFinance(ctx, tx, request.TeamID, request.CallerID); err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	batch, err := lockInvoicePaymentBatchTx(ctx, tx, request.TeamID, request.BatchID)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	when := d.currentTime().UTC()
	if _, err := paymentDateTx(ctx, tx, request.TeamID, batch.PaidOn, when); err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	_, _, unallocated, err := invoicePaymentBatchAmountsTx(ctx, tx, request.TeamID, batch.ID)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	if unallocated <= 0 || allocated > unallocated {
		return appmodel.InvoicePaymentBatchResult{}, model.ErrPaymentAmount
	}
	note := strings.TrimSpace(request.Note)
	if note == "" {
		note = batch.Note
	}
	settled, err := applyInvoiceAllocationsTx(ctx, tx, d, request.TeamID, batch.ID, batch.ClientID, batch.ClientName, batch.Currency,
		batch.PaidOn, note, batch.Source, request.CallerID, when, allocations)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	meta := paymentAuditMeta(batch.ID, allocated, unallocated-allocated, allocations)
	if err := auditInTx(ctx, tx, request.TeamID, request.CallerID, "invoice.payment.allocate", fmt.Sprintf("payment:%d", batch.ID), meta, FormatTime(when)); err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	view, err := invoicePaymentBatchViewTx(ctx, tx, request.TeamID, batch.ID)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return appmodel.InvoicePaymentBatchResult{}, err
	}
	return appmodel.InvoicePaymentBatchResult{Batch: view, SettledInvoiceIDs: settled}, nil
}

// ReverseInvoicePaymentBatch appends a negative receipt and reverses every
// allocation that has not already been reversed. Nothing is deleted.
func (d *DB) ReverseInvoicePaymentBatch(ctx context.Context, request appmodel.InvoicePaymentBatchReverseRequest) error {
	if request.TeamID <= 0 || request.CallerID <= 0 || request.BatchID <= 0 {
		return ErrNotFound
	}
	request.Note = strings.TrimSpace(request.Note)
	if request.Note == "" {
		return model.ErrPaymentReason
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockTeamFinance(ctx, tx, request.TeamID, request.CallerID); err != nil {
		return err
	}
	batch, err := lockInvoicePaymentBatchTx(ctx, tx, request.TeamID, request.BatchID)
	if err != nil {
		return err
	}
	when := d.currentTime().UTC()
	if _, err := paymentDateTx(ctx, tx, request.TeamID, batch.PaidOn, when); err != nil {
		return err
	}
	var reversed int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM invoice_payment_batches WHERE team_id = ? AND reverses = ?`, request.TeamID, batch.ID).Scan(&reversed); err != nil {
		return err
	}
	if reversed > 0 {
		return model.ErrPaymentAmount
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT p.id, p.invoice_id, p.amount_cents
		FROM invoice_payments p
		WHERE p.team_id = ? AND p.batch_id = ? AND p.amount_cents > 0
		  AND NOT EXISTS (SELECT 1 FROM invoice_payments r WHERE r.team_id = p.team_id AND r.reverses = p.id)
		ORDER BY p.invoice_id, p.id`, request.TeamID, batch.ID)
	if err != nil {
		return err
	}
	type allocation struct {
		id, invoiceID, amount int64
	}
	var allocations []allocation
	for rows.Next() {
		var a allocation
		if err := rows.Scan(&a.id, &a.invoiceID, &a.amount); err != nil {
			rows.Close()
			return err
		}
		allocations = append(allocations, a)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	invoiceIDs := make([]int64, 0, len(allocations))
	seen := map[int64]bool{}
	for _, a := range allocations {
		if !seen[a.invoiceID] {
			seen[a.invoiceID] = true
			invoiceIDs = append(invoiceIDs, a.invoiceID)
		}
	}
	sort.Slice(invoiceIDs, func(i, j int) bool { return invoiceIDs[i] < invoiceIDs[j] })
	for _, invoiceID := range invoiceIDs {
		var locked int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM invoices WHERE id = ? AND team_id = ? FOR UPDATE`, invoiceID, request.TeamID).Scan(&locked); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
	}
	if _, err := insertInvoicePaymentBatchTx(ctx, tx, request.TeamID, batch.ClientID, batch.ClientName, batch.Currency,
		batch.PaidOn, -batch.AmountCents, request.Note, "reversal", when, request.CallerID, batch.ID); err != nil {
		return err
	}
	for _, a := range allocations {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO invoice_payments (team_id, invoice_id, paid_on, amount_cents, note, source, created_at, reverses, batch_id, created_by)
			VALUES (?, ?, ?, ?, ?, 'reversal', ?, ?, ?, ?)`,
			request.TeamID, a.invoiceID, batch.PaidOn, -a.amount, request.Note, FormatTime(when), a.id, batch.ID, request.CallerID); err != nil {
			return err
		}
	}
	for _, invoiceID := range invoiceIDs {
		if err := recomputeInvoicePaymentStateTx(ctx, tx, request.TeamID, invoiceID, when); err != nil {
			return err
		}
	}
	meta := fmt.Sprintf("amount=%d allocations=%d", -batch.AmountCents, len(allocations))
	return auditAndCommitBatchReverse(ctx, tx, request.TeamID, request.CallerID, batch.ID, meta, when)
}

func auditAndCommitBatchReverse(ctx context.Context, tx *Tx, teamID, callerID, batchID int64, meta string, when time.Time) error {
	if err := auditInTx(ctx, tx, teamID, callerID, "invoice.payment.batch.reverse", fmt.Sprintf("payment:%d", batchID), meta, FormatTime(when)); err != nil {
		return err
	}
	return tx.Commit()
}

// ListInvoicePaymentBatches returns real batches and synthetic views for legacy
// journal rows. A synthetic batch always has zero unallocated remainder.
func (d *DB) ListInvoicePaymentBatches(ctx context.Context, teamID int64) ([]appmodel.InvoicePaymentBatchView, error) {
	if teamID <= 0 {
		return nil, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, team_id, COALESCE(client_id, 0), client_name, currency, paid_on, amount_cents, note, source, created_at, created_by, reverses
		FROM invoice_payment_batches WHERE team_id = ? ORDER BY paid_on, id`, teamID)
	if err != nil {
		return nil, err
	}
	var batches []model.InvoicePaymentBatch
	for rows.Next() {
		var b model.InvoicePaymentBatch
		var created string
		if err := rows.Scan(&b.ID, &b.TeamID, &b.ClientID, &b.ClientName, &b.Currency, &b.PaidOn, &b.AmountCents, &b.Note, &b.Source, &created, &b.CreatedBy, &b.Reverses); err != nil {
			rows.Close()
			return nil, err
		}
		if b.CreatedAt, err = ScanTime(created); err != nil {
			rows.Close()
			return nil, err
		}
		batches = append(batches, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	allocations, err := d.paymentAllocationRows(ctx, teamID)
	if err != nil {
		return nil, err
	}
	byBatch := map[int64][]appmodel.InvoicePaymentAllocationView{}
	legacy := map[int64]*appmodel.InvoicePaymentBatchView{}
	var legacyRows []paymentAllocationRow
	for _, a := range allocations {
		if a.batchID > 0 {
			byBatch[a.batchID] = append(byBatch[a.batchID], a.view)
			continue
		}
		legacyRows = append(legacyRows, a)
	}
	// Positive legacy rows are roots; their stornos are applied below.
	for _, a := range legacyRows {
		if a.view.Reverses != 0 || a.view.AmountCents <= 0 {
			continue
		}
		legacy[a.id] = &appmodel.InvoicePaymentBatchView{
			ClientName: a.clientName, Currency: a.currency, PaidOn: a.view.PaidOn,
			AmountCents: a.view.AmountCents, AllocatedCents: a.view.AmountCents, Note: a.note, Source: a.source, CreatedAt: a.view.CreatedAt,
			Allocations: []appmodel.InvoicePaymentAllocationView{a.view},
		}
	}
	for _, a := range legacyRows {
		if a.view.Reverses == 0 {
			continue
		}
		root := legacy[a.view.Reverses]
		if root == nil {
			continue
		}
		root.AmountCents += a.view.AmountCents
		root.AllocatedCents += a.view.AmountCents
		root.Allocations = append(root.Allocations, a.view)
	}
	for _, root := range legacy {
		root.UnallocatedCents = 0
		root.Reversed = root.AmountCents == 0
	}
	reversals := map[int64]int{}
	for _, batch := range batches {
		if batch.Reverses > 0 {
			reversals[batch.Reverses] += batch.AmountCents
		}
	}
	views := make([]appmodel.InvoicePaymentBatchView, 0, len(batches))
	for _, b := range batches {
		if b.Reverses != 0 {
			continue
		}
		effective := b.AmountCents + reversals[b.ID]
		allocated := 0
		for _, a := range byBatch[b.ID] {
			allocated += a.AmountCents
		}
		views = append(views, appmodel.InvoicePaymentBatchView{
			ID: b.ID, ClientID: b.ClientID, ClientName: b.ClientName, Currency: b.Currency,
			PaidOn: b.PaidOn, AmountCents: effective, AllocatedCents: allocated,
			UnallocatedCents: effective - allocated, Note: b.Note, Source: b.Source,
			CreatedAt: b.CreatedAt, Reversed: effective == 0, Allocations: byBatch[b.ID],
		})
	}
	for _, root := range legacy {
		views = append(views, *root)
	}
	sort.SliceStable(views, func(i, j int) bool {
		if views[i].PaidOn != views[j].PaidOn {
			return views[i].PaidOn < views[j].PaidOn
		}
		if views[i].ID != views[j].ID {
			return views[i].ID < views[j].ID
		}
		return views[i].CreatedAt.Before(views[j].CreatedAt)
	})
	return views, nil
}

type paymentAllocationRow struct {
	id                   int64
	view                 appmodel.InvoicePaymentAllocationView
	batchID              int64
	clientName, currency string
	note, source         string
}

func (d *DB) paymentAllocationRows(ctx context.Context, teamID int64) ([]paymentAllocationRow, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT p.id, p.invoice_id, i.number, p.paid_on, p.amount_cents, p.created_at, p.reverses,
		       COALESCE(p.batch_id, 0), i.client_name,
		       COALESCE(NULLIF(i.currency, ''), t.currency, 'RUB'), p.note, p.source
		FROM invoice_payments p
		JOIN invoices i ON i.id = p.invoice_id AND i.team_id = p.team_id
		JOIN teams t ON t.id = p.team_id
		WHERE p.team_id = ? ORDER BY p.paid_on, p.id`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []paymentAllocationRow
	for rows.Next() {
		var row paymentAllocationRow
		var created string
		if err := rows.Scan(&row.id, &row.view.InvoiceID, &row.view.InvoiceNumber, &row.view.PaidOn, &row.view.AmountCents, &created,
			&row.view.Reverses, &row.batchID, &row.clientName, &row.currency, &row.note, &row.source); err != nil {
			return nil, err
		}
		row.view.CreatedAt, err = ScanTime(created)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ListPaymentLedger returns one row per incoming-payment journal entry. Batch
// totals are never repeated per allocation; legacy rows keep their old shape.
func (d *DB) ListPaymentLedger(ctx context.Context, query appmodel.InvoiceExportQuery) ([]appmodel.PaymentLedgerRow, error) {
	if query.TeamID <= 0 {
		return nil, ErrNotFound
	}
	from, to := "", ""
	if !query.From.IsZero() {
		from = query.From.Format("2006-01-02")
	}
	if !query.To.IsZero() {
		to = query.To.Format("2006-01-02")
	}
	views, err := d.ListInvoicePaymentBatches(ctx, query.TeamID)
	if err != nil {
		return nil, err
	}
	byID := map[int64]appmodel.InvoicePaymentBatchView{}
	for _, view := range views {
		if view.ID > 0 {
			byID[view.ID] = view
		}
	}
	clientID := int64(0)
	if strings.TrimSpace(query.Client) != "" {
		_ = d.sql.QueryRowContext(ctx, `SELECT id FROM clients WHERE team_id = ? AND lower(name) = lower(?)`, query.TeamID, strings.TrimSpace(query.Client)).Scan(&clientID)
	}
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, COALESCE(client_id, 0), client_name, currency, paid_on, amount_cents, source, note, reverses
		FROM invoice_payment_batches WHERE team_id = ? ORDER BY paid_on, id`, query.TeamID)
	if err != nil {
		return nil, err
	}
	var out []appmodel.PaymentLedgerRow
	for rows.Next() {
		var id, client int64
		var name, currency, paidOn, source, note string
		var amount int
		var reverses int64
		if err := rows.Scan(&id, &client, &name, &currency, &paidOn, &amount, &source, &note, &reverses); err != nil {
			rows.Close()
			return nil, err
		}
		if from != "" && paidOn < from || to != "" && paidOn >= to {
			continue
		}
		if query.Client != "" && client != clientID && !strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(query.Client)) {
			continue
		}
		rootID := id
		if reverses > 0 {
			rootID = reverses
		}
		view := byID[rootID]
		numbers := paymentInvoiceNumbers(view.Allocations)
		out = append(out, appmodel.PaymentLedgerRow{
			PaidOn: paidOn, InvoiceNumber: numbers, Client: name,
			AmountCents: amount, Currency: currency, Source: source, Note: note,
			PaymentID: rootID, AllocatedCents: view.AllocatedCents, UnallocatedCents: view.UnallocatedCents,
		})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].PaymentID > 0 {
			out[i].ClientINN = d.paymentBatchINN(ctx, query.TeamID, byID[out[i].PaymentID].Allocations)
		}
	}
	legacy, err := d.sql.QueryContext(ctx, `
		SELECT p.paid_on, i.number, i.client_name, i.client_details, p.amount_cents,
		       COALESCE(NULLIF(i.currency, ''), t.currency, 'RUB'), p.source, p.note, COALESCE(i.project_id, 0)
		FROM invoice_payments p
		JOIN invoices i ON i.id = p.invoice_id AND i.team_id = p.team_id
		JOIN teams t ON t.id = p.team_id
		WHERE p.team_id = ? AND p.batch_id IS NULL ORDER BY p.paid_on, p.id`, query.TeamID)
	if err != nil {
		return nil, err
	}
	for legacy.Next() {
		var row appmodel.PaymentLedgerRow
		var details string
		var projectID int64
		if err := legacy.Scan(&row.PaidOn, &row.InvoiceNumber, &row.Client, &details, &row.AmountCents, &row.Currency, &row.Source, &row.Note, &projectID); err != nil {
			legacy.Close()
			return nil, err
		}
		if from != "" && row.PaidOn < from || to != "" && row.PaidOn >= to {
			continue
		}
		if query.Client != "" && !strings.EqualFold(strings.TrimSpace(row.Client), strings.TrimSpace(query.Client)) && !containsID(query.ClientProjects, projectID) {
			continue
		}
		row.ClientINN = model.ParseRequisites(details).INN
		row.AllocatedCents = row.AmountCents
		out = append(out, row)
	}
	err = legacy.Err()
	legacy.Close()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].PaidOn != out[j].PaidOn {
			return out[i].PaidOn < out[j].PaidOn
		}
		if out[i].InvoiceNumber != out[j].InvoiceNumber {
			return out[i].InvoiceNumber < out[j].InvoiceNumber
		}
		return out[i].PaymentID < out[j].PaymentID
	})
	return out, nil
}

func (d *DB) paymentBatchINN(ctx context.Context, teamID int64, allocations []appmodel.InvoicePaymentAllocationView) string {
	inn := ""
	seen := map[int64]bool{}
	for _, allocation := range allocations {
		if seen[allocation.InvoiceID] {
			continue
		}
		seen[allocation.InvoiceID] = true
		var details string
		if err := d.sql.QueryRowContext(ctx, `SELECT client_details FROM invoices WHERE id = ? AND team_id = ?`, allocation.InvoiceID, teamID).Scan(&details); err != nil {
			return ""
		}
		got := model.ParseRequisites(details).INN
		if got == "" {
			return ""
		}
		if inn != "" && inn != got {
			return ""
		}
		inn = got
	}
	return inn
}

func paymentInvoiceNumbers(allocations []appmodel.InvoicePaymentAllocationView) string {
	var numbers []string
	seen := map[string]bool{}
	for _, allocation := range allocations {
		if allocation.InvoiceNumber != "" && !seen[allocation.InvoiceNumber] {
			seen[allocation.InvoiceNumber] = true
			numbers = append(numbers, allocation.InvoiceNumber)
		}
	}
	sort.Strings(numbers)
	return strings.Join(numbers, "; ")
}

func containsID(ids []int64, want int64) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func normalizePaymentAllocations(input []appmodel.InvoicePaymentAllocationInput) ([]appmodel.InvoicePaymentAllocationInput, error) {
	out := append([]appmodel.InvoicePaymentAllocationInput(nil), input...)
	seen := map[int64]bool{}
	for _, allocation := range out {
		if allocation.InvoiceID <= 0 || allocation.AmountCents <= 0 || seen[allocation.InvoiceID] {
			return nil, model.ErrPaymentAmount
		}
		seen[allocation.InvoiceID] = true
	}
	sort.Slice(out, func(i, j int) bool { return out[i].InvoiceID < out[j].InvoiceID })
	return out, nil
}

func paymentAllocationTotal(allocations []appmodel.InvoicePaymentAllocationInput) (int, error) {
	total := 0
	for _, allocation := range allocations {
		next, err := money.AddCents(total, allocation.AmountCents)
		if err != nil {
			return 0, err
		}
		total = next
	}
	return total, nil
}

func paymentAuditMeta(batchID int64, amount, unallocated int, allocations []appmodel.InvoicePaymentAllocationInput) string {
	parts := make([]string, 0, len(allocations))
	for _, allocation := range allocations {
		parts = append(parts, fmt.Sprintf("%d:%d", allocation.InvoiceID, allocation.AmountCents))
	}
	return fmt.Sprintf("batch=%d amount=%d unallocated=%d invoices=%s", batchID, amount, unallocated, strings.Join(parts, ","))
}

func paymentDateTx(ctx context.Context, tx *Tx, teamID int64, day string, now time.Time) (time.Time, error) {
	loc, err := workspaceZone(ctx, tx, teamID)
	if err != nil {
		return time.Time{}, err
	}
	paidOn, err := time.ParseInLocation("2006-01-02", day, loc)
	if err != nil || paidOn.After(now.In(loc)) {
		return time.Time{}, model.ErrPaymentDate
	}
	if err := lockClosedPeriodSpan(ctx, tx, teamID, paidOn, paidOn.AddDate(0, 0, 1)); err != nil {
		return time.Time{}, err
	}
	return paidOn, nil
}

func paymentClientTx(ctx context.Context, tx *Tx, teamID, clientID int64, clientName, currency string, invoiceID int64) (int64, string, string, error) {
	clientName = strings.TrimSpace(clientName)
	currency = strings.TrimSpace(currency)
	if clientID <= 0 && clientName == "" && invoiceID > 0 {
		resolvedID, resolvedName, resolvedCurrency, err := invoicePaymentClientTx(ctx, tx, teamID, invoiceID)
		if err != nil {
			return 0, "", "", err
		}
		clientID, clientName, currency = resolvedID, resolvedName, resolvedCurrency
	}
	if clientID > 0 {
		var name, clientCurrency string
		err := tx.QueryRowContext(ctx, `SELECT name, currency FROM clients WHERE id = ? AND team_id = ?`, clientID, teamID).Scan(&name, &clientCurrency)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, "", "", ErrNotFound
		}
		if err != nil {
			return 0, "", "", err
		}
		clientName = name
		if currency == "" {
			currency = clientCurrency
		}
	} else if clientName != "" {
		var id int64
		var clientCurrency string
		err := tx.QueryRowContext(ctx, `SELECT id, currency FROM clients WHERE team_id = ? AND lower(name) = lower(?)`, teamID, clientName).Scan(&id, &clientCurrency)
		if err == nil {
			clientID = id
			if currency == "" {
				currency = clientCurrency
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return 0, "", "", err
		} else {
			// A client entity is still billed under its parent client card.
			err = tx.QueryRowContext(ctx, `SELECT client_id FROM client_entities WHERE team_id = ? AND lower(name) = lower(?)`, teamID, clientName).Scan(&clientID)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return 0, "", "", err
			}
			if clientID > 0 {
				var parentName, parentCurrency string
				if err := tx.QueryRowContext(ctx, `SELECT name, currency FROM clients WHERE id = ? AND team_id = ?`, clientID, teamID).Scan(&parentName, &parentCurrency); err != nil {
					return 0, "", "", err
				}
				clientName = parentName
				if currency == "" {
					currency = parentCurrency
				}
			}
		}
	}
	if clientName == "" && invoiceID == 0 {
		return 0, "", "", appmodel.ErrInvalidClient
	}
	if currency == "" {
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(currency, ''), 'RUB') FROM teams WHERE id = ?`, teamID).Scan(&currency); err != nil {
			return 0, "", "", err
		}
	}
	return clientID, clientName, strings.ToUpper(currency), nil
}

func invoicePaymentClientTx(ctx context.Context, tx *Tx, teamID, invoiceID int64) (int64, string, string, error) {
	var name, currency string
	var entityID, projectID int64
	err := tx.QueryRowContext(ctx, `
		SELECT i.client_name, COALESCE(NULLIF(i.currency, ''), t.currency, 'RUB'),
		       COALESCE(i.client_entity_id, 0), COALESCE(i.project_id, 0)
		FROM invoices i JOIN teams t ON t.id = i.team_id
		WHERE i.id = ? AND i.team_id = ?`, invoiceID, teamID).Scan(&name, &currency, &entityID, &projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", "", ErrNotFound
	}
	if err != nil {
		return 0, "", "", err
	}
	clientID := int64(0)
	if entityID > 0 {
		if err := tx.QueryRowContext(ctx, `SELECT client_id FROM client_entities WHERE id = ? AND team_id = ?`, entityID, teamID).Scan(&clientID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, "", "", err
		}
	}
	if clientID == 0 && projectID > 0 {
		if err := tx.QueryRowContext(ctx, `SELECT client_id FROM projects WHERE id = ? AND team_id = ?`, projectID, teamID).Scan(&clientID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, "", "", err
		}
	}
	if clientID == 0 {
		if err := tx.QueryRowContext(ctx, `SELECT id FROM clients WHERE team_id = ? AND lower(name) = lower(?)`, teamID, strings.TrimSpace(name)).Scan(&clientID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, "", "", err
		}
	}
	if clientID > 0 {
		if err := tx.QueryRowContext(ctx, `SELECT name FROM clients WHERE id = ? AND team_id = ?`, clientID, teamID).Scan(&name); err != nil {
			return 0, "", "", err
		}
	}
	return clientID, name, strings.ToUpper(currency), nil
}

func insertInvoicePaymentBatchTx(ctx context.Context, tx *Tx, teamID, clientID int64, clientName, currency, paidOn string, amount int, note, source string, at time.Time, createdBy, reverses int64) (int64, error) {
	var id int64
	var client any
	if clientID > 0 {
		client = clientID
	}
	err := tx.QueryRowContext(ctx, `
		INSERT INTO invoice_payment_batches (team_id, client_id, client_name, currency, paid_on, amount_cents, note, source, created_at, created_by, reverses)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		teamID, client, clientName, currency, paidOn, amount, strings.TrimSpace(note), source, FormatTime(at), createdBy, reverses).Scan(&id)
	return id, err
}

func lockInvoicePaymentBatchTx(ctx context.Context, tx *Tx, teamID, batchID int64) (model.InvoicePaymentBatch, error) {
	var b model.InvoicePaymentBatch
	var created string
	err := tx.QueryRowContext(ctx, `
		SELECT id, team_id, COALESCE(client_id, 0), client_name, currency, paid_on, amount_cents, note, source, created_at, created_by, reverses
		FROM invoice_payment_batches WHERE id = ? AND team_id = ? AND reverses = 0 FOR UPDATE`, batchID, teamID).
		Scan(&b.ID, &b.TeamID, &b.ClientID, &b.ClientName, &b.Currency, &b.PaidOn, &b.AmountCents, &b.Note, &b.Source, &created, &b.CreatedBy, &b.Reverses)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrNotFound
	}
	if err != nil {
		return b, err
	}
	b.CreatedAt, err = ScanTime(created)
	return b, err
}

func invoicePaymentBatchAmountsTx(ctx context.Context, tx *Tx, teamID, batchID int64) (int, int, int, error) {
	var received, allocated int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_cents), 0) FROM invoice_payment_batches WHERE team_id = ? AND (id = ? OR reverses = ?)`, teamID, batchID, batchID).Scan(&received); err != nil {
		return 0, 0, 0, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_cents), 0) FROM invoice_payments WHERE team_id = ? AND batch_id = ?`, teamID, batchID).Scan(&allocated); err != nil {
		return 0, 0, 0, err
	}
	return int(received), int(allocated), int(received - allocated), nil
}

func applyInvoiceAllocationsTx(ctx context.Context, tx *Tx, d *DB, teamID, batchID int64, clientID int64, clientName, currency, paidOn, note, source string, callerID int64, at time.Time, allocations []appmodel.InvoicePaymentAllocationInput) ([]int64, error) {
	var settled []int64
	for _, allocation := range allocations {
		var status string
		if err := tx.QueryRowContext(ctx, `
			SELECT i.status FROM invoices i
			WHERE i.id = ? AND i.team_id = ? FOR UPDATE`, allocation.InvoiceID, teamID).Scan(&status); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, ErrNotFound
			}
			return nil, err
		}
		if status != "sent" {
			return nil, model.ErrInvoiceNotPayable
		}
		resolvedID, resolvedName, resolvedCurrency, err := invoicePaymentClientTx(ctx, tx, teamID, allocation.InvoiceID)
		if err != nil {
			return nil, err
		}
		if resolvedCurrency != currency || !samePaymentClient(clientID, clientName, resolvedID, resolvedName) {
			return nil, model.ErrPaymentAmount
		}
		total, err := invoiceTotalCents(ctx, tx, allocation.InvoiceID)
		if err != nil {
			return nil, err
		}
		paid, err := invoicePaidCentsOf(ctx, tx, teamID, allocation.InvoiceID)
		if err != nil {
			return nil, err
		}
		remaining := total - paid
		if int64(allocation.AmountCents) > remaining {
			return nil, model.ErrPaymentAmount
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO invoice_payments (team_id, invoice_id, paid_on, amount_cents, note, source, created_at, batch_id, created_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			teamID, allocation.InvoiceID, paidOn, allocation.AmountCents, strings.TrimSpace(note), source, FormatTime(at), batchID, callerID); err != nil {
			return nil, err
		}
		if int64(allocation.AmountCents) == remaining {
			if _, err := tx.ExecContext(ctx, `UPDATE invoices SET status = 'paid', paid_at = ? WHERE id = ? AND team_id = ?`, FormatTime(at), allocation.InvoiceID, teamID); err != nil {
				return nil, err
			}
			if err := d.recordWebhookEventTx(ctx, tx, teamID, webhookport.InvoicePaidEvent{InvoiceID: allocation.InvoiceID, TeamID: teamID}, at); err != nil {
				return nil, err
			}
			settled = append(settled, allocation.InvoiceID)
		}
	}
	return settled, nil
}

func samePaymentClient(leftID int64, leftName string, rightID int64, rightName string) bool {
	if leftID > 0 && rightID > 0 {
		return leftID == rightID
	}
	return strings.EqualFold(strings.TrimSpace(leftName), strings.TrimSpace(rightName))
}

func recomputeInvoicePaymentStateTx(ctx context.Context, tx *Tx, teamID, invoiceID int64, at time.Time) error {
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM invoices WHERE id = ? AND team_id = ?`, invoiceID, teamID).Scan(&status); err != nil {
		return err
	}
	if status == "void" {
		return nil
	}
	total, err := invoiceTotalCents(ctx, tx, invoiceID)
	if err != nil {
		return err
	}
	paid, err := invoicePaidCentsOf(ctx, tx, teamID, invoiceID)
	if err != nil {
		return err
	}
	if total > 0 && paid >= total {
		_, err = tx.ExecContext(ctx, `UPDATE invoices SET status = 'paid', paid_at = COALESCE(paid_at, ?) WHERE id = ? AND team_id = ?`, FormatTime(at), invoiceID, teamID)
		return err
	}
	if status == "paid" {
		_, err = tx.ExecContext(ctx, `UPDATE invoices SET status = 'sent', paid_at = NULL WHERE id = ? AND team_id = ?`, invoiceID, teamID)
	}
	return err
}

func invoicePaymentBatchViewTx(ctx context.Context, tx *Tx, teamID, batchID int64) (appmodel.InvoicePaymentBatchView, error) {
	batch, err := lockInvoicePaymentBatchTx(ctx, tx, teamID, batchID)
	if err != nil {
		return appmodel.InvoicePaymentBatchView{}, err
	}
	received, allocated, unallocated, err := invoicePaymentBatchAmountsTx(ctx, tx, teamID, batchID)
	if err != nil {
		return appmodel.InvoicePaymentBatchView{}, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT p.invoice_id, i.number, p.paid_on, p.amount_cents, p.created_at, p.reverses
		FROM invoice_payments p JOIN invoices i ON i.id = p.invoice_id AND i.team_id = p.team_id
		WHERE p.team_id = ? AND p.batch_id = ? ORDER BY p.paid_on, p.id`, teamID, batchID)
	if err != nil {
		return appmodel.InvoicePaymentBatchView{}, err
	}
	defer rows.Close()
	view := appmodel.InvoicePaymentBatchView{
		ID: batch.ID, ClientID: batch.ClientID, ClientName: batch.ClientName, Currency: batch.Currency,
		PaidOn: batch.PaidOn, AmountCents: received, AllocatedCents: allocated, UnallocatedCents: unallocated,
		Note: batch.Note, Source: batch.Source, CreatedAt: batch.CreatedAt, Reversed: received == 0,
	}
	for rows.Next() {
		var allocation appmodel.InvoicePaymentAllocationView
		var created string
		if err := rows.Scan(&allocation.InvoiceID, &allocation.InvoiceNumber, &allocation.PaidOn, &allocation.AmountCents, &created, &allocation.Reverses); err != nil {
			return appmodel.InvoicePaymentBatchView{}, err
		}
		allocation.CreatedAt, err = ScanTime(created)
		if err != nil {
			return appmodel.InvoicePaymentBatchView{}, err
		}
		view.Allocations = append(view.Allocations, allocation)
	}
	return view, rows.Err()
}
