package db

import (
	"errors"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

func TestPayrollExcludedWeeksStayOutOfRecalculation(t *testing.T) {
	ctx := t.Context()
	d := openTestDB(t)
	now := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	ownerID := seedApprovalUser(t, d, "owner-pay-weeks@test.local")
	teamID, err := d.CreateOwnedTeam(ctx, appmodel.TeamCreateRequest{Slug: "pay-weeks", Name: "PayWeeks", OwnerID: ownerID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.TestSQL().ExecContext(ctx, `UPDATE memberships SET hourly_pay_cents = 2000 WHERE team_id = ? AND user_id = ?`, teamID, ownerID); err != nil {
		t.Fatal(err)
	}
	var activityID int64
	if err := d.TestSQL().QueryRowContext(ctx, `INSERT INTO activities (name, team_id) VALUES ('Work', ?) RETURNING id`, teamID).Scan(&activityID); err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	second := first.AddDate(0, 0, 7)
	for _, week := range []time.Time{first, second} {
		seedClosedSession(t, d, teamID, ownerID, activityID, week.Add(9*time.Hour))
		if err := d.ApproveTimesheetWeek(requestctx.WithActor(ctx, ownerID), appmodel.TimesheetApprovalRequest{
			TeamID: teamID, CallerID: ownerID, Start: week, End: week.AddDate(0, 0, 7),
		}); err != nil {
			t.Fatal(err)
		}
	}
	run, overlaps, err := d.CreatePayrollDraft(requestctx.WithActor(ctx, ownerID), appmodel.PayrollDraftRequest{
		TeamID: teamID, CallerID: ownerID, CreatedAt: now, Start: first, End: second.AddDate(0, 0, 7),
		ExcludedWeeks: []time.Time{second},
	})
	if err != nil || len(overlaps) != 0 {
		t.Fatalf("create: err=%v overlaps=%v", err, overlaps)
	}
	preview, err := d.PreviewPayrollRecalculation(requestctx.WithActor(ctx, ownerID), appmodel.PayrollRecalculateRequest{
		TeamID: teamID, RunID: run.ID, CallerID: ownerID, At: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.AfterCents != 2000 || len(preview.People) != 1 || preview.People[0].AfterSeconds != 3600 {
		t.Fatalf("recalculation brought an excluded week back: %+v", preview)
	}
	var weeks int
	if err := d.TestSQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM payroll_run_weeks WHERE run_id = ? AND user_id = 0`, run.ID).Scan(&weeks); err != nil {
		t.Fatal(err)
	}
	if weeks != 1 {
		t.Fatalf("stored included weeks = %d, want 1", weeks)
	}
}

func TestPayrollExcludedWeekMustIntersectThePeriod(t *testing.T) {
	loc := time.UTC
	start := time.Date(2026, 11, 16, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 7)
	if _, err := normalizeExcludedPayrollWeeks(start, end, []time.Time{start.AddDate(0, 0, 7)}, loc, "mon"); !errors.Is(err, appmodel.ErrInvalidPayrollWeek) {
		t.Fatalf("week outside the period: err=%v", err)
	}
	if _, err := normalizeExcludedPayrollWeeks(start, end, []time.Time{start.AddDate(0, 0, 2)}, loc, "mon"); err != nil {
		t.Fatalf("a day inside the week should normalise to that week: %v", err)
	}
}

func TestAllocatePayrollCentsKeepsTheDocumentTotal(t *testing.T) {
	got, err := allocatePayrollCents(100, []int{1, 1, 1})
	if err != nil {
		t.Fatal(err)
	}
	if got[0]+got[1]+got[2] != 100 || got[0] != 34 || got[1] != 33 || got[2] != 33 {
		t.Fatalf("allocation = %v, want a deterministic 34/33/33 split", got)
	}
}
