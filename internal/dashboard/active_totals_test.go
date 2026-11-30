package dashboard

import (
	"context"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
)

type activePauseStub struct {
	trackingStub
	pauses map[int64][]model.TimeInterval
}

func (s activePauseStub) SessionPauses(context.Context, int64, []int64) (map[int64][]model.TimeInterval, error) {
	return s.pauses, nil
}

func TestActiveTimerTotalsSumUnionAndOverlap(t *testing.T) {
	start := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	now := start.Add(3 * time.Hour)
	resume := start.Add(90 * time.Minute)
	active := []appmodel.ActiveSession{
		{Session: model.Session{ID: 1, StartAt: start, AccumulatedSeconds: 60 * 60, LastResumeAt: &resume}},
		{Session: model.Session{ID: 2, StartAt: start.Add(time.Hour), LastResumeAt: timePtrActive(start.Add(time.Hour))}},
	}
	builder := &Builder{tracking: &activePauseStub{pauses: map[int64][]model.TimeInterval{
		1: {{StartAt: start.Add(time.Hour), EndAt: resume}},
	}}}
	sum, union, exact, err := builder.activeTimerTotals(t.Context(), 1, active, start, now, now)
	if err != nil {
		t.Fatal(err)
	}
	if !exact || sum != 4*3600+1800 || union != 3*3600 {
		t.Fatalf("totals = sum %d union %d exact %v, want 16200/10800/true", sum, union, exact)
	}
}

func TestActiveTimerTotalsRejectsLegacyPauseGap(t *testing.T) {
	start := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	now := start.Add(3 * time.Hour)
	resume := start.Add(time.Hour)
	active := []appmodel.ActiveSession{
		{Session: model.Session{ID: 1, StartAt: start, AccumulatedSeconds: 1800, LastResumeAt: &resume}},
		{Session: model.Session{ID: 2, StartAt: start.Add(time.Hour), LastResumeAt: timePtrActive(start.Add(time.Hour))}},
	}
	builder := &Builder{tracking: &activePauseStub{}}
	sum, union, exact, err := builder.activeTimerTotals(t.Context(), 1, active, start, now, now)
	if err != nil {
		t.Fatal(err)
	}
	if exact || union != 0 || sum <= 0 {
		t.Fatalf("legacy totals = sum %d union %d exact %v, want a sum and no union", sum, union, exact)
	}
}

func timePtrActive(value time.Time) *time.Time { return &value }
