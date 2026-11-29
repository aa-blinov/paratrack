package appmodel

import (
	"time"

	"github.com/aa-blinov/paratrack/internal/model"
)

// RecurringWorkspace is one workspace whose invoice schedule is on (UX-20).
// The shared type rides db and the invoicing workflow alike: the owner acts on
// the schedule's behalf, the zone keeps the workspace's months.
type RecurringWorkspace struct {
	TeamID  int64
	OwnerID int64
	// Zone is the workspace's own choice; a blank or broken zone answers UTC,
	// the fallback every workspace read keeps.
	Zone *time.Location
	// ClientBillingDays is the period window of every client card in the
	// workspace, by client id: each customer's books close on their own days, so
	// the schedule reads the rule with the workspace rather than per project.
	// A project without a card (or with a rule nobody set) bills the calendar
	// month.
	ClientBillingDays map[int64]BillingWindow
}

// BillingWindow is the days a client's billing period runs between: the start
// is a day every month has, the end is any day to 31, where 31 is the month's
// last day and an end before the start closes in the following month.
type BillingWindow struct {
	StartDay int
	EndDay   int
}

// ClientBillingWindow answers the rule of one client, and the calendar month
// for a project without a card.
func (w RecurringWorkspace) ClientBillingWindow(clientID int64) (startDay, endDay int) {
	window, ok := w.ClientBillingDays[clientID]
	if !ok {
		return model.DefaultBillingDay, model.DefaultBillingEndDay
	}
	return window.StartDay, window.EndDay
}

// RecurringLetterClaimRequest is the one "ready to issue" letter a workspace
// gets per month of the recurring invoice schedule (UX-20).
type RecurringLetterClaimRequest struct {
	TeamID int64
	// Month names the month the drafts cover (its first day, YYYY-MM-DD, the
	// same string the settings page shows).
	Month string
}
