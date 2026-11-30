package invoicing

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/postcommit"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

// createDraft snapshots billable time and commits the invoice, lines, and
// billing stamps through one persistence operation.
func (s *Service) createDraft(ctx context.Context, request appmodel.InvoiceDraftRequest) (model.Invoice, []model.InvoiceLine, error) {
	if request.TeamID <= 0 || request.CallerID <= 0 {
		return model.Invoice{}, nil, ErrInvalidTeam
	}
	if !request.End.After(request.Start) {
		return model.Invoice{}, nil, ErrInvalidPeriod
	}
	if request.Options.ProjectID < 0 {
		return model.Invoice{}, nil, ErrInvalidProject
	}
	request.Options.RememberClient = request.Options.RememberClient && request.Options.ProjectID > 0
	inv, lines, err := s.writer.CreateInvoiceDraft(ctx, request)
	if err != nil {
		return model.Invoice{}, nil, fmt.Errorf("create invoice draft: %w", err)
	}
	return inv, lines, nil
}

// CreateDraftWithOverlapCheck completes the invoice creation use case while
// preserving the non-blocking nature of duplicate-document warnings.
func (s *Service) CreateDraftWithOverlapCheck(ctx context.Context, request appmodel.InvoiceDraftRequest) (DraftCreation, error) {
	if request.TeamID <= 0 || request.CallerID <= 0 {
		return DraftCreation{}, ErrInvalidTeam
	}
	request.Options.ClientDetails = model.NormalizeDetails(request.Options.ClientDetails)
	if bad := model.RequisiteProblems(request.Options.ClientDetails); len(bad) > 0 {
		return DraftCreation{}, &model.RequisitesError{Client: true, Fields: bad}
	}
	request.DueDate = strings.TrimSpace(request.DueDate)
	if _, err := time.Parse("2006-01-02", request.DueDate); request.DueDate != "" && err != nil {
		return DraftCreation{}, ErrInvalidDue
	}
	// Unapproved time is a warning, not a lock: the manager confirms it once (D-3).
	// The count stays on the invoice, so the accountant's export can tell a draft
	// made over unapproved weeks from a clean one.
	weeks, err := s.UnapprovedWeeks(ctx, request.TeamID, request.Options.ProjectID, request.Start, request.End)
	if err != nil {
		return DraftCreation{}, fmt.Errorf("check approved weeks: %w", err)
	}
	if len(weeks) > 0 && !request.ConfirmUnapproved {
		return DraftCreation{}, &model.UnapprovedWeeksError{Weeks: weeks}
	}
	count := len(weeks)
	request.UnapprovedWeeks = &count
	invoice, lines, err := s.createDraft(ctx, request)
	if err != nil {
		return DraftCreation{}, err
	}
	s.recordAudit(ctx, request.TeamID, request.CallerID, "invoice.create", invoice.Number, invoice.ClientName)
	labels := make([]string, 0, len(lines))
	var sessionIDs []int64
	for _, line := range lines {
		labels = append(labels, line.Label)
		sessionIDs = append(sessionIDs, line.SessionIDs...)
	}
	overlaps, advisoryErr := s.overlappingDocuments(ctx, appmodel.InvoiceOverlapQuery{
		TeamID: request.TeamID, ExcludeInvoiceID: invoice.ID,
		Start: request.Start, End: request.End, Labels: labels, SessionIDs: sessionIDs,
	})
	return DraftCreation{
		Invoice: invoice, Lines: lines, Overlaps: overlaps, AdvisoryError: advisoryErr,
	}, nil
}

// MarkSent moves a draft invoice to sent once. Duplicate or stale requests
// cannot move an already paid invoice backwards.
func (s *Service) MarkSent(ctx context.Context, request appmodel.InvoiceMutationRequest) error {
	if request.TeamID <= 0 {
		return ErrInvalidInvoice
	}
	if request.InvoiceID <= 0 || request.CallerID <= 0 {
		return ErrInvalidInvoice
	}
	if err := s.writer.MarkInvoiceSentOnce(ctx, request); err != nil {
		return fmt.Errorf("mark invoice sent: %w", err)
	}
	return nil
}

// RecordPayment applies a manual payment once and returns the persisted invoice
// number for audit and response mapping.
func (s *Service) RecordPayment(ctx context.Context, request appmodel.ManualPaymentRequest) (string, bool, error) {
	if request.TeamID <= 0 || request.InvoiceID <= 0 || request.CallerID <= 0 {
		return "", false, ErrInvalidInvoice
	}
	number, changed, err := s.writer.MarkInvoicePaidOnce(ctx, appmodel.InvoiceMutationRequest{
		TeamID: request.TeamID, InvoiceID: request.InvoiceID, CallerID: request.CallerID,
	})
	if err != nil {
		return "", false, fmt.Errorf("record invoice payment: %w", err)
	}
	return number, changed, nil
}

