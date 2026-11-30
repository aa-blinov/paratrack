package dashboard

import (
	"context"
	"fmt"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/money"
)

func (b *Builder) activeTimerTotals(ctx context.Context, teamID int64, active []appmodel.ActiveSession, from, through, now time.Time) (int, int, bool, error) {
	if len(active) == 0 {
		return 0, 0, true, nil
	}
	ids := make([]int64, 0, len(active))
	for _, item := range active {
		ids = append(ids, item.Session.ID)
	}
	pauses, err := b.tracking.SessionPauses(ctx, teamID, ids)
	if err != nil {
		return 0, 0, false, fmt.Errorf("load active timer pauses: %w", err)
	}

	intervals := make([]model.TimeInterval, 0, len(active))
	complete := true
	for _, item := range active {
		tracked := item.Session.TrackedIntervals(now, pauses[item.Session.ID])
		if !item.Session.TrackedIntervalsMatch(tracked, now) {
			complete = false
		}
		intervals = append(intervals, tracked...)
	}
	if !complete {
		total := 0
		for _, item := range active {
			total, err = money.AddInt(total, item.Session.TrackedSecondsInWindow(from, through, now))
			if err != nil {
				return 0, 0, false, fmt.Errorf("sum legacy active timer time: %w", err)
			}
		}
		return total, 0, false, nil
	}

	return model.TrackedSeconds(intervals, from, through), model.UnionSeconds(intervals, from, through), true, nil
}
