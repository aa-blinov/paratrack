package model

import "time"

// DefaultBillingDay bills the calendar month: the period a workspace uses when
// nobody told it otherwise.
const DefaultBillingDay = 1

// DefaultBillingEndDay means the last day of the month. A rule that names no
// end bills the whole month, which is what every workspace did before clients
// could choose.
const DefaultBillingEndDay = 31

// MaxBillingDay is the last day a period may start on. Every month has a 28th,
// so a start needs no clamping at the end of February.
const MaxBillingDay = 28

// NormalizeBillingDay maps anything outside the rule's range onto the calendar
// month, so an older row or a malformed form never produces a period that
// starts on a day some month does not have.
func NormalizeBillingDay(day int) int {
	if day < DefaultBillingDay || day > MaxBillingDay {
		return DefaultBillingDay
	}
	return day
}

// NormalizeBillingEndDay maps the end of a period onto something every month
// can hold: a day from 1 to 31, where 31 is the last day of the month. Zero is
// an older row that only knew its start day, and those closed the day before it
// (25 October to 24 November).
func NormalizeBillingEndDay(endDay, startDay int) int {
	if endDay == 0 {
		if startDay > DefaultBillingDay {
			return startDay - 1
		}
		return DefaultBillingEndDay
	}
	if endDay < 1 || endDay > 31 {
		return DefaultBillingEndDay
	}
	return endDay
}

// billingWindow is one period that starts in the given month: the first instant
// inside it and the exclusive midnight it ends on. An end day before the start
// day closes in the following month, which is how 25 October to 24 November is
// written.
func billingWindow(startDay, endDay int, year int, month time.Month, zone *time.Location) (time.Time, time.Time) {
	start := time.Date(year, month, startDay, 0, 0, 0, 0, zone)
	endMonth := time.Date(year, month, 1, 0, 0, 0, 0, zone)
	if endDay < startDay {
		endMonth = endMonth.AddDate(0, 1, 0)
	}
	// The last day every month has differs: 31 in January, 28 in February. The
	// named end is clamped to it rather than spilling into the next month.
	lastDay := time.Date(endMonth.Year(), endMonth.Month()+1, 0, 0, 0, 0, 0, zone).Day()
	if endDay < lastDay {
		lastDay = endDay
	}
	end := time.Date(endMonth.Year(), endMonth.Month(), lastDay, 0, 0, 0, 0, zone).AddDate(0, 0, 1)
	return start, end
}

// LastCompletedBillingPeriod is the window a client's books closed on, as two
// instants in the workspace's zone: the start is inclusive, the end is
// exclusive, the same convention invoices are stored with.
//
// With a period of 25 to 24 and a date of 3 December it answers 25 October to
// 25 November: the current window (25 November to 25 December) has not closed
// yet. With a period of 1 to 15 and the same date it answers 16 November to
// 16 December, the window that has just ended. The calendar month answers the
// month that ended, which is what the schedule billed before clients could
// choose.
func LastCompletedBillingPeriod(startDay, endDay int, now time.Time, zone *time.Location) (start, end time.Time) {
	if zone == nil {
		zone = time.UTC
	}
	startDay = NormalizeBillingDay(startDay)
	endDay = NormalizeBillingEndDay(endDay, startDay)
	local := now.In(zone)
	// A window that ends before its start day is anchored in the month before
	// it closes, so stepping back can take two months: on 1 April the window
	// that closed for a 28-to-27 client started in February. Two steps cover
	// every rule the card can hold, the third is a guard.
	anchor := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, zone)
	start, end = billingWindow(startDay, endDay, anchor.Year(), anchor.Month(), zone)
	for steps := 0; end.After(local) && steps < 3; steps++ {
		anchor = anchor.AddDate(0, -1, 0)
		start, end = billingWindow(startDay, endDay, anchor.Year(), anchor.Month(), zone)
	}
	return start, end
}
