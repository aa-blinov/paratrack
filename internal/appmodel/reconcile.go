package appmodel

import "time"

// ReconcileQuery is a window to reconcile the time worked for clients against what the
// invoices bill (FIN-04). Until is exclusive; an open timer counts up to Now.
type ReconcileQuery struct {
	TeamID int64
	From   time.Time
	Until  time.Time
	Now    time.Time
}

// ClientReconciliation is one client's line of the reconciliation, in seconds:
// the time worked on the client's projects, what the invoices bill for the client,
// the worked time no invoice holds, and the difference between the worked time and
// those two (worked minus billed minus not billed). Money stays per currency:
// worked time is priced at the current rate, billed time at the document's kept rate.
type ClientReconciliation struct {
	ClientName       string
	WorkedSeconds    int
	BilledSeconds    int
	NotBilledSeconds int
	DiffSeconds      int
	Amounts          []ClientReconciliationAmounts
	// PartialInvoices are documents that cross the window's edge. Their lines
	// stay out of billed totals; their sessions remain worked and not billed.
	PartialInvoices []PartialInvoice
}

type PartialInvoice struct {
	ID          int64
	Number      string
	ClientName  string
	Start       time.Time
	End         time.Time
	AmountCents int
	Currency    string
}

type ClientReconciliationAmounts struct {
	Currency       string
	WorkedCents    int
	BilledCents    int
	NotBilledCents int
}
