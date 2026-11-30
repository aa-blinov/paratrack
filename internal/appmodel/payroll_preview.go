package appmodel

import (
	"time"

	"github.com/aa-blinov/paratrack/internal/model"
)

// PayrollPreviewRequest is the exact selection a pay run would snapshot. Whole
// workspace weeks can be left out; time already paid to a member is never
// priced again, even when its week stays in the period.
type PayrollPreviewRequest struct {
	TeamID        int64
	Start         time.Time
	End           time.Time
	UserIDs       []int64
	ExcludedWeeks []time.Time
	Now           time.Time
}

// PayrollPreview is computed by the same store path as draft creation. The
// fingerprint lets the form refuse a submit whose inputs or payable time moved
// after the manager read the numbers.
type PayrollPreview struct {
	Lines       []model.PayrollLine
	Overlaps    []model.PayrollRun
	PaidRuns    []model.PayrollRun
	Weeks       []PayrollPreviewWeek
	PaidSeconds int
	PaidAmount  int
	Fingerprint string
}

// PayrollPreviewWeek names one workspace week in the chosen period. PaidUsers
// counts selected members whose time in that week is already paid and therefore
// stays out of the new run; unchecking the week excludes everyone in it.
type PayrollPreviewWeek struct {
	Start     time.Time
	Included  bool
	PaidUsers int
}
