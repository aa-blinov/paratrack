package appmodel

import (
	"time"

	"github.com/aa-blinov/paratrack/internal/model"
)

type InvoiceDraftOptions struct {
	Projects    []InvoiceProjectOption
	HasBillable bool
}

type InvoiceProjectOption struct {
	Project   model.Project
	Client    model.ProjectClient
	HasClient bool
	Eligible  bool
}

// InvoiceDetails joins an invoice with its immutable line snapshot for reads.
type InvoiceDetails struct {
	Invoice  model.Invoice
	Lines    []model.InvoiceLine
	Payments []model.InvoicePayment
}

// UnbilledProject is billable project time not yet assigned to an invoice.
type UnbilledProject struct {
	ProjectID   int64
	ProjectName string
	ProjectSlug string
	Currency    string
	Hundredths  int
	AmountCents int
	Since       time.Time
}

// UnassignedActivity has completed, not-yet-billed history without a project.
type UnassignedActivity struct {
	ID, Sessions int64
	Name         string
	Billed       bool
}

type InvoiceStripePaymentLink struct {
	URL           string
	InvoiceNumber string
}

type InvoiceDraftCreation struct {
	Invoice       model.Invoice
	Lines         []model.InvoiceLine
	Overlaps      []string
	AdvisoryError error
}

// InvoiceDetailResult contains the invoice snapshot and workflow-calculated totals.
type InvoiceDetailResult struct {
	Invoice              model.Invoice
	Lines                []model.InvoiceLine
	TotalCents           int
	TotalHoursHundredths int
	// InvoicedSeconds is the time the lines carry. TrackedSeconds is the time the
	// invoice's sessions carry now; it is read for drafts only, the statuses whose
	// sessions can still change.
	InvoicedSeconds int
	TrackedSeconds  int
	// PaidCents is what the payment journal holds; Payments is the journal itself.
	PaidCents int
	Payments  []model.InvoicePayment
}

// InvoiceDocumentRequest scopes the shared invoice detail read used by the
// invoice page, printable documents, and outbound email.
type InvoiceDocumentRequest struct {
	TeamID                 int64
	InvoiceID              int64
	IncludeStripeReadiness bool
}

// InvoiceDocumentSnapshot combines invoice details with the workspace billing
// rules needed to render an invoice or act.
type InvoiceDocumentSnapshot struct {
	Details      InvoiceDetailResult
	BillingRules model.BillingRules
	StripeReady  bool
}

type InvoiceSummaryResult struct {
	Invoice              model.Invoice
	TotalCents           int
	TotalHoursHundredths int
	PaidCents            int
}

// InvoiceIndexSnapshot contains the workflow data needed by the invoice list
// and draft form.
type InvoiceIndexSnapshot struct {
	Invoices       []InvoiceSummaryResult
	DraftOptions   InvoiceDraftOptions
	Unbilled       []UnbilledProject
	Unassigned     []UnassignedActivity
	PaymentBatches []InvoicePaymentBatchView
}

// InvoicePaymentAllocationView is one signed allocation or storno in a batch.
type InvoicePaymentAllocationView struct {
	InvoiceID     int64
	InvoiceNumber string
	PaidOn        string
	AmountCents   int
	CreatedAt     time.Time
	Reverses      int64
}

// InvoicePaymentBatchView is the current state of one incoming payment. A zero
// ID denotes a legacy journal entry synthesized as a one-invoice batch.
type InvoicePaymentBatchView struct {
	ID               int64
	ClientID         int64
	ClientName       string
	Currency         string
	PaidOn           string
	AmountCents      int
	AllocatedCents   int
	UnallocatedCents int
	Note             string
	Source           string
	CreatedAt        time.Time
	Reversed         bool
	Allocations      []InvoicePaymentAllocationView
}

// InvoicePaymentBatchResult reports the committed batch and the invoices that
// became paid in this operation.
type InvoicePaymentBatchResult struct {
	Batch             InvoicePaymentBatchView
	SettledInvoiceIDs []int64
}

// InvoiceSessionRow is one tracked session billed on an invoice, as the invoice's
// appendix lists it: who, where, when and how long (FIN-06).
type InvoiceSessionRow struct {
	Person   string
	Project  string
	Activity string
	Start    time.Time
	End      time.Time
	Seconds  int
}

// SessionEditRow is one change to a session an invoice bills: who changed it,
// which field, and what it was before. The client is handed these rows as the
// history behind the hours, so they carry no ids.
type SessionEditRow struct {
	Activity string
	Actor    string
	// Field is the column the edit touched ("start_at" and friends) and Meta the
	// stored "field: before -> after" line, which the transport reads into words.
	Field string
	Meta  string
	Start time.Time
	At    time.Time
}

// InvoiceExportQuery selects the invoice lines an accountant downloads: the issued
// invoices of one workspace, optionally for one client and a period of invoice dates
// (FIN-05). A zero From or To leaves that side open; To is exclusive.
// PaymentLedgerRow is one received payment for the accountant's ledger.
type PaymentLedgerRow struct {
	PaidOn           string
	InvoiceNumber    string
	Client           string
	ClientINN        string
	AmountCents      int
	Currency         string
	Source           string
	Note             string
	PaymentID        int64
	AllocatedCents   int
	UnallocatedCents int
}

// InvoiceSnapshotSaveRequest stores what an invoice looked like when it was issued.
type InvoiceSnapshotSaveRequest struct {
	TeamID    int64
	InvoiceID int64
	Data      string
	// IssuedOn is the issue day kept with the snapshot, YYYY-MM-DD.
	IssuedOn string
}

// InvoiceHideNames is whether a sent invoice was frozen with the executors'
// names hidden; Frozen is false for a draft, which follows the workspace.
type InvoiceHideNames struct {
	Frozen bool
	Hide   bool
}

type InvoiceExportQuery struct {
	TeamID int64
	Client string
	// ClientProjects are the projects of the client card named Client: an
	// invoice over one of them is that client's even if it spells the name
	// differently.
	ClientProjects []int64
	From           time.Time
	To             time.Time
	// Zone is where the period of each document reads its days: a period that
	// starts at local midnight is stored as the previous evening in UTC, and the
	// export has to print the day the document prints, not the stored instant.
	Zone *time.Location
}

// InvoiceExportLine is one line of an issued invoice, as the accountant's export lists it.
type InvoiceExportLine struct {
	InvoiceID     int64
	InvoiceNumber string
	// IssuedOn is the issue day as the document states it, YYYY-MM-DD; for
	// an invoice issued before the day was kept it is empty and IssuedAt
	// (its creation) stands in.
	IssuedOn    string
	IssuedAt    time.Time
	Client      string
	Status      string
	Label       string
	Seconds     int
	RateCents   int
	AmountCents int
	Currency    string
	// The buyer of the document: its ИНН and КПП read from the details the
	// invoice was issued with, so the row loads into 1С without anyone
	// retyping them from the paper.
	ClientINN string
	ClientKPP string
	// SellerINN and SellerKPP are the workspace's own, read from the details
	// the document was issued with.
	SellerINN string
	SellerKPP string
	// Contract is the agreement the document names, copied from the client
	// card while the invoice was a draft.
	Contract string
	// PeriodFrom and PeriodTo are the days the document bills for, YYYY-MM-DD.
	PeriodFrom string
	PeriodTo   string
	// VATRate is the document's rate in percent, VAT included in the prices;
	// 0 for a document without VAT.
	VATRate int
	// UnapprovedWeeks is nil for an invoice made before the count was recorded.
	UnapprovedWeeks *int
}