// RecordStripePayment applies a provider payment only when its checkout
// session matches the session stored on the invoice.
func (s *Service) recordStripePayment(ctx context.Context, teamID, invoiceID int64, sessionID string) (bool, error) {
	if teamID <= 0 || invoiceID <= 0 || sessionID == "" {
		return false, ErrInvalidInvoice
	}
	changed, err := s.writer.MarkInvoicePaidFromStripe(ctx, appmodel.InvoiceStripePaymentRequest{
		TeamID: teamID, InvoiceID: invoiceID, StripeSessionID: sessionID,
	})
	if err != nil {
		return false, fmt.Errorf("record Stripe invoice payment: %w", err)
	}
	return changed, nil
}

// RebuildDraft refreshes an invoice's lines from current billable time. The
// store rechecks draft status and replaces lines and session stamps atomically.
func (s *Service) RebuildDraft(ctx context.Context, request appmodel.InvoiceMutationRequest) error {
	if request.TeamID <= 0 {
		return ErrInvalidInvoice
	}
	if request.InvoiceID <= 0 || request.CallerID <= 0 {
		return ErrInvalidInvoice
	}
	if err := s.writer.RebuildInvoice(ctx, request); err != nil {
		return fmt.Errorf("rebuild invoice draft: %w", err)
	}
	s.recordAudit(ctx, request.TeamID, request.CallerID, "invoice.rebuild", strconv.FormatInt(request.InvoiceID, 10), "")
	return nil
}

// UpdateDraftDetails changes editable invoice metadata and remembered
// project-client defaults as one store operation. The store rechecks draft
// status to protect against a concurrent send.
func (s *Service) UpdateDraftDetails(ctx context.Context, request appmodel.InvoiceDraftUpdateRequest) error {
	if request.TeamID <= 0 || request.InvoiceID <= 0 || request.CallerID <= 0 {
		return ErrInvalidInvoice
	}
	request.Client = strings.TrimSpace(request.Client)
	if request.Client == "" {
		return ErrInvalidClient
	}
	current, err := s.reader.GetInvoiceDetails(ctx, appmodel.InvoiceLookupQuery{TeamID: request.TeamID, InvoiceID: request.InvoiceID})
	if err != nil {
		return fmt.Errorf("load invoice for edit: %w", err)
	}
	if current.Invoice.Status != "draft" {
		return model.ErrInvoiceNotDraft
	}
	// A draft can already have a client link or a payment link, which were
	// checked when they were made. Client numbers that do not check out are
	// refused here, so an edit can never put them in front of the client.
	// Details left as they were do not block changing the due date of a draft
	// saved before the check existed, but they never travel on to the
	// client card, which refuses them. Line endings are compared as text:
	// a textarea sends CRLF where the database keeps LF.
	request.Details = model.NormalizeDetails(request.Details)
	if bad := model.RequisiteProblems(request.Details); len(bad) > 0 &&
		(request.UpdateClientCard || request.Details != model.NormalizeDetails(current.Invoice.ClientDetails)) {
		return &model.RequisitesError{Client: true, Fields: bad}
	}
	request.ProjectID = current.Invoice.ProjectID
	request.Details, request.Email, request.Notes = strings.TrimSpace(request.Details), strings.TrimSpace(request.Email), strings.TrimSpace(request.Notes)
	request.DueDate = strings.TrimSpace(request.DueDate)
	if _, err := time.Parse("2006-01-02", request.DueDate); request.DueDate != "" && err != nil {
		return ErrInvalidDue
	}
	if err := s.writer.UpdateInvoiceMetaAndProjectClient(ctx, request); err != nil {
		return fmt.Errorf("update invoice details: %w", err)
	}
	s.recordAudit(ctx, request.TeamID, request.CallerID, "invoice.edit", current.Invoice.Number, "")
	return nil
}

// DeleteDraft delegates the state check and deletion to one locked
// persistence operation, so sent or paid documents cannot be removed.
func (s *Service) DeleteDraft(ctx context.Context, request appmodel.InvoiceMutationRequest) error {
	if request.TeamID <= 0 {
		return ErrInvalidInvoice
	}
	if request.InvoiceID <= 0 || request.CallerID <= 0 {
		return ErrInvalidInvoice
	}
	if err := s.writer.DeleteInvoice(ctx, request); err != nil {
		return fmt.Errorf("delete invoice draft: %w", err)
	}
	return nil
}

// CreateStripePaymentLink creates a provider checkout session and persists its
// URL and session ID on the invoice. Credentials and provider protocol details
// remain inside the invoicing workflow and its outbound ports.
func (s *Service) recordAudit(ctx context.Context, teamID, actorID int64, action, target, meta string) {
	effectCtx, cancel := postcommit.NewContext(ctx)
	defer cancel()
	if err := s.audit.Record(effectCtx, model.AuditRecord{
		TeamID: teamID, UserID: actorID, Action: action, Target: target, Meta: meta, IP: requestctx.ClientIP(ctx),
	}); err != nil {
		s.logger.Printf("invoicing: record %s audit for team %d: %v", action, teamID, err)
	}
}

