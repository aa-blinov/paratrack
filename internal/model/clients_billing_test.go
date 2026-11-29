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
	start, end := LastCompletedBillingPeriod(25, now, zone)
	if !start.Equal(time.Date(2026, 10, 25, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 11, 25, 0, 0, 0, 0, zone)) {
		t.Fatalf("got %s..%s, want 25 October..25 November", start, end)
	}
	// On the day itself the window has just closed, so it is the one to bill.
	start, end = LastCompletedBillingPeriod(25, time.Date(2026, 12, 25, 0, 0, 0, 0, zone), zone)
	if !start.Equal(time.Date(2026, 11, 25, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 12, 25, 0, 0, 0, 0, zone)) {
		t.Fatalf("on the billing day got %s..%s, want 25 November..25 December", start, end)
	}
}

// The default rule is the calendar month, which is what the schedule billed
// before a client could choose: the ended month, not the running one.
func TestLastCompletedBillingPeriodDefaultsToTheCalendarMonth(t *testing.T) {
	zone := time.UTC
	start, end := LastCompletedBillingPeriod(DefaultBillingDay, time.Date(2026, 12, 5, 9, 0, 0, 0, zone), zone)
	if !start.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, zone)) {
		t.Fatalf("got %s..%s, want November", start, end)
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
	zone := time.UTC
	start, end := LastCompletedBillingPeriod(31, time.Date(2026, 3, 5, 0, 0, 0, 0, zone), zone)
	if !start.Equal(time.Date(2026, 2, 1, 0, 0, 0, 0, zone)) || !end.Equal(time.Date(2026, 3, 1, 0, 0, 0, 0, zone)) {
		t.Fatalf("out-of-range day got %s..%s, want February", start, end)
	}
}

// Every month has a 28th, so the last allowed day keeps a whole month in
// February and in a 31-day month alike.
func TestLastCompletedBillingPeriodKeepsFebruaryWhole(t *testing.T) {
	zone := time.UTC
	start, end := LastCompletedBillingPeriod(MaxBillingDay, time.Date(2026, 4, 1, 0, 0, 0, 0, zone), zone)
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
	start, end := LastCompletedBillingPeriod(DefaultBillingDay, now, msk)
	if !start.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, msk)) || !end.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, msk)) {
		t.Fatalf("got %s..%s, want November in Moscow", start, end)
	}
}
