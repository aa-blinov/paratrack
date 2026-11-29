package model

import "time"

// DefaultBillingDay bills the calendar month: the period a workspace uses when
// nobody told it otherwise.
const DefaultBillingDay = 1

// MaxBillingDay is the last day a period may start on. Every month has a 28th,
// so a rule needs no clamping at the end of February and the same rule is a
// month long in every month of the year.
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

// LastCompletedBillingPeriod is the window a client's books closed on, as two
// instants in the workspace's zone: the start is inclusive, the end is
// exclusive, the same convention invoices are stored with.
//
// With a billing day of 25 and a date of 3 December it answers 25 October to
// 25 November: the current window (25 November to 25 December) has not closed
// yet. With the default day it answers the calendar month that ended, which is
// what the recurring schedule billed before clients could choose.
func LastCompletedBillingPeriod(day int, now time.Time, zone *time.Location) (start, end time.Time) {
	if zone == nil {
		zone = time.UTC
	}
	day = NormalizeBillingDay(day)
	local := now.In(zone)
	end = time.Date(local.Year(), local.Month(), day, 0, 0, 0, 0, zone)
	if end.After(local) {
		end = end.AddDate(0, -1, 0)
	}
	// Day 28 exists in every month, so stepping back a month keeps the window
	// a whole month long without a clamp.
	return end.AddDate(0, -1, 0), end
}
