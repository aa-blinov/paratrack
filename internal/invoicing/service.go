// Package invoicing owns invoice creation workflows shared by HTTP and
// future non-HTTP adapters.
package invoicing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/depcheck"
	"github.com/aa-blinov/paratrack/internal/model"
)

// Reader exposes team-scoped invoice and billable-time queries.
type Reader interface {
	ListInvoiceDetails(context.Context, int64) ([]appmodel.InvoiceDetails, error)
	InvoiceHideNames(context.Context, appmodel.InvoiceLookupQuery) (appmodel.InvoiceHideNames, error)
	InvoiceIssuedSnapshot(context.Context, appmodel.InvoiceLookupQuery) (string, error)
	InvoiceVoidReason(context.Context, appmodel.InvoiceLookupQuery) (string, error)
	ListInvoiceShareLinks(context.Context, appmodel.InvoiceShareLookupQuery) ([]appmodel.InvoiceShareLinkView, error)
	SaveInvoiceIssuedSnapshot(context.Context, appmodel.InvoiceSnapshotSaveRequest) error
	GetInvoiceDetails(context.Context, appmodel.InvoiceLookupQuery) (appmodel.InvoiceDetails, error)
	FindInvoiceShareLink(context.Context, appmodel.InvoiceShareLookupQuery) (appmodel.InvoiceShareLookup, error)
	ListInvoiceSessions(context.Context, appmodel.InvoiceLookupQuery) ([]appmodel.InvoiceSessionRow, error)
	ListInvoiceSessionEdits(context.Context, appmodel.InvoiceLookupQuery) ([]appmodel.SessionEditRow, error)
	ReconcileClients(context.Context, appmodel.ReconcileQuery) ([]appmodel.ClientReconciliation, error)
	PreviewLines(context.Context, int64, time.Time, time.Time, int64) ([]model.InvoiceLine, error)
	Unbilled(context.Context, appmodel.UnbilledProjectQuery) ([]appmodel.UnbilledProject, error)
	UnassignedActivities(context.Context, int64) ([]appmodel.UnassignedActivity, error)
	ListUnapprovedTimeWeeks(context.Context, int64, int64, time.Time, time.Time) ([]string, error)
	OverlappingInvoices(context.Context, appmodel.InvoiceOverlapQuery) ([]string, error)
	TrackedSecondsForInvoice(ctx context.Context, teamID, invoiceID int64) (int, error)
	PaidCentsInMonth(ctx context.Context, teamID int64, fromDay, toDay string) (int, string, error)
	// OutstandingCents is what issued invoices still owe: the other half of
	// the money line on the overview (FIN-04).
	OutstandingCents(ctx context.Context, teamID int64) (int, string, error)
	ListInvoicePaymentBatches(context.Context, int64) ([]appmodel.InvoicePaymentBatchView, error)
	ListPaymentLedger(context.Context, appmodel.InvoiceExportQuery) ([]appmodel.PaymentLedgerRow, error)
	// InvoicePackageDraw is what an issued document took from a client's
	// prepaid hours (FIN-20).
	InvoicePackageDraw(context.Context, appmodel.InvoiceLookupQuery) (*appmodel.InvoicePackageDraw, error)
	// AccountantWorkspaces is the desk of a user who keeps books in more than
	// one workspace (FIN-22).
	AccountantWorkspaces(context.Context, int64, string) ([]appmodel.AccountantWorkspace, error)
}

// ProjectBillingReader provides the project catalog data needed to prepare
// invoice draft choices without making the transport coordinate project reads.
type ProjectBillingReader interface {
	ListProjects(context.Context, appmodel.ProjectCatalogQuery) ([]model.Project, error)
	ListProjectClients(context.Context, int64) (map[int64]model.ProjectClient, error)
}

