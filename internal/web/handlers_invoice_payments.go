package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/money"
)

// handleInvoicePaymentBatch records one incoming payment and its initial
// allocations. Form: amount, paid_on, client_id|client_name, currency, note,
// allocations[N][invoice_id], allocations[N][amount].
func (s *Server) handleInvoicePaymentBatch(w http.ResponseWriter, r *http.Request) {
	lang := resolveLang(r)
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18n.T(lang, "err.invalidInput"), http.StatusBadRequest)
		return
	}
	amount, err := money.ParseCents(moneyTyped(r.PostForm.Get("amount")))
	if err != nil || amount <= 0 {
		invoicePaymentsBack(w, r, false, i18n.T(lang, "inv.paymentAmountBad"))
		return
	}
	allocations, err := paymentAllocationsFromForm(r.PostForm)
	if err != nil {
		invoicePaymentsBack(w, r, false, i18n.T(lang, "inv.paymentAmountBad"))
		return
	}
	clientID := int64(0)
	if raw := strings.TrimSpace(r.PostForm.Get("client_id")); raw != "" {
		clientID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || clientID <= 0 {
			invoicePaymentsBack(w, r, false, i18n.T(lang, "inv.paymentAmountBad"))
			return
		}
	}
	result, err := s.services.Invoicing.Drafts.RecordPaymentBatch(r.Context(), appmodel.InvoicePaymentBatchRequest{
		TeamID: teamID(r), CallerID: authenticatedUserID(r), ClientID: clientID,
		ClientName: r.PostForm.Get("client_name"), Currency: r.PostForm.Get("currency"),
		PaidOn: strings.TrimSpace(r.PostForm.Get("paid_on")), AmountCents: amount,
		Note: r.PostForm.Get("note"), Allocations: allocations,
	})
	if err != nil {
		s.invoicePaymentBatchError(w, r, err)
		return
	}
	message := i18n.T(lang, "inv.paymentBatchSaved")
	if result.Batch.UnallocatedCents > 0 {
		message = fmt.Sprintf(i18n.T(lang, "inv.paymentBatchSavedRemainder"), moneyL(lang, result.Batch.UnallocatedCents, result.Batch.Currency))
	}
	invoicePaymentsBack(w, r, true, message)
}

// handleInvoicePaymentBatchAllocate assigns more of a batch's remainder.
func (s *Server) handleInvoicePaymentBatchAllocate(w http.ResponseWriter, r *http.Request) {
	lang := resolveLang(r)
	batchID, err := strconv.ParseInt(r.PathValue("batch"), 10, 64)
	if err != nil || batchID <= 0 {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18n.T(lang, "err.invalidInput"), http.StatusBadRequest)
		return
	}
	allocations, err := paymentAllocationsFromForm(r.PostForm)
	if err != nil || len(allocations) == 0 {
		invoicePaymentsBack(w, r, false, i18n.T(lang, "inv.paymentAmountBad"))
		return
	}
	result, err := s.services.Invoicing.Drafts.AllocatePaymentBatch(r.Context(), appmodel.InvoicePaymentAllocationRequest{
		TeamID: teamID(r), CallerID: authenticatedUserID(r), BatchID: batchID,
		Note: r.PostForm.Get("note"), Allocations: allocations,
	})
	if err != nil {
		s.invoicePaymentBatchError(w, r, err)
		return
	}
	message := i18n.T(lang, "inv.paymentBatchAllocated")
	if result.Batch.UnallocatedCents > 0 {
		message = fmt.Sprintf(i18n.T(lang, "inv.paymentBatchAllocatedRemainder"), moneyL(lang, result.Batch.UnallocatedCents, result.Batch.Currency))
	}
	invoicePaymentsBack(w, r, true, message)
}

// handleInvoicePaymentBatchReverse reverses a whole incoming payment.
func (s *Server) handleInvoicePaymentBatchReverse(w http.ResponseWriter, r *http.Request) {
	lang := resolveLang(r)
	batchID, err := strconv.ParseInt(r.PathValue("batch"), 10, 64)
	if err != nil || batchID <= 0 {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18n.T(lang, "err.invalidInput"), http.StatusBadRequest)
		return
	}
	err = s.services.Invoicing.Drafts.ReversePaymentBatch(r.Context(), appmodel.InvoicePaymentBatchReverseRequest{
		TeamID: teamID(r), CallerID: authenticatedUserID(r), BatchID: batchID, Note: r.PostForm.Get("note"),
	})
	if err != nil {
		s.invoicePaymentBatchError(w, r, err)
		return
	}
	invoicePaymentsBack(w, r, true, i18n.T(lang, "inv.paymentBatchReversed"))
}

func (s *Server) invoicePaymentBatchError(w http.ResponseWriter, r *http.Request, err error) {
	lang := resolveLang(r)
	var closed *model.PeriodClosedError
	switch {
	case errors.Is(err, model.ErrPaymentAmount):
		invoicePaymentsBack(w, r, false, i18n.T(lang, "inv.paymentTooMuch"))
	case errors.Is(err, model.ErrPaymentDate):
		invoicePaymentsBack(w, r, false, i18n.T(lang, "inv.paymentDateBad"))
	case errors.Is(err, model.ErrInvoiceNotPayable):
		invoicePaymentsBack(w, r, false, i18n.T(lang, "inv.paymentNotSent"))
	case errors.Is(err, model.ErrPaymentReason):
		invoicePaymentsBack(w, r, false, i18n.T(lang, "inv.reverseNeedsReason"))
	case errors.As(err, &closed):
		invoicePaymentsBack(w, r, false, monthClosedMessage(lang, closed))
	case errors.Is(err, model.ErrNotFound):
		http.NotFound(w, r)
	default:
		invoicePaymentsBack(w, r, false, s.invoiceErrorMessage(r, err))
	}
}

func paymentAllocationsFromForm(form url.Values) ([]appmodel.InvoicePaymentAllocationInput, error) {
	var out []appmodel.InvoicePaymentAllocationInput
	for i := 0; i < 100; i++ {
		idKey := fmt.Sprintf("allocations[%d][invoice_id]", i)
		amountKey := fmt.Sprintf("allocations[%d][amount]", i)
		idRaw := strings.TrimSpace(form.Get(idKey))
		amountRaw := strings.TrimSpace(form.Get(amountKey))
		if idRaw == "" && amountRaw == "" {
			continue
		}
		if idRaw == "" || amountRaw == "" {
			return nil, model.ErrPaymentAmount
		}
		invoiceID, err := strconv.ParseInt(idRaw, 10, 64)
		if err != nil || invoiceID <= 0 {
			return nil, model.ErrPaymentAmount
		}
		amount, err := money.ParseCents(moneyTyped(amountRaw))
		if err != nil || amount <= 0 {
			return nil, model.ErrPaymentAmount
		}
		out = append(out, appmodel.InvoicePaymentAllocationInput{InvoiceID: invoiceID, AmountCents: amount})
	}
	return out, nil
}

func invoicePaymentsBack(w http.ResponseWriter, r *http.Request, ok bool, message string) {
	http.Redirect(w, r, "/invoices?flash="+encodeFlash(ok, message)+"#payments", http.StatusSeeOther)
}
