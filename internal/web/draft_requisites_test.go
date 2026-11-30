package web

import (
	"strings"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

// A document has to stand on its own. The client's card carries the ИНН, the
// КПП and the agreement, and a draft built from a project rather than from the
// card used to print none of them: measured on the stand, the accountant could
// not post the invoice and had to ask the studio for a proper one.
func TestDraftTakesRequisitesFromTheClientCard(t *testing.T) {
	e := newAPIEnv(t)
	e.register("card-requisites@x.test")
	var teamID, ownerID int64
	if err := e.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT team_id, user_id FROM memberships WHERE role = 'owner' ORDER BY team_id DESC LIMIT 1`).Scan(&teamID, &ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.TestSQL().ExecContext(t.Context(),
		`INSERT INTO clients (team_id, name, email, details, contract, currency, notes, created_at, updated_at)
		 VALUES (?, 'Ромашка', 'buh@romashka.ru', 'ИНН 7707083893, КПП 770701001', 'Договор №12', 'RUB', '', '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z')`,
		teamID); err != nil {
		t.Fatal(err)
	}
	ctx := requestctx.WithActor(t.Context(), ownerID)
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	inv, err := e.db.CreateInvoice(ctx, appmodel.InvoiceCreateRequest{
		TeamID: teamID, CallerID: ownerID, Number: "INV-2026-777", Client: "Ромашка",
		Start: start, End: start.AddDate(0, 1, 0),
		Lines: []model.InvoiceLine{{Label: "Работа", Seconds: 3600, RateCents: 100000, AmountCents: 100000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var details, contract string
	if err := e.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT client_details, contract FROM invoices WHERE id = ?`, inv.ID).Scan(&details, &contract); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(details, "7707083893") || !strings.Contains(details, "770701001") {
		t.Fatalf("the draft did not take the реквизиты from the card: %q", details)
	}
	if contract != "Договор №12" {
		t.Fatalf("the draft did not take the agreement from the card: %q", contract)
	}
	page := readBody(t, e.do("GET", "/invoices/"+itoa64(inv.ID), nil, nil))
	for _, want := range []string{"7707083893", "770701001", "Договор №12"} {
		if !strings.Contains(page, want) {
			t.Fatalf("the invoice page does not print %q", want)
		}
	}
}
