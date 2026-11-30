package db

import (
	"errors"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

// packageFixture is one workspace with a client, a billable project and a closed
// session: what a package test needs before it can issue a document.
type packageFixture struct {
	db        *DB
	teamID    int64
	ownerID   int64
	clientID  int64
	projectID int64
	start     time.Time
}

func newPackageFixture(t *testing.T) packageFixture {
	t.Helper()
	d := openTestDB(t)
	ctx := t.Context()
	teamID := seedTeam(t, d, "Пакет", "hour-package")
	ownerID := teamOwner(t, d, teamID)
	ctx = requestctx.WithActor(ctx, ownerID)
	var clientID int64
	if err := d.TestSQL().QueryRowContext(ctx,
		`INSERT INTO clients (team_id, name) VALUES (?, 'Ромашка') RETURNING id`, teamID).Scan(&clientID); err != nil {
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
	// Nine one-hour sessions, so a draw is a number worth reading: the fixture
	// helper seeds an hour, and a package test needs a day.
	for day := 0; day < 9; day++ {
		seedClosedSession(t, d, teamID, ownerID, activityID, start.Add(time.Duration(day)*24*time.Hour))
	}
	return packageFixture{db: d, teamID: teamID, ownerID: ownerID, clientID: clientID, projectID: project.ID, start: start}
}

// issue makes a draft over the fixture's period and sends it, which is the one
// moment a package is drawn from.
func (f packageFixture) issue(t *testing.T) int64 {
	t.Helper()
	ctx := requestctx.WithActor(t.Context(), f.ownerID)
	invoice, _, err := f.db.CreateInvoiceDraft(ctx, appmodel.InvoiceDraftRequest{
		TeamID: f.teamID, CallerID: f.ownerID, Client: "Ромашка",
		Start: f.start, End: f.start.AddDate(0, 1, 0),
		Options: appmodel.InvoiceOptions{ProjectID: f.projectID},
	})
	if err != nil {
		t.Fatalf("draft: %v", err)
	}
	if err := f.db.MarkInvoiceSentOnce(ctx, appmodel.InvoiceMutationRequest{
		TeamID: f.teamID, CallerID: f.ownerID, InvoiceID: invoice.ID,
	}); err != nil {
		t.Fatalf("issue: %v", err)
	}
	return invoice.ID
}

func (f packageFixture) openPackage(t *testing.T, seconds int, carry int64) model.HourPackage {
	t.Helper()
	ctx := requestctx.WithActor(t.Context(), f.ownerID)
	pkg, err := f.db.CreateClientPackage(ctx, appmodel.HourPackageCreateRequest{
		TeamID: f.teamID, CallerID: f.ownerID, ClientID: f.clientID,
		Seconds: seconds, AmountCents: 100_000_00, Currency: "RUB",
		StartsOn: "2026-09-01", EndsOn: "2026-09-30", CarryFrom: carry,
	})
	if err != nil {
		t.Fatalf("package: %v", err)
	}
	return pkg
}

// Issuing a document draws its hours from the client's package in the same
// transaction, and the document then states what it drew and what is left.
func TestAnIssuedInvoiceDrawsItsHoursFromTheClientsPackage(t *testing.T) {
	f := newPackageFixture(t)
	pkg := f.openPackage(t, 40*3600, 0)
	invoiceID := f.issue(t)

	draw, err := f.db.InvoicePackageDraw(requestctx.WithActor(t.Context(), f.ownerID),
		appmodel.InvoiceLookupQuery{TeamID: f.teamID, InvoiceID: invoiceID})
	if err != nil {
		t.Fatalf("draw: %v", err)
	}
	if draw == nil {
		t.Fatal("the issued document drew nothing from the package")
	}
	if draw.PackageID != pkg.ID || draw.Seconds != 9*3600 {
		t.Fatalf("draw = %+v, want the nine billed hours of package %d", draw, pkg.ID)
	}
	if draw.Balance != 31*3600 {
		t.Fatalf("balance = %d, want 31 h left", draw.Balance/3600)
	}

	packages, err := f.db.ListClientPackages(requestctx.WithActor(t.Context(), f.ownerID),
		appmodel.HourPackageListQuery{TeamID: f.teamID, ClientID: f.clientID})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(packages) != 1 || packages[0].Balance() != 31*3600 {
		t.Fatalf("packages = %+v, want one package with 31 h left", packages)
	}
}

// A package a document has drawn from is closed, not deleted: the client holds
// that document. A package nobody drew from may go.
func TestAPackageWithDrawsIsClosedNotDeleted(t *testing.T) {
	f := newPackageFixture(t)
	drawn := f.openPackage(t, 40*3600, 0)
	f.issue(t)
	untouched := f.openPackage(t, 10*3600, 0)
	ctx := requestctx.WithActor(t.Context(), f.ownerID)

	err := f.db.DeleteClientPackage(ctx, appmodel.HourPackageDeleteRequest{
		TeamID: f.teamID, CallerID: f.ownerID, ClientID: f.clientID, PackageID: drawn.ID,
	})
	if !errors.Is(err, model.ErrPackageHasDraws) {
		t.Fatalf("deleting a drawn package = %v, want ErrPackageHasDraws", err)
	}
	if err := f.db.SetClientPackageArchived(ctx, appmodel.HourPackageArchiveRequest{
		TeamID: f.teamID, CallerID: f.ownerID, ClientID: f.clientID, PackageID: drawn.ID, Archived: true,
	}); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := f.db.DeleteClientPackage(ctx, appmodel.HourPackageDeleteRequest{
		TeamID: f.teamID, CallerID: f.ownerID, ClientID: f.clientID, PackageID: untouched.ID,
	}); err != nil {
		t.Fatalf("delete an untouched package: %v", err)
	}
}

// A package that continues another starts with its remainder, frozen at that
// moment: two periods that were already reported cannot move hours between them.
func TestAPackageContinuesWithTheRemainderOfTheOneBefore(t *testing.T) {
	f := newPackageFixture(t)
	first := f.openPackage(t, 40*3600, 0)
	f.issue(t)
	second := f.openPackage(t, 40*3600, first.ID)
	if second.CarriedSeconds != 31*3600 {
		t.Fatalf("carried = %d, want the 31 h the first package left", second.CarriedSeconds/3600)
	}
	if second.Balance() != 71*3600 {
		t.Fatalf("balance = %d, want 31 h carried plus 40 h bought", second.Balance()/3600)
	}
}

// Work that runs past the package is drawn in full and reads as an overrun: the
// studio bills the difference instead of hiding it in a zero remainder.
func TestWorkPastThePackageReadsAsAnOverrun(t *testing.T) {
	f := newPackageFixture(t)
	f.openPackage(t, 4*3600, 0)
	f.issue(t)
	packages, err := f.db.ListClientPackages(requestctx.WithActor(t.Context(), f.ownerID),
		appmodel.HourPackageListQuery{TeamID: f.teamID, ClientID: f.clientID})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(packages) != 1 || !packages[0].Over() || packages[0].Balance() != -5*3600 {
		t.Fatalf("packages = %+v, want a five-hour overrun", packages)
	}
}

// The period's first day is the day it starts in the workspace. Midnight on the
// 1st in Moscow is the 31st in UTC, so reading the stored instant's UTC day
// looked for a package that ended the month before and drew nothing: the client
// was charged for hours a retainer had already paid for.
func TestAnIssuedInvoiceDrawsFromThePackageThatCoversItsFirstDay(t *testing.T) {
	f := newPackageFixture(t)
	ctx := requestctx.WithActor(t.Context(), f.ownerID)
	if _, err := f.db.TestSQL().ExecContext(ctx,
		`UPDATE teams SET timezone = 'Europe/Moscow' WHERE id = ?`, f.teamID); err != nil {
		t.Fatalf("workspace zone: %v", err)
	}
	pkg := f.openPackage(t, 40*3600, 0)
	zone, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, zone)
	invoice, _, err := f.db.CreateInvoiceDraft(ctx, appmodel.InvoiceDraftRequest{
		TeamID: f.teamID, CallerID: f.ownerID, Client: "Ромашка",
		Start: start, End: start.AddDate(0, 1, 0),
		Options: appmodel.InvoiceOptions{ProjectID: f.projectID},
	})
	if err != nil {
		t.Fatalf("draft: %v", err)
	}
	if err := f.db.MarkInvoiceSentOnce(ctx, appmodel.InvoiceMutationRequest{
		TeamID: f.teamID, CallerID: f.ownerID, InvoiceID: invoice.ID,
	}); err != nil {
		t.Fatalf("issue: %v", err)
	}
	draw, err := f.db.InvoicePackageDraw(ctx, appmodel.InvoiceLookupQuery{TeamID: f.teamID, InvoiceID: invoice.ID})
	if err != nil {
		t.Fatalf("draw: %v", err)
	}
	if draw == nil {
		t.Fatalf("the document starting on %s drew nothing from the package %d", start.Format("2006-01-02"), pkg.ID)
	}
	if draw.PackageID != pkg.ID || draw.Seconds != 9*3600 {
		t.Fatalf("draw = %+v, want the nine billed hours of package %d", draw, pkg.ID)
	}
}