// Writer exposes invoice transitions. The persistence adapter owns locking
// and atomic writes for these operations.
type Writer interface {
	CreateInvoiceDraft(context.Context, appmodel.InvoiceDraftRequest) (model.Invoice, []model.InvoiceLine, error)
	MarkInvoiceSentOnce(context.Context, appmodel.InvoiceMutationRequest) error
	MarkInvoicePaidOnce(context.Context, appmodel.InvoiceMutationRequest) (string, bool, error)
	MarkInvoicePaidFromStripe(context.Context, appmodel.InvoiceStripePaymentRequest) (bool, error)
	RebuildInvoice(context.Context, appmodel.InvoiceMutationRequest) error
	CreateInvoiceShareLink(context.Context, appmodel.InvoiceShareRequest) error
	RevokeInvoiceShareLinks(context.Context, appmodel.InvoiceShareRevokeRequest) (int64, error)
	DeleteInvoice(context.Context, appmodel.InvoiceMutationRequest) error
	UpdateInvoiceMetaAndProjectClient(context.Context, appmodel.InvoiceDraftUpdateRequest) error
	RecordInvoicePayment(context.Context, appmodel.InvoicePaymentRequest) (bool, error)
	ReverseInvoicePayment(context.Context, appmodel.InvoicePaymentReverseRequest) error
	RecordInvoicePaymentBatch(context.Context, appmodel.InvoicePaymentBatchRequest) (appmodel.InvoicePaymentBatchResult, error)
	AllocateInvoicePaymentBatch(context.Context, appmodel.InvoicePaymentAllocationRequest) (appmodel.InvoicePaymentBatchResult, error)
	ReverseInvoicePaymentBatch(context.Context, appmodel.InvoicePaymentBatchReverseRequest) error
	VoidInvoice(context.Context, appmodel.InvoiceVoidRequest) error
	SetPaymentURL(context.Context, appmodel.InvoicePaymentLinkSaveRequest) error
	AssignUnassignedActivityForBilling(context.Context, appmodel.AssignActivityProjectRequest) error
	SetInvoiceReceipt(context.Context, appmodel.InvoiceReceiptRequest) error
	AddInvoiceLine(context.Context, appmodel.InvoiceLineAddRequest) error
	DeleteInvoiceLine(context.Context, appmodel.InvoiceLineDeleteRequest) error
}

// StripeCredentials reads workspace credentials without exposing them to
// transport adapters.
type StripeCredentials interface {
	TeamStripe(context.Context, int64) (string, string, error)
}

// ManagerAuthorizer rechecks the actor's current workspace role before
// creating an external payment session.
type ManagerAuthorizer interface {
	TeamMemberRole(context.Context, appmodel.TeamMembershipQuery) (model.TeamRole, bool, error)
}

// StripeGateway contains the provider protocol operations used by invoicing.
// Its implementation belongs to the outbound adapter layer.
type StripeGateway interface {
	CreateCheckout(context.Context, string, StripeCheckoutRequest) (string, string, error)
	ExpireCheckout(context.Context, string, string) error
	ParseWebhookEvent([]byte) (StripeWebhookEvent, error)
	VerifyWebhookSignature(string, []byte, string, time.Time) bool
}

// StripeWebhookEvent is the provider payload subset needed by the invoicing
// workflow after protocol decoding.
type StripeWebhookEvent struct {
	Type          string
	SessionID     string
	InvoiceID     string
	TeamID        string
	PaymentStatus string
}

// StripeWebhookResult preserves the invoice workflow's public result name.
type StripeWebhookResult = appmodel.StripeWebhookResult

type StripeCheckoutRequest struct {
	InvoiceID     int64
	TeamID        int64
	TotalCents    int
	Currency      string
	InvoiceNumber string
	SuccessURL    string
}

type StripePaymentLink = appmodel.InvoiceStripePaymentLink

// Dependencies separates invoice queries from transactional commands.
// RecurringStore and RecurringNotifier belong to the recurring schedule (UX-20)
// and are optional: without them the schedule's passes answer at once.
type Dependencies struct {
	Reader              Reader
	Projects            ProjectBillingReader
	Writer              Writer
	Authorizer          ManagerAuthorizer
	StripeCredentials   StripeCredentials
	StripeGateway       StripeGateway
	StripeAPIKey        string
	StripeWebhookSecret string
	Audit               AuditRecorder
	Logger              Logger
	RecurringStore      RecurringStore
	RecurringNotifier   RecurringNotifier
}

