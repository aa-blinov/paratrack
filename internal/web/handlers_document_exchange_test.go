package web

import (
	"bytes"
	"net/http"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/documentformat"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

func TestInvoiceExchangePackageIsVerifiable(t *testing.T) {
	e := newAPIEnv(t)
	e.register("exchange-owner@x.test")
	var ownerID, teamID int64
	if err := e.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT u.id, m.team_id FROM users u JOIN memberships m ON m.user_id = u.id WHERE u.email = 'exchange-owner@x.test'`).Scan(&ownerID, &teamID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.TestSQL().ExecContext(t.Context(),
		`UPDATE teams SET requisites = ?, vat_rate = 20 WHERE id = ?`,
		"ООО Продавец\nИНН 7707083893\nКПП 770701001\nАдрес: Москва, Летняя 1", teamID); err != nil {
		t.Fatal(err)
	}
	ctx := requestctx.WithActor(t.Context(), ownerID)
	start := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	inv, err := e.db.CreateInvoice(ctx, appmodel.InvoiceCreateRequest{
		TeamID: teamID, CallerID: ownerID, Number: "INV-EXCHANGE-1", Client: "ООО Покупатель",
		Start: start, End: start.AddDate(0, 0, 1),
		Lines: []model.InvoiceLine{{Label: "Разработка", Seconds: 7200, RateCents: 10000, AmountCents: 20000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.TestSQL().ExecContext(t.Context(),
		`UPDATE invoices SET seller_details = ?, client_details = ? WHERE id = ?`,
		"ООО Продавец\nИНН 7707083893\nКПП 770701001\nАдрес: Москва, Летняя 1",
		"ООО Покупатель\nИНН 7736050003\nКПП 773601001\nАдрес: Москва, Тверская 2", inv.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.db.MarkInvoiceSentOnce(ctx, appmodel.InvoiceMutationRequest{TeamID: teamID, InvoiceID: inv.ID, CallerID: ownerID}); err != nil {
		t.Fatal(err)
	}
	var sellerDetails, clientDetails string
	if err := e.db.TestSQL().QueryRowContext(t.Context(), `SELECT seller_details, client_details FROM invoices WHERE id = ?`, inv.ID).Scan(&sellerDetails, &clientDetails); err != nil {
		t.Fatal(err)
	}
	if model.ParseRequisites(sellerDetails).INN == "" || model.ParseRequisites(clientDetails).INN == "" {
		t.Fatalf("issued details lost INN: seller=%q buyer=%q", sellerDetails, clientDetails)
	}

	response := e.do("GET", "/invoices/"+itoa64(inv.ID)+"/exchange.zip?profile=all&accept_gates=1", nil, nil)
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("exchange status=%d body=%s", response.StatusCode, readBody(t, response))
	}
	if got := response.Header.Get("Content-Type"); got != "application/zip" {
		t.Fatalf("content type = %q", got)
	}
	var archive bytes.Buffer
	if _, err := archive.ReadFrom(response.Body); err != nil {
		t.Fatal(err)
	}
	if err := documentformat.Verify(archive.Bytes()); err != nil {
		t.Fatalf("generated package does not verify: %v", err)
	}
	if response.Header.Get("X-Content-SHA256") == "" {
		t.Fatal("package hash header is missing")
	}

	refused := e.do("GET", "/invoices/"+itoa64(inv.ID)+"/exchange.zip?profile=all", nil, nil)
	refused.Body.Close()
	if refused.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing gate status=%d, want 400", refused.StatusCode)
	}
}

func TestInvoiceExchangeRefusesDrafts(t *testing.T) {
	e := newAPIEnv(t)
	e.register("exchange-draft@x.test")
	var ownerID, teamID int64
	if err := e.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT u.id, m.team_id FROM users u JOIN memberships m ON m.user_id = u.id WHERE u.email = 'exchange-draft@x.test'`).Scan(&ownerID, &teamID); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	inv, err := e.db.CreateInvoice(requestctx.WithActor(t.Context(), ownerID), appmodel.InvoiceCreateRequest{
		TeamID: teamID, CallerID: ownerID, Number: "INV-EXCHANGE-DRAFT", Client: "Client", Start: start, End: start.AddDate(0, 0, 1),
		Lines: []model.InvoiceLine{{Label: "Работа", Seconds: 3600, RateCents: 10000, AmountCents: 10000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	response := e.do("GET", "/invoices/"+itoa64(inv.ID)+"/exchange.zip?profile=1c&accept_gates=1", nil, nil)
	defer response.Body.Close()
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("draft exchange status=%d, want 409", response.StatusCode)
	}
}
