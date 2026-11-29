package db

import (
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

// A stage measures the sessions of its own window: a September stage reports
// September's hours and leaves the next stage's alone (FIN-21).
func TestAStageMeasuresOnlyItsOwnWindow(t *testing.T) {
	d := openTestDB(t)
	ctx := t.Context()
	teamID := seedTeam(t, d, "Этапы", "stages")
	ownerID := teamOwner(t, d, teamID)
	ctx = requestctx.WithActor(ctx, ownerID)
	project, err := d.CreateProjectWithBilling(ctx, appmodel.ProjectCreateRequest{TeamID: teamID, CallerID: ownerID, Name: "Портал", Color: "#7c3aed"})
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	var activityID int64
	start := time.Date(2026, 9, 3, 9, 0, 0, 0, time.UTC)
	if err := d.TestSQL().QueryRowContext(ctx,
		`INSERT INTO activities (name, team_id, project_id, archived, color, created_at, updated_at)
		 VALUES ('Вёрстка', ?, ?, 0, '#7c3aed', ?, ?) RETURNING id`,
		teamID, project.ID, FormatTime(start), FormatTime(start)).Scan(&activityID); err != nil {
		t.Fatalf("activity: %v", err)
	}
	for day := 0; day < 4; day++ {
		seedClosedSession(t, d, teamID, ownerID, activityID, start.AddDate(0, 0, day))
	}
	// An October session, which the September stage must not count.
	seedClosedSession(t, d, teamID, ownerID, activityID, start.AddDate(0, 1, 0))

	stage, err := d.CreateProjectStage(ctx, appmodel.ProjectStageCreateRequest{
		TeamID: teamID, ProjectID: project.ID, CallerID: ownerID, Name: "Макеты",
		Seconds: 8 * 3600, AmountCents: 120_000_00, StartsOn: "2026-09-01", EndsOn: "2026-09-30",
	})
	if err != nil {
		t.Fatalf("stage: %v", err)
	}
	list, err := d.ListProjectStages(ctx, appmodel.ProjectStageListQuery{TeamID: teamID, ProjectID: project.ID})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 || list[0].ActualSeconds != 4*3600 {
		t.Fatalf("stages = %+v, want one with the four September hours", list)
	}
	if list[0].Left() != 4*3600 || list[0].Over() {
		t.Fatalf("left = %d, want the four hours the estimate has over the work", list[0].Left()/3600)
	}

	if err := d.SetProjectStageArchived(ctx, appmodel.ProjectStageArchiveRequest{
		TeamID: teamID, ProjectID: project.ID, StageID: stage.ID, CallerID: ownerID, Archived: true,
	}); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := d.DeleteProjectStage(ctx, appmodel.ProjectStageDeleteRequest{
		TeamID: teamID, ProjectID: project.ID, StageID: stage.ID, CallerID: ownerID,
	}); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if rest, err := d.ListProjectStages(ctx, appmodel.ProjectStageListQuery{TeamID: teamID, ProjectID: project.ID}); err != nil || len(rest) != 0 {
		t.Fatalf("after delete = %+v / %v, want none", rest, err)
	}
}
