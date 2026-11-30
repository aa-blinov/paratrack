package web

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

func TestInvoicePaymentBatchFormAllocatesRemainderAndReverses(t *testing.T) {
	e := newAPIEnv(t)
	e.register("batch-payments@x.test")
	sql := e.db.TestSQL()
	var teamID, ownerID int64
	if err := sql.QueryRowContext(t.Context(), `SELECT u.id, m.team_id FROM users u JOIN memberships m ON m.user_id = u.id WHERE u.email = 'batch-payments@x.test'`).Scan(&ownerID, &teamID); err != nil {
		t.Fatal(err)
	}
	ctx := requestctx.WithActor(t.Context(), ownerID)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	create := func(number string, amount int) model.Invoice {
		t.Helper()
		inv, err := e.db.CreateInvoice(ctx, appmodel.InvoiceCreateRequest{
			TeamID: teamID, CallerID: ownerID, Number: number, Client: "Клиент", Start: start, End: start.AddDate(0, 0, 1),
			Lines: []model.InvoiceLine{{Label: "Работа", Seconds: 3600, RateCents: amount, AmountCents: amount}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := e.db.MarkInvoiceSentOnce(ctx, appmodel.InvoiceMutationRequest{TeamID: teamID, InvoiceID: inv.ID, CallerID: ownerID}); err != nil {
			t.Fatal(err)
		}
		return inv
	}
	first := create("INV-BATCH-WEB-1", 20000)
	second := create("INV-BATCH-WEB-2", 10000)

	post := func(path string, form url.Values) {
		t.Helper()
		resp := e.do("POST", path, form, nil)
		resp.Body.Close()
		if resp.StatusCode != 303 {
			t.Fatalf("POST %s = %d, want redirect", path, resp.StatusCode)
		}
	}
	post("/invoices/payments", url.Values{
		"amount": {"250,50"}, "paid_on": {"2026-09-10"}, "client_name": {"Клиент"}, "currency": {"RUB"}, "note": {"перевод"},
		"allocations[0][invoice_id]": {fmt.Sprint(first.ID)}, "allocations[0][amount]": {"200"},
		"allocations[1][invoice_id]": {fmt.Sprint(second.ID)}, "allocations[1][amount]": {"30"},
	})
	batches, err := e.db.ListInvoicePaymentBatches(ctx, teamID)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 || batches[0].AmountCents != 25050 || batches[0].AllocatedCents != 23000 || batches[0].UnallocatedCents != 2050 {
		t.Fatalf("batches after form = %+v", batches)
	}
	status := func(id int64) string {
		t.Helper()
		var got string
		if err := sql.QueryRowContext(t.Context(), `SELECT status FROM invoices WHERE id = ?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if status(first.ID) != "paid" || status(second.ID) != "sent" {
		t.Fatalf("statuses after batch = %q, %q", status(first.ID), status(second.ID))
	}

	page := reactData[invoicesPage](t, readBody(t, e.do("GET", "/invoices", nil, nil)))
	if !page.CanRecordPayment || len(page.PaymentBatches) != 1 || page.PaymentBatches[0].UnallocatedCents != 2050 || len(page.PaymentInvoices) != 1 {
		t.Fatalf("invoice page payment data = %+v", page)
	}

	ledger := readBody(t, e.do("GET", "/invoices/payments.csv?export_from=2026-09-01&export_to=2026-09-30", nil, nil))
	if !strings.Contains(ledger, "250.50,RUB,manual") || !strings.Contains(ledger, ",20.50") || !strings.Contains(ledger, first.Number+"; "+second.Number) {
		t.Fatalf("payment ledger:\n%s", ledger)
	}

	post(fmt.Sprintf("/invoices/payments/%d/allocate", batches[0].ID), url.Values{
		"allocations[0][invoice_id]": {fmt.Sprint(second.ID)}, "allocations[0][amount]": {"20,50"}, "note": {"доплата"},
	})
	batches, err = e.db.ListInvoicePaymentBatches(ctx, teamID)
	if err != nil {
		t.Fatal(err)
	}
	if batches[0].UnallocatedCents != 0 || batches[0].AllocatedCents != 25050 {
		t.Fatalf("batch after later allocation = %+v", batches[0])
	}

	post(fmt.Sprintf("/invoices/payments/%d/reverse", batches[0].ID), url.Values{"note": {"ошибка"}})
	if status(first.ID) != "sent" || status(second.ID) != "sent" {
		t.Fatalf("statuses after batch reversal = %q, %q", status(first.ID), status(second.ID))
	}
	var cash int
	if err := sql.QueryRowContext(t.Context(), `SELECT COALESCE(SUM(amount_cents), 0) FROM invoice_payment_batches WHERE team_id = ?`, teamID).Scan(&cash); err != nil {
		t.Fatal(err)
	}
	if cash != 0 {
		t.Fatalf("cash after full reversal = %d", cash)
	}
}
