package model

import (
	"testing"
	"time"
)

func TestTrackedIntervalsSubtractPausesAndClipToSession(t *testing.T) {
	start := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	now := start.Add(4 * time.Hour)
	session := Session{StartAt: start, AccumulatedSeconds: 90 * 60, LastResumeAt: timePtrInterval(start.Add(170 * time.Minute))}
	pauses := []TimeInterval{
		{StartAt: start.Add(time.Hour), EndAt: start.Add(2 * time.Hour)},
		{StartAt: start.Add(150 * time.Minute), EndAt: start.Add(170 * time.Minute)},
		{StartAt: start.Add(-time.Hour), EndAt: start.Add(-30 * time.Minute)},
	}

	got := session.TrackedIntervals(now, pauses)
	if len(got) != 3 {
		t.Fatalf("intervals = %+v, want three tracked stretches", got)
	}
	if !got[0].StartAt.Equal(start) || !got[0].EndAt.Equal(start.Add(time.Hour)) ||
		!got[1].StartAt.Equal(start.Add(2*time.Hour)) || !got[1].EndAt.Equal(start.Add(150*time.Minute)) ||
		!got[2].StartAt.Equal(start.Add(170*time.Minute)) || !got[2].EndAt.Equal(now) {
		t.Fatalf("intervals = %+v, want pause gaps removed", got)
	}
	if !session.TrackedIntervalsMatch(got, now) {
		t.Fatal("complete pause history did not match the stored duration")
	}
}

func TestTrackedIntervalsPausedSessionUsesPauseInstant(t *testing.T) {
	start := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	pausedAt := start.Add(time.Hour)
	session := Session{StartAt: start, Paused: true, PausedAt: &pausedAt, AccumulatedSeconds: 3600}
	got := session.TrackedIntervals(start.Add(5*time.Hour), []TimeInterval{{StartAt: pausedAt}})
	if len(got) != 1 || !got[0].EndAt.Equal(pausedAt) {
		t.Fatalf("paused intervals = %+v, want tracking to stop at %s", got, pausedAt)
	}
	if !session.TrackedIntervalsMatch(got, start.Add(5*time.Hour)) {
		t.Fatal("paused session history did not match")
	}
}

func TestTrackedSecondsAndUnionSeconds(t *testing.T) {
	from := time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	interval := func(startHour, endHour int) TimeInterval {
		return TimeInterval{StartAt: from.Add(time.Duration(startHour) * time.Hour), EndAt: from.Add(time.Duration(endHour) * time.Hour)}
	}
	tests := []struct {
		name      string
		intervals []TimeInterval
		sum       int
		union     int
	}{
		{name: "disjoint", intervals: []TimeInterval{interval(9, 10), interval(11, 12)}, sum: 7200, union: 7200},
		{name: "partial overlap", intervals: []TimeInterval{interval(9, 11), interval(10, 12)}, sum: 14400, union: 10800},
		{name: "nested", intervals: []TimeInterval{interval(9, 13), interval(10, 11)}, sum: 18000, union: 14400},
		{name: "identical", intervals: []TimeInterval{interval(9, 11), interval(9, 11)}, sum: 14400, union: 7200},
		{name: "touching", intervals: []TimeInterval{interval(9, 10), interval(10, 11)}, sum: 7200, union: 7200},
		{name: "clipped", intervals: []TimeInterval{interval(-2, 1), interval(23, 25)}, sum: 7200, union: 7200},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := TrackedSeconds(test.intervals, from, from.Add(24*time.Hour)); got != test.sum {
				t.Fatalf("sum = %d, want %d", got, test.sum)
			}
			if got := UnionSeconds(test.intervals, from, from.Add(24*time.Hour)); got != test.union {
				t.Fatalf("union = %d, want %d", got, test.union)
			}
			if got := UnionSeconds(test.intervals, from, from.Add(24*time.Hour)); got > test.sum {
				t.Fatalf("union %d exceeds sum %d", got, test.sum)
			}
		})
	}
}

func TestTrackedSecondsUnionKeepsSubsecondInvariant(t *testing.T) {
	start := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	intervals := []TimeInterval{
		{StartAt: start, EndAt: start.Add(900 * time.Millisecond)},
		{StartAt: start.Add(400 * time.Millisecond), EndAt: start.Add(1300 * time.Millisecond)},
	}
	sum := TrackedSeconds(intervals, start, start.Add(time.Hour))
	union := UnionSeconds(intervals, start, start.Add(time.Hour))
	if sum != 1 || union != 1 {
		t.Fatalf("sum/union = %d/%d, want 1/1", sum, union)
	}
}

func TestTrackedIntervalsMatchRejectsMissingPauseHistory(t *testing.T) {
	start := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	session := Session{StartAt: start, AccumulatedSeconds: 1800, LastResumeAt: timePtrInterval(start.Add(time.Hour))}
	if session.TrackedIntervalsMatch(session.TrackedIntervals(start.Add(2*time.Hour), nil), start.Add(2*time.Hour)) {
		t.Fatal("a missing pause gap was treated as complete")
	}
}

func TestUnionSecondsRespectsLocalDayAcrossDST(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, time.March, 8, 0, 0, 0, 0, location)
	through := from.AddDate(0, 0, 1)
	intervals := []TimeInterval{{StartAt: from.Add(-time.Hour), EndAt: through.Add(time.Hour)}}
	if got := UnionSeconds(intervals, from, through); got != 23*3600 {
		t.Fatalf("union = %d, want the 23-hour local day", got)
	}
}

func timePtrInterval(value time.Time) *time.Time { return &value }