// AssignHistoryToBillableProject moves an activity's entire unbilled history
// onto a billable project. The user must explicitly acknowledge that scope.
func (s *Service) AssignHistoryToBillableProject(ctx context.Context, request appmodel.AssignBillableHistoryRequest) error {
	if request.TeamID <= 0 {
		return ErrInvalidInvoice
	}
	teamID, activityID, projectID, callerID, confirmed := request.TeamID, request.ActivityID, request.ProjectID, request.CallerID, request.Confirmed
	if activityID <= 0 || projectID <= 0 || callerID <= 0 {
		return ErrInvalidInvoice
	}
	if !confirmed {
		return ErrHistoryConfirmationRequired
	}
	if err := s.writer.AssignUnassignedActivityForBilling(ctx, appmodel.AssignActivityProjectRequest{
		TeamID: teamID, ActivityID: activityID, ProjectID: projectID, CallerID: callerID,
	}); err != nil {
		return fmt.Errorf("assign activity history for billing: %w", err)
	}
	s.recordAudit(ctx, teamID, callerID, "activity.project", strconv.FormatInt(activityID, 10), strconv.FormatInt(projectID, 10))
	return nil
}

// SetReceipt updates the optional payment receipt attached to an invoice and
// advances its revision so prepared outbound documents can detect the edit.
func (s *Service) SetReceipt(ctx context.Context, request appmodel.InvoiceReceiptRequest) error {
	if request.TeamID <= 0 {
		return ErrInvalidInvoice
	}
	invoiceID, callerID, receipt := request.InvoiceID, request.CallerID, request.Receipt
	if invoiceID <= 0 || callerID <= 0 {
		return ErrInvalidInvoice
	}
	receipt = strings.TrimSpace(receipt)
	if len(receipt) > 300 {
		return ErrInvalidReceipt
	}
	request.Receipt = receipt
	if err := s.writer.SetInvoiceReceipt(ctx, request); err != nil {
		return fmt.Errorf("set invoice receipt: %w", err)
	}
	return nil
}

// BookPayment records a payment the manager typed in (FIN-08). The day is checked
// here; the amount against what is still owed and the sent-only rule are checked
// by the store, under the invoice's row lock. The result says whether this payment
// settled the invoice.
func (s *Service) BookPayment(ctx context.Context, request appmodel.InvoicePaymentRequest) (bool, error) {
	if request.TeamID <= 0 || request.InvoiceID <= 0 || request.CallerID <= 0 {
		return false, ErrInvalidInvoice
	}
	if _, err := time.Parse("2006-01-02", request.PaidOn); err != nil {
		return false, model.ErrPaymentDate
	}
	request.Note = strings.TrimSpace(request.Note)
	if runes := []rune(request.Note); len(runes) > 200 {
		request.Note = string(runes[:200])
	}
	settled, err := s.writer.RecordInvoicePayment(ctx, request)
	if err != nil {
		return false, fmt.Errorf("record invoice payment: %w", err)
	}
	s.recordAudit(ctx, request.TeamID, request.CallerID, "invoice.payment", strconv.FormatInt(request.InvoiceID, 10), strconv.Itoa(request.AmountCents))
	return settled, nil
}

// RecordPaymentBatch records one incoming payment and its initial allocations.
func (s *Service) RecordPaymentBatch(ctx context.Context, request appmodel.InvoicePaymentBatchRequest) (appmodel.InvoicePaymentBatchResult, error) {
	if request.TeamID <= 0 || request.CallerID <= 0 || request.AmountCents <= 0 {
		return appmodel.InvoicePaymentBatchResult{}, ErrInvalidInvoice
	}
	if _, err := time.Parse("2006-01-02", request.PaidOn); err != nil {
		return appmodel.InvoicePaymentBatchResult{}, model.ErrPaymentDate
	}
	request.ClientName = strings.TrimSpace(request.ClientName)
	request.Currency = strings.TrimSpace(request.Currency)
	request.Note = trimPaymentNote(request.Note)
	result, err := s.writer.RecordInvoicePaymentBatch(ctx, request)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, fmt.Errorf("record invoice payment batch: %w", err)
	}
	return result, nil
}

