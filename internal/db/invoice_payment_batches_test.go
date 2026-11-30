package db

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

func paymentBatchInvoice(t *testing.T, d *DB, ctx context.Context, teamID, ownerID int64, number, client string, amount int) model.Invoice {
	t.Helper()
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	inv, err := d.CreateInvoice(ctx, appmodel.InvoiceCreateRequest{
		TeamID: teamID, CallerID: ownerID, Number: number, Client: client,
		Start: start, End: start.AddDate(0, 0, 1),
		Lines: []model.InvoiceLine{{Label: "Работа", Seconds: 3600, RateCents: amount, AmountCents: amount}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkInvoiceSentOnce(ctx, appmodel.InvoiceMutationRequest{TeamID: teamID, InvoiceID: inv.ID, CallerID: ownerID}); err != nil {
		t.Fatal(err)
	}
	return inv
}

func TestInvoicePaymentBatchAllocatesAcrossInvoicesAndRemainderLater(t *testing.T) {
	d := openTestDB(t)
	teamID := seedTeam(t, d, "Платежи", "payment-batches")
	ownerID := teamOwner(t, d, teamID)
	ctx := requestctx.WithActor(t.Context(), ownerID)
	first := paymentBatchInvoice(t, d, ctx, teamID, ownerID, "INV-BATCH-1", "Клиент", 100000)
	second := paymentBatchInvoice(t, d, ctx, teamID, ownerID, "INV-BATCH-2", "Клиент", 80000)
	third := paymentBatchInvoice(t, d, ctx, teamID, ownerID, "INV-BATCH-3", "Клиент", 50000)

	result, err := d.RecordInvoicePaymentBatch(ctx, appmodel.InvoicePaymentBatchRequest{
		TeamID: teamID, CallerID: ownerID, ClientName: "Клиент", PaidOn: "2026-09-10", AmountCents: 150000, Note: "перевод",
		Allocations: []appmodel.InvoicePaymentAllocationInput{
			{InvoiceID: first.ID, AmountCents: 100000},
			{InvoiceID: second.ID, AmountCents: 30000},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Batch.AllocatedCents != 130000 || result.Batch.UnallocatedCents != 20000 || len(result.SettledInvoiceIDs) != 1 || result.SettledInvoiceIDs[0] != first.ID {
		t.Fatalf("initial batch = %+v", result)
	}
	assertInvoiceStatus(t, d, teamID, first.ID, "paid")
	assertInvoiceStatus(t, d, teamID, second.ID, "sent")
	assertInvoiceStatus(t, d, teamID, third.ID, "sent")

	allocated, err := d.AllocateInvoicePaymentBatch(ctx, appmodel.InvoicePaymentAllocationRequest{
		TeamID: teamID, CallerID: ownerID, BatchID: result.Batch.ID,
		Allocations: []appmodel.InvoicePaymentAllocationInput{{InvoiceID: second.ID, AmountCents: 20000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if allocated.Batch.UnallocatedCents != 0 || allocated.Batch.AllocatedCents != 150000 {
		t.Fatalf("allocated batch = %+v", allocated.Batch)
	}
	assertInvoiceStatus(t, d, teamID, second.ID, "sent")

	var rows int
	if err := d.TestSQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM invoice_payments WHERE batch_id = ?`, result.Batch.ID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 3 {
		t.Fatalf("allocation rows = %d, want 3", rows)
	}
	if total, _, err := d.PaidCentsInMonth(ctx, teamID, "2026-09-01", "2026-10-01"); err != nil || total != 150000 {
		t.Fatalf("cash for September = %d, %v; want 150000 once", total, err)
	}
	if owed, _, err := d.OutstandingCents(ctx, teamID); err != nil || owed != 80000 {
		t.Fatalf("outstanding = %d, %v; want 30000 on the second and 50000 on the third", owed, err)
	}
	var audits int
	if err := d.TestSQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_log WHERE team_id = ? AND action IN ('invoice.payment', 'invoice.payment.allocate')`, teamID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 2 {
		t.Fatalf("payment audit rows = %d, want 2", audits)
	}
}

func TestInvoicePaymentBatchCanKeepAndReverseUnallocatedCash(t *testing.T) {
	d := openTestDB(t)
	teamID := seedTeam(t, d, "Остаток", "payment-remainder")
	ownerID := teamOwner(t, d, teamID)
	ctx := requestctx.WithActor(t.Context(), ownerID)
	result, err := d.RecordInvoicePaymentBatch(ctx, appmodel.InvoicePaymentBatchRequest{
		TeamID: teamID, CallerID: ownerID, ClientName: "Клиент", PaidOn: "2026-09-10", AmountCents: 40000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Batch.AllocatedCents != 0 || result.Batch.UnallocatedCents != 40000 {
		t.Fatalf("unallocated batch = %+v", result.Batch)
	}
	if total, _, err := d.PaidCentsInMonth(ctx, teamID, "2026-09-01", "2026-10-01"); err != nil || total != 40000 {
		t.Fatalf("cash before reversal = %d, %v", total, err)
	}
	if err := d.ReverseInvoicePaymentBatch(ctx, appmodel.InvoicePaymentBatchReverseRequest{
		TeamID: teamID, CallerID: ownerID, BatchID: result.Batch.ID, Note: "возврат",
	}); err != nil {
		t.Fatal(err)
	}
	batches, err := d.ListInvoicePaymentBatches(ctx, teamID)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 || !batches[0].Reversed || batches[0].AmountCents != 0 || batches[0].UnallocatedCents != 0 {
		t.Fatalf("reversed batches = %+v", batches)
	}
	if total, _, err := d.PaidCentsInMonth(ctx, teamID, "2026-09-01", "2026-10-01"); err != nil || total != 0 {
		t.Fatalf("cash after reversal = %d, %v", total, err)
	}
	if err := d.ReverseInvoicePaymentBatch(ctx, appmodel.InvoicePaymentBatchReverseRequest{
		TeamID: teamID, CallerID: ownerID, BatchID: result.Batch.ID, Note: "ещё раз",
	}); !errors.Is(err, model.ErrPaymentAmount) {
		t.Fatalf("second reversal = %v, want ErrPaymentAmount", err)
	}
}

func TestInvoicePaymentBatchRejectsInvalidAllocationsAtomically(t *testing.T) {
	d := openTestDB(t)
	teamID := seedTeam(t, d, "Проверки", "payment-validation")
	ownerID := teamOwner(t, d, teamID)
	ctx := requestctx.WithActor(t.Context(), ownerID)
	first := paymentBatchInvoice(t, d, ctx, teamID, ownerID, "INV-BATCH-10", "Клиент", 100000)
	second := paymentBatchInvoice(t, d, ctx, teamID, ownerID, "INV-BATCH-11", "Клиент", 100000)
	other := paymentBatchInvoice(t, d, ctx, teamID, ownerID, "INV-BATCH-12", "Другой", 100000)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	usd, err := d.CreateInvoice(ctx, appmodel.InvoiceCreateRequest{
		TeamID: teamID, CallerID: ownerID, Number: "INV-BATCH-USD", Client: "Клиент", Start: start, End: start.AddDate(0, 0, 1),
		Lines: []model.InvoiceLine{{Label: "Работа", Seconds: 3600, RateCents: 100000, AmountCents: 100000, Currency: "USD"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkInvoiceSentOnce(ctx, appmodel.InvoiceMutationRequest{TeamID: teamID, InvoiceID: usd.ID, CallerID: ownerID}); err != nil {
		t.Fatal(err)
	}

	cases := []appmodel.InvoicePaymentBatchRequest{
		{ClientName: "Клиент", AmountCents: 100000, Allocations: []appmodel.InvoicePaymentAllocationInput{{InvoiceID: first.ID, AmountCents: 60000}, {InvoiceID: second.ID, AmountCents: 60000}}},
		{ClientName: "Клиент", AmountCents: 100000, Allocations: []appmodel.InvoicePaymentAllocationInput{{InvoiceID: first.ID, AmountCents: 100001}}},
		{ClientName: "Клиент", AmountCents: 100000, Allocations: []appmodel.InvoicePaymentAllocationInput{{InvoiceID: other.ID, AmountCents: 10000}}},
		{ClientName: "Клиент", Currency: "USD", AmountCents: 100000, Allocations: []appmodel.InvoicePaymentAllocationInput{{InvoiceID: first.ID, AmountCents: 10000}}},
		{ClientName: "Клиент", AmountCents: 100000, Allocations: []appmodel.InvoicePaymentAllocationInput{{InvoiceID: first.ID, AmountCents: 10000}, {InvoiceID: first.ID, AmountCents: 10000}}},
	}
	for i, request := range cases {
		request.TeamID, request.CallerID, request.PaidOn = teamID, ownerID, "2026-09-10"
		if _, err := d.RecordInvoicePaymentBatch(ctx, request); !errors.Is(err, model.ErrPaymentAmount) {
			t.Fatalf("case %d: err = %v, want ErrPaymentAmount", i, err)
		}
	}
	var batches, payments int
	if err := d.TestSQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM invoice_payment_batches WHERE team_id = ?`, teamID).Scan(&batches); err != nil {
		t.Fatal(err)
	}
	if err := d.TestSQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM invoice_payments WHERE team_id = ?`, teamID).Scan(&payments); err != nil {
		t.Fatal(err)
	}
	if batches != 0 || payments != 0 {
		t.Fatalf("refused batches left %d batches and %d allocations", batches, payments)
	}
}

func TestInvoicePaymentAllocationReversalKeepsCashAndMovesItToRemainder(t *testing.T) {
	d := openTestDB(t)
	teamID := seedTeam(t, d, "Сторно", "payment-storno")
	ownerID := teamOwner(t, d, teamID)
	ctx := requestctx.WithActor(t.Context(), ownerID)
	inv := paymentBatchInvoice(t, d, ctx, teamID, ownerID, "INV-BATCH-20", "Клиент", 100000)
	result, err := d.RecordInvoicePaymentBatch(ctx, appmodel.InvoicePaymentBatchRequest{
		TeamID: teamID, CallerID: ownerID, ClientName: "Клиент", PaidOn: "2026-09-10", AmountCents: 100000,
		Allocations: []appmodel.InvoicePaymentAllocationInput{{InvoiceID: inv.ID, AmountCents: 100000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var paymentID int64
	if err := d.TestSQL().QueryRowContext(ctx, `SELECT id FROM invoice_payments WHERE batch_id = ?`, result.Batch.ID).Scan(&paymentID); err != nil {
		t.Fatal(err)
	}
	if err := d.ReverseInvoicePayment(ctx, appmodel.InvoicePaymentReverseRequest{
		TeamID: teamID, InvoiceID: inv.ID, PaymentID: paymentID, CallerID: ownerID, Note: "ошибка",
	}); err != nil {
		t.Fatal(err)
	}
	assertInvoiceStatus(t, d, teamID, inv.ID, "sent")
	batches, err := d.ListInvoicePaymentBatches(ctx, teamID)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 || batches[0].AllocatedCents != 0 || batches[0].UnallocatedCents != 100000 {
		t.Fatalf("batch after allocation storno = %+v", batches)
	}
	if total, _, err := d.PaidCentsInMonth(ctx, teamID, "2026-09-01", "2026-10-01"); err != nil || total != 100000 {
		t.Fatalf("cash after allocation storno = %d, %v; received cash must stay", total, err)
	}
	if err := d.ReverseInvoicePayment(ctx, appmodel.InvoicePaymentReverseRequest{
		TeamID: teamID, InvoiceID: inv.ID, PaymentID: paymentID, CallerID: ownerID, Note: "ещё раз",
	}); !errors.Is(err, model.ErrPaymentAmount) {
		t.Fatalf("second allocation reversal = %v", err)
	}
}

func TestLegacyInvoicePaymentIsSyntheticBatch(t *testing.T) {
	d := openTestDB(t)
	teamID := seedTeam(t, d, "История", "legacy-payment")
	ownerID := teamOwner(t, d, teamID)
	ctx := requestctx.WithActor(t.Context(), ownerID)
	inv := paymentBatchInvoice(t, d, ctx, teamID, ownerID, "INV-BATCH-30", "Клиент", 100000)
	if _, err := d.TestSQL().ExecContext(ctx, `
		INSERT INTO invoice_payments (team_id, invoice_id, paid_on, amount_cents, note, source, created_at)
		VALUES (?, ?, '2026-09-10', 25000, 'старая запись', 'manual', ?)`, teamID, inv.ID, FormatTime(time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	batches, err := d.ListInvoicePaymentBatches(ctx, teamID)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 || batches[0].ID != 0 || batches[0].AmountCents != 25000 || batches[0].UnallocatedCents != 0 {
		t.Fatalf("legacy batches = %+v", batches)
	}
	if total, _, err := d.PaidCentsInMonth(ctx, teamID, "2026-09-01", "2026-10-01"); err != nil || total != 25000 {
		t.Fatalf("legacy cash = %d, %v", total, err)
	}
}

func TestInvoicePaymentBatchSurvivesWorkspaceRoundTrip(t *testing.T) {
	ctx := t.Context()
	d := openTestDB(t)
	teamID := seedTeam(t, d, "Выгрузка", "payment-roundtrip")
	ownerID := teamOwner(t, d, teamID)
	actorCtx := requestctx.WithActor(ctx, ownerID)
	first := paymentBatchInvoice(t, d, actorCtx, teamID, ownerID, "INV-BATCH-40", "Клиент", 100000)
	second := paymentBatchInvoice(t, d, actorCtx, teamID, ownerID, "INV-BATCH-41", "Клиент", 80000)
	_, err := d.RecordInvoicePaymentBatch(actorCtx, appmodel.InvoicePaymentBatchRequest{
		TeamID: teamID, CallerID: ownerID, ClientName: "Клиент", PaidOn: "2026-09-10", AmountCents: 150000,
		Allocations: []appmodel.InvoicePaymentAllocationInput{{InvoiceID: first.ID, AmountCents: 100000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	file, err := exportFile(ctx, d, appmodel.WorkspaceExportRequest{TeamID: teamID, CallerID: ownerID})
	if err != nil {
		t.Fatal(err)
	}
	restored, err := restoreFile(ctx, d, ownerID, file)
	if err != nil {
		t.Fatal(err)
	}
	batches, err := d.ListInvoicePaymentBatches(ctx, restored.TeamID)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 || batches[0].AmountCents != 150000 || batches[0].AllocatedCents != 100000 || batches[0].UnallocatedCents != 50000 {
		t.Fatalf("restored batches = %+v", batches)
	}
	if len(batches[0].Allocations) != 1 || batches[0].Allocations[0].InvoiceNumber != first.Number {
		t.Fatalf("restored allocations = %+v", batches[0].Allocations)
	}
	_ = second
}

func assertInvoiceStatus(t *testing.T, d *DB, teamID, invoiceID int64, want string) {
	t.Helper()
	var got string
	if err := d.TestSQL().QueryRowContext(t.Context(), `SELECT status FROM invoices WHERE id = ? AND team_id = ?`, invoiceID, teamID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("invoice %d status = %q, want %q", invoiceID, got, want)
	}
}
