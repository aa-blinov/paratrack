package model

import (
	"errors"
	"time"
)

// HourPackage is hours a client paid for before they were worked: a retainer, a
// pool of support hours, a month of prepaid development. The invoice for the
// period still states the hours it bills, but they are drawn from the package
// instead of being charged again, and the client reads the remainder on the
// document.
//
// The three numbers are kept apart on purpose. Seconds is what was bought,
// CarriedSeconds what the previous package left unspent, DrawnSeconds what the
// issued documents have used: a dispute about a reminder is answered by these
// three, not by a subtraction someone did on a spreadsheet.
type HourPackage struct {
	ID       int64
	TeamID   int64
	ClientID int64
	// Seconds is the size of the package in the hours the client paid for.
	Seconds int
	// CarriedSeconds is the remainder of the package this one continues, frozen
	// when this one was opened: a later correction of the old package cannot
	// move hours between two periods that were already reported.
	CarriedSeconds int
	// DrawnSeconds is what issued documents have taken from this package.
	DrawnSeconds int
	AmountCents  int
	Currency     string
	// StartsOn and EndsOn are the days the package covers, YYYY-MM-DD, both
	// included: a document issued inside that window draws from it.
	StartsOn string
	EndsOn   string
	// SourcePackageID is the package this one continues, 0 when it stands alone.
	SourcePackageID int64
	Note            string
	Archived        bool
	CreatedAt       time.Time
}

// Balance is what is left: what was bought and carried in, less what the
// documents drew. It goes negative when the work ran past the package, which is
// the number a studio bills separately rather than hides.
func (p HourPackage) Balance() int { return p.Seconds + p.CarriedSeconds - p.DrawnSeconds }

// Over reports whether the documents used more hours than the package had.
func (p HourPackage) Over() bool { return p.Balance() < 0 }

// HourPackageMaxSeconds bounds a package at ten thousand hours: a larger number
// is a mistyped field, not a retainer, and it would price every later invoice
// against a figure nobody meant.
const HourPackageMaxSeconds = 10_000 * 3600

// ErrInvalidHourPackage is a package a person cannot have meant: no hours, more
// than ten thousand, a negative amount, or a period that ends before it starts.
var ErrInvalidHourPackage = errors.New("invalid hour package")

// ErrPackageHasDraws is a package an issued document has already drawn from: its
// hours are on a document the client has, so it is archived rather than deleted.
var ErrPackageHasDraws = errors.New("hour package has draws")

// ErrPackageSource is a package that cannot be continued: the one named as its
// source belongs to another client or another workspace.
var ErrPackageSource = errors.New("hour package source is not this client's")
