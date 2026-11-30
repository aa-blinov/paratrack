package db

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
)

func TestProjectManagerPlansWithoutMoney(t *testing.T) {
	d := openTestDB(t)
	ctx := t.Context()
	teamID := seedTeam(t, d, "Project manager authorization", "project-manager-authorization")
	ownerID := teamOwner(t, d, teamID)
	managerID := seedProjectTestUser(t, d, "project-manager")
	if _, err := d.TestSQL().ExecContext(ctx,
		`INSERT INTO memberships (team_id, user_id, role, joined_at) VALUES (?, ?, 'project_manager', ?)`,
		teamID, managerID, FormatTime(time.Now().UTC())); err != nil {
		t.Fatal(err)
	}

	project, err := d.CreateProjectWithBilling(ctx, appmodel.ProjectCreateRequest{
		TeamID: teamID, CallerID: managerID, Name: "Operational project", Slug: "operational-project", Color: "#123456",
		Deadline: "2026-12-31", LeadUserID: managerID,
	})
	if err != nil {
		t.Fatalf("project manager creates a non-money project: %v", err)
	}

	rate := 1000
	if _, err := d.CreateProjectWithBilling(ctx, appmodel.ProjectCreateRequest{
		TeamID: teamID, CallerID: managerID, Name: "Priced project", Slug: "priced-project", Color: "#123456", RateCents: &rate,
	}); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("project manager sets a rate: %v, want forbidden", err)
	}
	budget := 1000
	if _, err := d.CreateProjectWithBilling(ctx, appmodel.ProjectCreateRequest{
		TeamID: teamID, CallerID: managerID, Name: "Budgeted project", Slug: "budgeted-project", Color: "#123456", BudgetCents: &budget,
	}); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("project manager sets a budget: %v, want forbidden", err)
	}

	if _, err := d.UpdateProjectWithOptions(ctx, appmodel.ProjectUpdateRequest{
		TeamID: teamID, CallerID: managerID, ProjectID: project.ID,
		Update: appmodel.ProjectUpdate{EstimateMinutes: intPtr(120), RateCents: &rate},
	}); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("project manager changes a rate on update: %v, want forbidden", err)
	}
	updated, err := d.UpdateProjectWithOptions(ctx, appmodel.ProjectUpdateRequest{
		TeamID: teamID, CallerID: managerID, ProjectID: project.ID,
		Update: appmodel.ProjectUpdate{EstimateMinutes: intPtr(120)},
	})
	if err != nil || updated.EstimateMinutes == nil || *updated.EstimateMinutes != 120 {
		t.Fatalf("project manager changes an hour estimate: %+v, %v", updated, err)
	}

	day := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	if err := d.UpsertScheduleEntry(ctx, appmodel.ScheduleCellRequest{
		TeamID: teamID, ActorID: managerID, UserID: ownerID, ProjectID: project.ID, Day: day, Minutes: 60,
	}); err != nil {
		t.Fatalf("project manager plans another member: %v", err)
	}

	weekStart := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	if err := d.ApproveTimesheetWeek(ctx, appmodel.TimesheetApprovalRequest{
		TeamID: teamID, CallerID: managerID, Start: weekStart, End: weekStart.AddDate(0, 0, 7),
	}); err != nil {
		t.Fatalf("project manager approves a finished week: %v", err)
	}

	pay := 1000
	if err := d.SetMemberPay(ctx, appmodel.PayrollMemberPayRequest{
		TeamID: teamID, CallerID: managerID, UserID: ownerID, PayCents: &pay,
	}); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("project manager changes pay: %v, want forbidden", err)
	}
	if _, err := d.ListMemberPayrollLines(ctx, appmodel.MemberPayrollQuery{TeamID: teamID, UserID: managerID}); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("project manager reads own pay: %v, want forbidden", err)
	}
	planners, err := d.PlannerIDs(ctx, teamID)
	if err != nil || !slices.Contains(planners, managerID) {
		t.Fatalf("project manager missing from planners: %v, %v", planners, err)
	}
	managers, err := d.ManagerIDs(ctx, teamID)
	if err != nil || slices.Contains(managers, managerID) {
		t.Fatalf("project manager present in money managers: %v, %v", managers, err)
	}
	if err := agentActionAllowed(appmodel.AgentActionWeekReopen, model.TeamRoleProjectManager); err != nil {
		t.Fatalf("project manager cannot request a week reopen: %v", err)
	}
	for _, kind := range []string{appmodel.AgentActionInvoiceDelete, appmodel.AgentActionPayrollRunDelete, appmodel.AgentActionWorkspaceDelete} {
		if err := agentActionAllowed(kind, model.TeamRoleProjectManager); !errors.Is(err, model.ErrForbidden) {
			t.Fatalf("project manager may request %s: %v, want forbidden", kind, err)
		}
	}
}

func intPtr(value int) *int { return &value }
