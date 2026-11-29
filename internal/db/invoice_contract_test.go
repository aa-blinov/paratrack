package db

import (
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

// Договор уходит в документ вместе с черновиком и остаётся там: счёт и акт
// печатают основание, а юрист заказчика возвращает документ без него.
func TestDraftKeepsTheContractItWasMadeUnder(t *testing.T) {
	d := openTestDB(t)
	ctx := t.Context()
	teamID := seedTeam(t, d, "Договор", "invoice-contract")
	ownerID := teamOwner(t, d, teamID)
	ctx = requestctx.WithActor(ctx, ownerID)
	var clientID int64
	if err := d.TestSQL().QueryRowContext(ctx,
		`INSERT INTO clients (team_id, name, contract) VALUES (?, 'Ромашка', 'Договор №45 от 01.02.2026') RETURNING id`,
		teamID).Scan(&clientID); err != nil {
		t.Fatalf("client: %v", err)
	}
	project, err := d.CreateProjectWithBilling(ctx, appmodel.ProjectCreateRequest{TeamID: teamID, CallerID: ownerID, Name: "Сайт", Color: "#7c3aed"})
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if _, err := d.TestSQL().ExecContext(ctx,
		`UPDATE projects SET billable = 1, billable_rate_cents = 250000, client_id = ? WHERE id = ?`, clientID, project.ID); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	var activityID int64
	if err := d.TestSQL().QueryRowContext(ctx,
		`INSERT INTO activities (name, team_id, project_id, archived, color, created_at, updated_at)
		 VALUES ('Вёрстка', ?, ?, 0, '#7c3aed', ?, ?) RETURNING id`,
		teamID, project.ID, FormatTime(start), FormatTime(start)).Scan(&activityID); err != nil {
		t.Fatalf("activity: %v", err)
	}
	seedClosedSession(t, d, teamID, ownerID, activityID, start.Add(9*time.Hour))

	invoice, _, err := d.CreateInvoiceDraft(ctx, appmodel.InvoiceDraftRequest{
		TeamID: teamID, CallerID: ownerID, Client: "Ромашка", Start: start, End: start.AddDate(0, 1, 0),
		Options: appmodel.InvoiceOptions{ProjectID: project.ID, Contract: "Договор №45 от 01.02.2026"},
	})
	if err != nil {
		t.Fatalf("draft: %v", err)
	}
	stored, err := d.GetInvoice(ctx, appmodel.InvoiceLookupQuery{TeamID: teamID, InvoiceID: invoice.ID})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if stored.Contract != "Договор №45 от 01.02.2026" {
		t.Fatalf("contract = %q, want the agreement the draft was made under", stored.Contract)
	}
	list, err := d.ListInvoices(ctx, teamID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 || list[0].Contract != stored.Contract {
		t.Fatalf("list = %+v, want the same contract on the journal row", list)
	}
	details, err := d.ListInvoiceDetails(ctx, teamID)
	if err != nil {
		t.Fatalf("details: %v", err)
	}
	found := false
	for _, detail := range details {
		if detail.Invoice.ID == invoice.ID {
			found = true
			if detail.Invoice.Contract != stored.Contract {
				t.Fatalf("details contract = %q, want %q", detail.Invoice.Contract, stored.Contract)
			}
		}
	}
	if !found {
		t.Fatal("the invoice is missing from the details list")
	}
}