type AuditRecorder interface {
	Record(context.Context, model.AuditRecord) error
}

type Logger interface {
	Printf(string, ...any)
}

var ErrIncompleteDependencies = errors.New("invoicing service dependencies are incomplete")

// Service coordinates invoice draft creation policy.
type Service struct {
	reader              Reader
	projects            ProjectBillingReader
	writer              Writer
	authorizer          ManagerAuthorizer
	stripeCredentials   StripeCredentials
	stripeGateway       StripeGateway
	stripeAPIKey        string
	stripeWebhookSecret string
	audit               AuditRecorder
	logger              Logger
	recurring           recurringSchedule
}

// DraftCreation is the result of creating a draft and running its advisory
// duplicate-document check. A failed advisory check never rolls back the draft.
type DraftCreation = appmodel.InvoiceDraftCreation

func NewService(deps Dependencies) (*Service, error) {
	if depcheck.IsNil(deps.Reader) {
		return nil, fmt.Errorf("%w: invoice reader", ErrIncompleteDependencies)
	}
	if depcheck.IsNil(deps.Writer) {
		return nil, fmt.Errorf("%w: invoice writer", ErrIncompleteDependencies)
	}
	if depcheck.IsNil(deps.Projects) {
		return nil, fmt.Errorf("%w: project billing reader", ErrIncompleteDependencies)
	}
	if depcheck.IsNil(deps.Audit) {
		return nil, fmt.Errorf("%w: audit recorder", ErrIncompleteDependencies)
	}
	if depcheck.IsNil(deps.Logger) {
		return nil, fmt.Errorf("%w: logger", ErrIncompleteDependencies)
	}
	return &Service{
		reader: deps.Reader, projects: deps.Projects, writer: deps.Writer, authorizer: deps.Authorizer,
		stripeCredentials: deps.StripeCredentials, stripeGateway: deps.StripeGateway,
		stripeAPIKey: deps.StripeAPIKey, stripeWebhookSecret: deps.StripeWebhookSecret,
		audit: deps.Audit, logger: deps.Logger,
	}, nil
}

// StartRecurring arms the monthly schedule (UX-20) on an already built service;
// a nil store keeps it unarmed.
func (s *Service) StartRecurring(store RecurringStore, notifier RecurringNotifier, now func() time.Time) error {
	return s.startRecurring(store, notifier, now)
}

var (
	ErrInvalidTeam                 = errors.New("invoice team id must be positive")
	ErrInvalidPeriod               = errors.New("invoice period must end after it starts")
	ErrInvalidProject              = errors.New("invoice project id cannot be negative")
	ErrNoBillableTime              = appmodel.ErrNoBillableTime
	ErrAlreadyBilled               = appmodel.ErrAlreadyBilled
	ErrMixedCurrency               = appmodel.ErrMixedCurrency
	ErrInvoiceNotDraft             = appmodel.ErrInvoiceNotDraft
	ErrStripeSessionMismatch       = appmodel.ErrStripeSessionMismatch
	ErrStripeSessionPending        = appmodel.ErrStripeSessionPending
	ErrInvalidInvoice              = appmodel.ErrInvalidInvoice
	ErrInvalidClient               = appmodel.ErrInvalidClient
	ErrInvalidDue                  = appmodel.ErrInvalidDue
	ErrInvalidPaymentLink          = appmodel.ErrInvalidPaymentLink
	ErrHistoryConfirmationRequired = appmodel.ErrHistoryConfirmationRequired
	ErrInvalidReceipt              = appmodel.ErrInvalidReceipt
	ErrStripeUnavailable           = appmodel.ErrStripeUnavailable
	ErrStripeKeyRejected           = appmodel.ErrStripeKeyRejected
	ErrInvalidStripeSignature      = appmodel.ErrInvalidStripeSignature
	ErrInvalidStripePayload        = appmodel.ErrInvalidStripePayload
	ErrInvalidStripeMetadata       = appmodel.ErrInvalidStripeMetadata
	ErrMissingStripePaymentStatus  = appmodel.ErrMissingStripePaymentStatus
)
