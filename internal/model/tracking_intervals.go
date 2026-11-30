package model

import (
	"sort"
	"time"
)

// TimeInterval is a half-open interval of tracked time.
type TimeInterval struct {
	StartAt time.Time
	EndAt   time.Time
}

// TrackedIntervals reconstructs the contiguous stretches a session tracked.
// pauses contains the gaps recorded by pause/resume transitions. A legacy
// session has no rows; callers verify the result against DurationSeconds before
// treating it as complete.
func (s Session) TrackedIntervals(now time.Time, pauses []TimeInterval) []TimeInterval {
	end := now
	if s.EndAt != nil {
		end = *s.EndAt
	} else if s.Paused && s.PausedAt != nil {
		end = *s.PausedAt
	}
	if !end.After(s.StartAt) {
		return nil
	}

	gaps := make([]TimeInterval, 0, len(pauses))
	for _, pause := range pauses {
		start, stop := pause.StartAt, pause.EndAt
		if stop.IsZero() {
			stop = end
		}
		if start.Before(s.StartAt) {
			start = s.StartAt
		}
		if stop.After(end) {
			stop = end
		}
		if stop.After(start) {
			gaps = append(gaps, TimeInterval{StartAt: start, EndAt: stop})
		}
	}
	gaps = mergeTimeIntervals(gaps)

	out := make([]TimeInterval, 0, len(gaps)+1)
	cursor := s.StartAt
	for _, gap := range gaps {
		if gap.StartAt.After(cursor) {
			out = append(out, TimeInterval{StartAt: cursor, EndAt: gap.StartAt})
		}
		if gap.EndAt.After(cursor) {
			cursor = gap.EndAt
		}
	}
	if end.After(cursor) {
		out = append(out, TimeInterval{StartAt: cursor, EndAt: end})
	}
	return out
}

// TrackedIntervalsMatch reports whether the reconstructed intervals account
// for the stored tracked duration. It is the compatibility guard for timers
// created before pause history existed or touched by an older binary.
func (s Session) TrackedIntervalsMatch(intervals []TimeInterval, now time.Time) bool {
	seconds := 0
	for _, interval := range intervals {
		seconds = addSessionSecondsSaturated(seconds, int(safeOverlapDurationSeconds(interval.StartAt, interval.EndAt)))
	}
	return seconds == s.DurationSeconds(now)
}

// TrackedSeconds sums tracked intervals inside [from, through). The total is
// floored once so a union can never exceed the sum because of per-row rounding.
func TrackedSeconds(intervals []TimeInterval, from, through time.Time) int {
	var total time.Duration
	for _, interval := range clipTimeIntervals(intervals, from, through) {
		total = addTrackedDuration(total, interval.EndAt.Sub(interval.StartAt))
	}
	return clampSessionSeconds(int64(total / time.Second))
}

// UnionSeconds measures the unique tracked time inside [from, through).
func UnionSeconds(intervals []TimeInterval, from, through time.Time) int {
	merged := mergeTimeIntervals(clipTimeIntervals(intervals, from, through))
	var total time.Duration
	for _, interval := range merged {
		total = addTrackedDuration(total, interval.EndAt.Sub(interval.StartAt))
	}
	return clampSessionSeconds(int64(total / time.Second))
}

func clipTimeIntervals(intervals []TimeInterval, from, through time.Time) []TimeInterval {
	out := make([]TimeInterval, 0, len(intervals))
	for _, interval := range intervals {
		start, end := interval.StartAt, interval.EndAt
		if start.Before(from) {
			start = from
		}
		if end.After(through) {
			end = through
		}
		if end.After(start) {
			out = append(out, TimeInterval{StartAt: start, EndAt: end})
		}
	}
	return out
}

func mergeTimeIntervals(intervals []TimeInterval) []TimeInterval {
	if len(intervals) == 0 {
		return nil
	}
	sorted := append([]TimeInterval(nil), intervals...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].StartAt.Equal(sorted[j].StartAt) {
			return sorted[i].EndAt.Before(sorted[j].EndAt)
		}
		return sorted[i].StartAt.Before(sorted[j].StartAt)
	})
	out := []TimeInterval{sorted[0]}
	for _, interval := range sorted[1:] {
		last := &out[len(out)-1]
		if !interval.StartAt.After(last.EndAt) {
			if interval.EndAt.After(last.EndAt) {
				last.EndAt = interval.EndAt
			}
			continue
		}
		out = append(out, interval)
	}
	return out
}

func addTrackedDuration(left, right time.Duration) time.Duration {
	const max = time.Duration(1<<63 - 1)
	if right <= 0 {
		return left
	}
	if left > max-right {
		return max
	}
	return left + right
}
