package model

import (
	"errors"
	"time"
)

// ProjectStage is one step of an estimate: what it promised in hours and money,
// over which window, and what the work in that window actually took.
// A studio that sells a result bills a stage, and the invoice for the stage's
// window is the act for it.
type ProjectStage struct {
	ID        int64
	TeamID    int64
	ProjectID int64
	Name      string
	// Position is the order the stages are listed in, from the first one.
	Position int
	// Seconds is the estimate; ActualSeconds is what the window measured.
	Seconds       int
	ActualSeconds int
	AmountCents   int
	Currency      string
	// StartsOn and EndsOn are the windows the stage covers, YYYY-MM-DD, both
	// included.
	StartsOn  string
	EndsOn    string
	Archived  bool
	CreatedAt time.Time
}

// Left is the estimate less what the work took: negative past the estimate.
func (s ProjectStage) Left() int { return s.Seconds - s.ActualSeconds }

// Over reports whether the work ran past the stage's estimate.
func (s ProjectStage) Over() bool { return s.Seconds > 0 && s.Left() < 0 }

// StageMaxSeconds bounds one stage at ten thousand hours, the same bound a
// package has: a larger figure is a mistyped field, not an estimate.
const StageMaxSeconds = 10_000 * 3600

// ErrInvalidStage is a stage a person cannot have meant: an empty name, a
// negative or absurd estimate, or a window that ends before it starts.
var ErrInvalidStage = errors.New("invalid project stage")
