package db

import (
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

// A group pays through several companies: each is a card of its own under the
// client, and an invoice addressed to one of them names it, prints its
// реквизиты and takes its own series — three companies do not consume each
// other's numbers.
func TestInvoicesOfOneClientNumberPerCompany(t *testing.T) {
	d := openTestDB(t)
	ctx := t.Context()
	teamID := seedTeam(t, d, "Группа", "client-entities")
	ownerID := teamOwner(t, d, teamID)
	ctx = requestctx.WithActor(ctx, ownerID)
	client, err := d.CreateClient(ctx, appmodel.ClientCreateRequest{TeamID: teamID, CallerID: ownerID, Name: "Ромашка"})
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	rate := 250000
	project, err := d.CreateProjectWithBilling(ctx, appmodel.ProjectCreateRequest{TeamID: teamID, CallerID: ownerID, Name: "Сайт", Color: "#7c3aed", RateCents: &rate, ClientID: client.ID})
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	var activityID int64
	if err := d.TestSQL().QueryRowContext(ctx,
		`INSERT INTO activities (name, team_id, project_id, archived, color, created_at, updated_at)
		 VALUES ('Вёрстка', ?, ?, 0, '#7c3aed', '2026-09-01T09:00:00Z', '2026-09-01T09:00:00Z') RETURNING id`,
		teamID, project.ID).Scan(&activityID); err != nil {
		t.Fatalf("activity: %v", err)
	}
	// Billable, so the draft prices its hours at the project's rate.
	if _, err := d.TestSQL().ExecContext(ctx, `UPDATE projects SET billable = 1 WHERE id = ?`, project.ID); err != nil {
		t.Fatal(err)
	}

	first, err := d.CreateClientEntity(ctx, appmodel.ClientEntityCreateRequest{
		TeamID: teamID, CallerID: ownerID, ClientID: client.ID,
		Name: "ООО Ромашка", Details: "ИНН 7707083893", Contract: "Договор №1", NumberPrefix: "РМ",
	})
	if err != nil {
		t.Fatalf("first company: %v", err)
	}
	second, err := d.CreateClientEntity(ctx, appmodel.ClientEntityCreateRequest{
		TeamID: teamID, CallerID: ownerID, ClientID: client.ID,
		Name: "ООО Ромашка Логистика", NumberPrefix: "РЛ",
	})
	if err != nil {
		t.Fatalf("second company: %v", err)
	}
	if list, err := d.ListClientEntities(ctx, appmodel.ClientEntityListQuery{TeamID: teamID, ClientID: client.ID}); err != nil || len(list) != 2 {
		t.Fatalf("list = %v, %v", list, err)
	}

	// One billable hour per document, each on its own day: a period can only be
	// billed once, so three drafts need three days.
	day := 5
	draft := func(entityID int64) Invoice {
		t.Helper()
		seedClosedSession(t, d, teamID, ownerID, activityID, time.Date(2026, 10, day, 9, 0, 0, 0, time.UTC))
		start := time.Date(2026, 10, day, 0, 0, 0, 0, time.UTC)
		day++
		inv, _, err := d.CreateInvoiceDraft(ctx, appmodel.InvoiceDraftRequest{
			TeamID: teamID, CallerID: ownerID, Client: "Ромашка",
			Start: start, End: start.AddDate(0, 0, 1),
			Options: appmodel.InvoiceOptions{ProjectID: project.ID, ClientEntityID: entityID},
		})
		if err != nil {
			t.Fatalf("draft: %v", err)
		}
		return inv
	}
	firstInvoice := draft(first.ID)
	if firstInvoice.ClientName != "ООО Ромашка" {
		t.Fatalf("buyer = %q, want the company's name", firstInvoice.ClientName)
	}
	if firstInvoice.Number != "РМ-2026-001" {
		t.Fatalf("number = %q, want the company's own series", firstInvoice.Number)
	}
	if firstInvoice.Contract != "Договор №1" {
		t.Fatalf("contract = %q, want the company's agreement", firstInvoice.Contract)
	}
	if firstInvoice.ClientDetails != "ИНН 7707083893" {
		t.Fatalf("details = %q, want the company's реквизиты", firstInvoice.ClientDetails)
	}

	secondInvoice := draft(second.ID)
	if secondInvoice.Number != "РЛ-2026-001" {
		t.Fatalf("second company's first number = %q, want its own series", secondInvoice.Number)
	}
	// A third document of the first company continues its own row, not the
	// other company's.
	third := draft(first.ID)
	if third.Number != "РМ-2026-002" {
		t.Fatalf("first company's second number = %q, want РМ-2026-002", third.Number)
	}
}
