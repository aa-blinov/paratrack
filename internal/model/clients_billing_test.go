package model

import (
	"testing"
	"time"
)

// A client whose books close on the 25th is billed from the 25th to the 24th:
// the window that has closed, never the one still running.
func TestLastCompletedBillingPeriodOnAClientDay(t *testing.T) {
	zone := time.UTC
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, zone)
	start, end := LastCompletedBillingPeriod(25, 24, now, zone)
	if !start.Equal(time.Date(2026, 10, 25, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 11, 25, 0, 0, 0, 0, zone)) {
		t.Fatalf("got %s..%s, want 25 October..25 November", start, end)
	}
	// On the day itself the window has just closed, so it is the one to bill.
	start, end = LastCompletedBillingPeriod(25, 24, time.Date(2026, 12, 25, 0, 0, 0, 0, zone), zone)
	if !start.Equal(time.Date(2026, 11, 25, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 12, 25, 0, 0, 0, 0, zone)) {
		t.Fatalf("on the billing day got %s..%s, want 25 November..25 December", start, end)
	}
}

// A period that ends inside the month is a window of its own: a client billed
// from the 1st to the 15th is billed twice a month, and on the 20th the closed
// window is the first half of the running month.
func TestLastCompletedBillingPeriodInsideTheMonth(t *testing.T) {
	zone := time.UTC
	start, end := LastCompletedBillingPeriod(1, 15, time.Date(2026, 12, 20, 9, 0, 0, 0, zone), zone)
	if !start.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 12, 16, 0, 0, 0, 0, zone)) {
		t.Fatalf("got %s..%s, want 1..16 December", start, end)
	}
	// Before the window closed the previous one is the answer: on the 10th the
	// second half of November has just ended.
	start, end = LastCompletedBillingPeriod(16, 31, time.Date(2026, 12, 10, 9, 0, 0, 0, zone), zone)
	if !start.Equal(time.Date(2026, 11, 16, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, zone)) {
		t.Fatalf("got %s..%s, want 16 November..1 December", start, end)
	}
	// On the 20th the second half of December is still running, so the same
	// window answers again rather than a short one measured to today.
	start, end = LastCompletedBillingPeriod(16, 31, time.Date(2026, 12, 20, 9, 0, 0, 0, zone), zone)
	if !start.Equal(time.Date(2026, 11, 16, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, zone)) {
		t.Fatalf("on the 20th got %s..%s, want 16 November..1 December", start, end)
	}
	// A twenty-day window, the way one studio bills a stage: 1 January to
	// 21 January.
	start, end = LastCompletedBillingPeriod(1, 20, time.Date(2026, 1, 25, 9, 0, 0, 0, zone), zone)
	if !start.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 1, 21, 0, 0, 0, 0, zone)) {
		t.Fatalf("got %s..%s, want 1..21 January", start, end)
	}
}

// The default rule is the calendar month, which is what the schedule billed
// before a client could choose: the ended month, not the running one.
func TestLastCompletedBillingPeriodDefaultsToTheCalendarMonth(t *testing.T) {
	zone := time.UTC
	start, end := LastCompletedBillingPeriod(DefaultBillingDay, DefaultBillingEndDay, time.Date(2026, 12, 5, 9, 0, 0, 0, zone), zone)
	if !start.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, zone)) {
		t.Fatalf("got %s..%s, want November", start, end)
	}
}

// An end day no month has is clamped to the month's own last day instead of
// spilling into the next one.
func TestBillingEndDayClampsToTheMonth(t *testing.T) {
	zone := time.UTC
	start, end := LastCompletedBillingPeriod(16, 31, time.Date(2026, 3, 10, 9, 0, 0, 0, zone), zone)
	if !start.Equal(time.Date(2026, 2, 16, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 3, 1, 0, 0, 0, 0, zone)) {
		t.Fatalf("February got %s..%s, want 16 February..1 March", start, end)
	}
	// A thirty-day month clamps 31 to its own 30th, so the window is still a
	// period and not three days of the next month.
	start, end = LastCompletedBillingPeriod(16, 31, time.Date(2026, 5, 10, 9, 0, 0, 0, zone), zone)
	if !start.Equal(time.Date(2026, 4, 16, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 5, 1, 0, 0, 0, 0, zone)) {
		t.Fatalf("April got %s..%s, want 16 April..1 May", start, end)
	}
}

// A rule the schema cannot hold falls back to the calendar month instead of a
// window that starts on a day February does not have.
func TestBillingDayOutsideTheRangeFallsBack(t *testing.T) {
	for _, day := range []int{0, -3, 29, 31, 99} {
		if got := NormalizeBillingDay(day); got != DefaultBillingDay {
			t.Fatalf("day %d normalized to %d, want %d", day, got, DefaultBillingDay)
		}
	}
	for _, end := range []int{-1, 32, 99} {
		if got := NormalizeBillingEndDay(end, 1); got != DefaultBillingEndDay {
			t.Fatalf("end %d normalized to %d, want %d", end, got, DefaultBillingEndDay)
		}
	}
	// A row written before the end existed closes the day before its start.
	if got := NormalizeBillingEndDay(0, 25); got != 24 {
		t.Fatalf("an old row starting on the 25th ends on %d, want 24", got)
	}
	start, end := LastCompletedBillingPeriod(31, 0, time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC), time.UTC)
	if !start.Equal(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)) || !end.Equal(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("out-of-range day got %s..%s, want February", start, end)
	}
}

// Every month has a 28th, so the last allowed start keeps a whole month in
// February and in a 31-day month alike.
func TestLastCompletedBillingPeriodKeepsFebruaryWhole(t *testing.T) {
	zone := time.UTC
	start, end := LastCompletedBillingPeriod(MaxBillingDay, MaxBillingDay-1, time.Date(2026, 4, 1, 0, 0, 0, 0, zone), zone)
	if !start.Equal(time.Date(2026, 2, 28, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 3, 28, 0, 0, 0, 0, zone)) {
		t.Fatalf("got %s..%s, want 28 February..28 March", start, end)
	}
}

// The zone decides the month: 1 December 00:30 in Moscow is still November in
// UTC, and the client's books close on their own calendar.
func TestLastCompletedBillingPeriodUsesTheWorkspaceZone(t *testing.T) {
	msk, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Skipf("no Moscow zone in this environment: %v", err)
	}
	now := time.Date(2026, 11, 30, 21, 30, 0, 0, time.UTC) // 1 December 00:30 MSK
	start, end := LastCompletedBillingPeriod(DefaultBillingDay, DefaultBillingEndDay, now, msk)
	if !start.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, msk)) || !end.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, msk)) {
		t.Fatalf("got %s..%s, want November in Moscow", start, end)
	}
}
