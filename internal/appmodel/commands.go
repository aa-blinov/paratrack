package appmodel

import (
	"time"

	"github.com/aa-blinov/paratrack/internal/model"
)

// ProjectCreateRequest carries actor scope and initial project settings through
// the project workflow and its persistence transaction.
type ProjectCreateRequest struct {
	TeamID    int64
	CallerID  int64
	Name      string
	Slug      string
	Color     string
	RateCents *int
	Currency  string
	// ClientID links the new project to a client card (0 = none yet).
	ClientID int64
	// BudgetCents is the monetary ceiling for the project (nil = unset).
	BudgetCents *int
	// Deadline is YYYY-MM-DD, "" for none. LeadUserID is a team member, 0 for none.
	Deadline   string
	LeadUserID int64
}

// PayrollDraftRequest identifies the workspace, actor and period for a new
// payroll snapshot. CreatedAt is supplied by the workflow clock.
type PayrollDraftRequest struct {
	TeamID         int64
	CallerID       int64
	Notes          string
	CreatedAt      time.Time
	Start          time.Time
	End            time.Time
	ConfirmOverlap bool
	// UserIDs optionally restricts the draft to a subset of members (e.g. hourly
	// contractors paid weekly vs salaried staff paid monthly). Empty means all.
	UserIDs []int64
	// ExcludedWeeks removes whole workspace weeks from hourly pricing. The
	// store keeps them with the run so a recalculation uses the same selection.
	ExcludedWeeks []time.Time
	// Expect is the preview fingerprint confirmed by the form. Empty keeps
	// API and older clients compatible; the browser always sends it.
	Expect string
}

// PayrollAdjustmentRequest adds a one-off bonus or deduction line to a draft pay run.
type PayrollAdjustmentRequest struct {
	TeamID   int64
	RunID    int64
	CallerID int64
	UserID   int64
	Label    string
	// AmountCents sets an explicit fixed adjustment when PercentBps == 0.
	AmountCents int
	// PercentBps computes the adjustment as basis points (100 = 1%) of the
	// member's non-adjustment earnings in the run.
	PercentBps int
}

// PayrollRecalculateRequest prices a draft pay run again from the current timesheet.
type PayrollRecalculateRequest struct {
	TeamID   int64
	RunID    int64
	CallerID int64
	At       time.Time
	// Expect is the fingerprint of the preview the manager confirmed: every
	// person's amount after the recalculation. A recalculation whose own
	// fingerprint differs is refused, so money that moved between two people
	// with the total unchanged is caught too.
	Expect string
}

// PayrollRecalculateResult says what a recalculation changed: the run's total
// before and after, and the people left with no earnings, whose percent
// adjustments came to zero.
type PayrollRecalculateResult struct {
	BeforeCents int
	AfterCents  int
	NoEarnings  []string
	// People is each person on the run with what they get before and after.
	People []PayrollRecalculatePerson
	// Changed is true when anyone's amount moves, even if the total does not.
	Changed bool
	// Fingerprint identifies every person's amount after the recalculation.
	Fingerprint string
	// NotInRun names who the period would pay but the run is not for.
	NotInRun []string
}

// PayrollRecalculatePerson is one person's pay before and after a recalculation.
type PayrollRecalculatePerson struct {
	UserID        int64
	Name          string
	BeforeCents   int
	AfterCents    int
	BeforeSeconds int
	AfterSeconds  int
}

// PayrollAdjustmentDeleteRequest removes a one-off adjustment line from a draft pay run.
type PayrollAdjustmentDeleteRequest struct {
	TeamID   int64
	RunID    int64
	LineID   int64
	CallerID int64
}

// InvoiceDraftRequest carries the inputs for one draft invoice creation.
type InvoiceDraftRequest struct {
	TeamID   int64
	CallerID int64
	Client   string
	Notes    string
	// DueDate is the day the payment is due (YYYY-MM-DD, empty for none). It
	// is part of the document from the moment it is made: a term that can
	// only be added to a draft saved earlier is a term nobody sets.
	DueDate string
	Start   time.Time
	End     time.Time
	Options InvoiceOptions
	// ConfirmUnapproved is the manager's answer to the unapproved-weeks warning
	// (FIN-12): without it a period with unapproved billable time is refused.
	ConfirmUnapproved bool
	// UnapprovedWeeks is set by the service: the weeks in the period with unapproved
	// time at the moment of the draft. Nil leaves the invoice without the record.
	UnapprovedWeeks *int
	// UnpricedIsNothing makes a draft with no price in it a draft with nothing
	// to bill. The monthly schedule sets it: nobody asked for that document,
	// and a zero invoice in the post is worse than none. A manager who opened
	// the form gets an empty draft and can price it himself.
	UnpricedIsNothing bool
}

// InvoiceCreateRequest carries a prepared invoice and its lines through the
// authorized persistence transaction.
type InvoiceCreateRequest struct {
	TeamID   int64
	CallerID int64
	Number   string
	Client   string
	Start    time.Time
	End      time.Time
	Notes    string
	Lines    []model.InvoiceLine
}

// InvoiceDraftUpdateRequest carries editable invoice metadata and actor scope
// through the guarded persistence transition.
type InvoiceDraftUpdateRequest struct {
	TeamID    int64
	InvoiceID int64
	ProjectID int64
	CallerID  int64
	Client    string
	Details   string
	Email     string
	Notes     string
	DueDate   string
	// UpdateClientCard copies the client's name, email and details to the
	// client card behind the project, which the next invoice reads first.
	// Only when the manager ticks it, and an empty field never overwrites a
	// filled one on the card.
	UpdateClientCard bool
}

// InvoiceLineAddRequest appends a manual one-off fee or discount line to a draft invoice.
type InvoiceLineAddRequest struct {
	TeamID      int64
	InvoiceID   int64
	CallerID    int64
	Label       string
	AmountCents int
}

// InvoiceLineDeleteRequest removes a manual one-off line from a draft invoice.
type InvoiceLineDeleteRequest struct {
	TeamID    int64
	InvoiceID int64
	LineID    int64
	CallerID  int64
}

// ScheduleCellRequest describes one planned user/project cell mutation.
type ScheduleCellRequest struct {
	TeamID    int64
	ActorID   int64
	UserID    int64
	ProjectID int64
	Day       time.Time
	Minutes   int
	Note      string
}

// SavedReportCreateRequest defines an actor-owned statistics filter preset.
type SavedReportCreateRequest struct {
	TeamID      int64
	ActorID     int64
	Name        string
	Period      string
	ProjectSlug string
	Tag         string
}

// IntegrationCreateRequest carries connection credentials only through the
// authorized workflow and persistence port. Secret is sensitive.
type IntegrationCreateRequest struct {
	TeamID   int64
	CallerID int64
	Provider string
	Name     string
	Secret   string            `json:"-"`
	Config   IntegrationConfig `json:"-"`
}