// AllocatePaymentBatch assigns more of an incoming payment's remainder.
func (s *Service) AllocatePaymentBatch(ctx context.Context, request appmodel.InvoicePaymentAllocationRequest) (appmodel.InvoicePaymentBatchResult, error) {
	if request.TeamID <= 0 || request.CallerID <= 0 || request.BatchID <= 0 || len(request.Allocations) == 0 {
		return appmodel.InvoicePaymentBatchResult{}, ErrInvalidInvoice
	}
	request.Note = trimPaymentNote(request.Note)
	result, err := s.writer.AllocateInvoicePaymentBatch(ctx, request)
	if err != nil {
		return appmodel.InvoicePaymentBatchResult{}, fmt.Errorf("allocate invoice payment batch: %w", err)
	}
	return result, nil
}

// ReversePaymentBatch reverses a whole incoming payment and its allocations.
func (s *Service) ReversePaymentBatch(ctx context.Context, request appmodel.InvoicePaymentBatchReverseRequest) error {
	if request.TeamID <= 0 || request.CallerID <= 0 || request.BatchID <= 0 {
		return ErrInvalidInvoice
	}
	request.Note = trimPaymentNote(request.Note)
	if request.Note == "" {
		return model.ErrPaymentReason
	}
	if err := s.writer.ReverseInvoicePaymentBatch(ctx, request); err != nil {
		return fmt.Errorf("reverse invoice payment batch: %w", err)
	}
	return nil
}

func trimPaymentNote(note string) string {
	note = strings.TrimSpace(note)
	if runes := []rune(note); len(runes) > 200 {
		note = string(runes[:200])
	}
	return note
}

// ReversePayment books a storno of a payment entered by mistake. The reason
// is required: a reversal without one is a hole in the books.
func (s *Service) ReversePayment(ctx context.Context, request appmodel.InvoicePaymentReverseRequest) error {
	if request.TeamID <= 0 || request.InvoiceID <= 0 || request.PaymentID <= 0 || request.CallerID <= 0 {
		return ErrInvalidInvoice
	}
	request.Note = strings.TrimSpace(request.Note)
	if runes := []rune(request.Note); len(runes) > 200 {
		request.Note = string(runes[:200])
	}
	if request.Note == "" {
		return model.ErrPaymentReason
	}
	if err := s.writer.ReverseInvoicePayment(ctx, request); err != nil {
		return fmt.Errorf("reverse invoice payment: %w", err)
	}
	s.recordAudit(ctx, request.TeamID, request.CallerID, "invoice.payment.reverse", strconv.FormatInt(request.InvoiceID, 10), strconv.FormatInt(request.PaymentID, 10))
	return nil
}

// Void cancels a sent invoice nothing was paid on. The reason is required:
// the client and the accountant both ask why a number was cancelled.
func (s *Service) Void(ctx context.Context, request appmodel.InvoiceVoidRequest) error {
	if request.TeamID <= 0 || request.InvoiceID <= 0 || request.CallerID <= 0 {
		return ErrInvalidInvoice
	}
	request.Reason = strings.TrimSpace(request.Reason)
	if runes := []rune(request.Reason); len(runes) > 300 {
		request.Reason = string(runes[:300])
	}
	if request.Reason == "" {
		return model.ErrPaymentReason
	}
	if err := s.writer.VoidInvoice(ctx, request); err != nil {
		return fmt.Errorf("void invoice: %w", err)
	}
	s.recordAudit(ctx, request.TeamID, request.CallerID, "invoice.void", strconv.FormatInt(request.InvoiceID, 10), request.Reason)
	return nil
}

// AddDraftLine appends a manual one-off fee or discount line to a draft invoice.
func (s *Service) AddDraftLine(ctx context.Context, request appmodel.InvoiceLineAddRequest) error {
	if request.TeamID <= 0 || request.InvoiceID <= 0 || request.CallerID <= 0 {
		return ErrInvalidInvoice
	}
	request.Label = strings.TrimSpace(request.Label)
	if request.Label == "" || request.AmountCents == 0 {
		return fmt.Errorf("line label and non-zero amount are required")
	}
	if err := s.writer.AddInvoiceLine(ctx, request); err != nil {
		return fmt.Errorf("add invoice line: %w", err)
	}
	s.recordAudit(ctx, request.TeamID, request.CallerID, "invoice.line_add", strconv.FormatInt(request.InvoiceID, 10), request.Label)
	return nil
}

// DeleteDraftLine removes a manual one-off line from a draft invoice.
func (s *Service) DeleteDraftLine(ctx context.Context, request appmodel.InvoiceLineDeleteRequest) error {
	if request.TeamID <= 0 || request.InvoiceID <= 0 || request.LineID <= 0 || request.CallerID <= 0 {
		return ErrInvalidInvoice
	}
	if err := s.writer.DeleteInvoiceLine(ctx, request); err != nil {
		return fmt.Errorf("delete invoice line: %w", err)
	}
	s.recordAudit(ctx, request.TeamID, request.CallerID, "invoice.line_delete", strconv.FormatInt(request.InvoiceID, 10), strconv.FormatInt(request.LineID, 10))
	return nil
}
