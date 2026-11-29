package appmodel

import "time"

// RecurringWorkspace is one workspace whose invoice schedule is on (UX-20).
// The shared type rides db and the invoicing workflow alike: the owner acts on
// the schedule's behalf, the zone keeps the workspace's months.
type RecurringWorkspace struct {
	TeamID  int64
	OwnerID int64
	// Zone is the workspace's own choice; a blank or broken zone answers UTC,
	// the fallback every workspace read keeps.
	Zone *time.Location
	// ClientBillingDays is the period start day of every client card in the
	// workspace, by client id: each customer's books close on their own day, so
	// the schedule reads the rule with the workspace rather than per project.
	// A project without a card (or with a day nobody set) bills the calendar
	// month.
	ClientBillingDays map[int64]int
}

// RecurringLetterClaimRequest is the one "ready to issue" letter a workspace
// gets per month of the recurring invoice schedule (UX-20).
type RecurringLetterClaimRequest struct {
	TeamID int64
	// Month names the month the drafts cover (its first day, YYYY-MM-DD, the
	// same string the settings page shows).
	Month string
}
