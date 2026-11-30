package appmodel

import (
	"time"

	"github.com/aa-blinov/paratrack/internal/model"
)

type PayrollRunSummary struct {
	Run                  model.PayrollRun
	TotalCents           int
	TotalHoursHundredths int
	// Members names the people whose lines the run carries, in the order the
	// lines go — three same-looking runs are told apart by their people (UX-44).
	Members []string
}

type PayrollRunDetail struct {
	Run                  model.PayrollRun
	Lines                []model.PayrollLine
	IncludedWeeks        []time.Time
	TotalCents           int
	TotalHoursHundredths int
}

// PayrollRunDetails joins one immutable payroll run with its line snapshot.
type PayrollRunDetails struct {
	Run           model.PayrollRun
	Lines         []model.PayrollLine
	IncludedWeeks []time.Time
}

// UnapprovedPayrollSession is time a pay run cannot use yet, with the hourly
// rate that will price it once its week is approved. Monthly pay stays out:
// approval delays a run, not the salary amount itself.
type UnapprovedPayrollSession struct {
	Session   model.Session
	RateCents int
}

// MemberPayrollQuery scopes one person's own pay lines to one workspace (FIN-11).
type MemberPayrollQuery struct {
	TeamID int64
	UserID int64
}

// MemberPayrollLine is one of a person's lines on a pay run, as they see it: the run,
// its period (end exclusive, as stored) and status, and what the line came to.
type MemberPayrollLine struct {
	RunNumber   string
	RunStatus   string
	PeriodStart time.Time
	PeriodEnd   time.Time
	Currency    string
	Seconds     int
	RateCents   int
	AmountCents int
}
