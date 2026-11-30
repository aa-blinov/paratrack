package db

import (
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

func TestSessionPausesFollowPauseAndResume(t *testing.T) {
	d := openTestDB(t)
	teamID := seedTeam(t, d, "Pause history", "pause-history")
	ownerID := teamOwner(t, d, teamID)
	ctx := requestctx.WithActor(t.Context(), ownerID)
	activity, err := d.GetOrCreateActivityForMember(ctx, appmodel.ActivityResolveRequest{TeamID: teamID, CallerID: ownerID, Name: "work"})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	session, err := d.StartSession(ctx, appmodel.TimerStartRequest{TeamID: teamID, ActivityID: activity.ID, At: start})
	if err != nil {
		t.Fatal(err)
	}
	pausedAt := start.Add(time.Hour)
	if _, err := d.PauseSession(ctx, appmodel.TimerSessionRequest{TeamID: teamID, SessionID: session.ID, At: pausedAt}); err != nil {
		t.Fatal(err)
	}
	pauses, err := d.ListSessionPauses(ctx, teamID, []int64{session.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got := pauses[session.ID]; len(got) != 1 || !got[0].StartAt.Equal(pausedAt) || !got[0].EndAt.IsZero() {
		t.Fatalf("pause rows after pause = %+v", got)
	}
	resumedAt := pausedAt.Add(30 * time.Minute)
	if _, err := d.ResumeSession(ctx, appmodel.TimerSessionRequest{TeamID: teamID, SessionID: session.ID, At: resumedAt}); err != nil {
		t.Fatal(err)
	}
	pauses, err = d.ListSessionPauses(ctx, teamID, []int64{session.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got := pauses[session.ID]; len(got) != 1 || !got[0].EndAt.Equal(resumedAt) {
		t.Fatalf("pause rows after resume = %+v", got)
	}
}

func TestFocusAndPauseAllSharePauseHistory(t *testing.T) {
	d := openTestDB(t)
	teamID := seedTeam(t, d, "Focus history", "focus-history")
	ownerID := teamOwner(t, d, teamID)
	ctx := requestctx.WithActor(t.Context(), ownerID)
	first, err := d.GetOrCreateActivityForMember(ctx, appmodel.ActivityResolveRequest{TeamID: teamID, CallerID: ownerID, Name: "first"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := d.GetOrCreateActivityForMember(ctx, appmodel.ActivityResolveRequest{TeamID: teamID, CallerID: ownerID, Name: "second"})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	firstSession, err := d.StartSession(ctx, appmodel.TimerStartRequest{TeamID: teamID, ActivityID: first.ID, At: start})
	if err != nil {
		t.Fatal(err)
	}
	secondSession, err := d.StartSession(ctx, appmodel.TimerStartRequest{TeamID: teamID, ActivityID: second.ID, At: start.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	focusAt := start.Add(time.Hour)
	if _, err := d.FocusActivity(ctx, appmodel.TimerFocusRequest{TeamID: teamID, ActivityID: first.ID, At: focusAt}); err != nil {
		t.Fatal(err)
	}
	pauses, err := d.ListSessionPauses(ctx, teamID, []int64{firstSession.ID, secondSession.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(pauses[secondSession.ID]) != 1 || len(pauses[firstSession.ID]) != 0 {
		t.Fatalf("focus pause rows = %+v", pauses)
	}
	resumeAt := focusAt.Add(time.Minute)
	if _, err := d.FocusActivity(ctx, appmodel.TimerFocusRequest{TeamID: teamID, ActivityID: second.ID, At: resumeAt}); err != nil {
		t.Fatal(err)
	}
	pauses, err = d.ListSessionPauses(ctx, teamID, []int64{firstSession.ID, secondSession.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(pauses[firstSession.ID]) != 1 || len(pauses[secondSession.ID]) != 1 || !pauses[secondSession.ID][0].EndAt.Equal(resumeAt) {
		t.Fatalf("focus resume rows = %+v", pauses)
	}
	pauseAllAt := resumeAt.Add(time.Minute)
	if _, err := d.PauseActiveSessions(ctx, appmodel.TimerStopAllRequest{TeamID: teamID, At: pauseAllAt}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.PauseActiveSessions(ctx, appmodel.TimerStopAllRequest{TeamID: teamID, At: pauseAllAt.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	pauses, err = d.ListSessionPauses(ctx, teamID, []int64{firstSession.ID, secondSession.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(pauses[firstSession.ID]) != 1 || len(pauses[secondSession.ID]) != 2 {
		t.Fatalf("pause all rows = %+v, want only the running session to gain a gap", pauses)
	}
}

func TestDurationEditDiscardsPauseHistory(t *testing.T) {
	d := openTestDB(t)
	teamID := seedTeam(t, d, "Edited history", "edited-history")
	ownerID := teamOwner(t, d, teamID)
	ctx := requestctx.WithActor(t.Context(), ownerID)
	activity, err := d.GetOrCreateActivityForMember(ctx, appmodel.ActivityResolveRequest{TeamID: teamID, CallerID: ownerID, Name: "work"})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	session, err := d.StartSession(ctx, appmodel.TimerStartRequest{TeamID: teamID, ActivityID: activity.ID, At: start})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.PauseSession(ctx, appmodel.TimerSessionRequest{TeamID: teamID, SessionID: session.ID, At: start.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ResumeSession(ctx, appmodel.TimerSessionRequest{TeamID: teamID, SessionID: session.ID, At: start.Add(90 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	seconds := 3600
	if err := d.UpdateSessionFields(ctx, appmodel.SessionUpdateRequest{
		TeamID: teamID, CallerID: ownerID, SessionID: session.ID, DurationSeconds: &seconds,
		Update: appmodel.SessionUpdate{UpdatedAt: start.Add(2 * time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	pauses, err := d.ListSessionPauses(ctx, teamID, []int64{session.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(pauses[session.ID]) != 0 {
		t.Fatalf("duration edit kept pause rows: %+v", pauses[session.ID])
	}
}

func TestRunningSessionReconcilesStaleOpenPause(t *testing.T) {
	d := openTestDB(t)
	teamID := seedTeam(t, d, "Stale pause", "stale-pause")
	ownerID := teamOwner(t, d, teamID)
	ctx := requestctx.WithActor(t.Context(), ownerID)
	activity, err := d.GetOrCreateActivityForMember(ctx, appmodel.ActivityResolveRequest{TeamID: teamID, CallerID: ownerID, Name: "work"})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	session, err := d.StartSession(ctx, appmodel.TimerStartRequest{TeamID: teamID, ActivityID: activity.ID, At: start})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.TestSQL().ExecContext(ctx,
		`INSERT INTO session_pauses (session_id, started_at, ended_at) VALUES (?, ?, NULL)`,
		session.ID, FormatTime(start.Add(10*time.Minute)),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := d.TestSQL().ExecContext(ctx,
		`UPDATE sessions SET last_resume_at = ? WHERE id = ?`,
		FormatTime(start.Add(20*time.Minute)), session.ID,
	); err != nil {
		t.Fatal(err)
	}
	pauseAt := start.Add(time.Hour)
	if _, err := d.PauseSession(ctx, appmodel.TimerSessionRequest{TeamID: teamID, SessionID: session.ID, At: pauseAt}); err != nil {
		t.Fatal(err)
	}
	pauses, err := d.ListSessionPauses(ctx, teamID, []int64{session.ID})
	if err != nil {
		t.Fatal(err)
	}
	got := pauses[session.ID]
	if len(got) != 2 || !got[0].EndAt.Equal(start.Add(20*time.Minute)) || !got[1].StartAt.Equal(pauseAt) {
		t.Fatalf("reconciled pause rows = %+v", got)
	}
}
