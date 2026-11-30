package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
)

func (s *Server) buildInvoicesPage(r *http.Request) (invoicesPage, error) {
	snapshot, err := s.services.Invoicing.Queries.BuildIndex(r.Context(), appmodel.InvoiceIndexRequest{TeamID: teamID(r)})
	if err != nil {
		return invoicesPage{}, fmt.Errorf("build invoice index: %w", err)
	}
	lang := string(resolveLang(r))
	// Money the workspace is owed. A client says "we paid 50 000" and the
	// only way to answer is to add up what is still sent and unpaid — which
	// the list could not do, because every row carried its own amount and
	// nothing carried the sum. Grouped by currency the same way reports do,
	// so a workspace invoicing in two currencies does not get one wrong total.
	outstanding := map[string]int{}
	paid := map[string]int{}
	data := invoicesPage{
		pageData:         pageData{Title: "Invoices", Active: "invoices", Lang: lang, ReactApp: true},
		InvoicesReact:    true,
		Items:            make([]invoiceSummary, 0, len(snapshot.Invoices)),
		Projects:         make([]invoiceProjectOpt, 0, len(snapshot.DraftOptions.Projects)),
		Unbilled:         make([]unbilledView, 0, len(snapshot.Unbilled)),
		PaymentBatches:   make([]invoicePaymentBatchVM, 0, len(snapshot.PaymentBatches)),
		PaymentInvoices:  make([]invoicePaymentInvoiceVM, 0),
		TodayISO:         paymentToday(r),
		CanRecordPayment: canManage(r) || canReadFinance(r),
	}
	today := data.TodayISO
	settings, err := s.services.Teams.Settings.Settings(r.Context(), teamID(r))
	if err != nil {
		return invoicesPage{}, fmt.Errorf("load invoice requisites: %w", err)
	}
	data.RequisitesEmpty = strings.TrimSpace(settings.Requisites) == ""
	for _, item := range snapshot.Invoices {
		inv := item.Invoice
		switch inv.Status {
		case "paid":
			paid[inv.Currency] += item.TotalCents
		case "sent":
			outstanding[inv.Currency] += item.TotalCents - item.PaidCents
		}
		summary := invoiceSummary{
			ID: inv.ID, Number: inv.Number, Client: inv.ClientName, Status: inv.Status,
			Total: moneyL(resolveLang(r), item.TotalCents, inv.Currency),
			Hours: fmtHoursL(resolveLang(r), item.TotalHoursHundredths),
			// Periods are stored as the instant the workspace day starts, so they are
			// read in the workspace zone, not in the UTC of the stored value.
			Period: periodSpan(resolveLang(r), fmtDay(resolveLang(r), inv.PeriodStart.In(userLoc(r))),
				fmtDay(resolveLang(r), inv.PeriodEnd.In(userLoc(r)).AddDate(0, 0, -1))),
			Due: invoiceDueLabel(resolveLang(r), inv.DueDate), Overdue: invoiceCalledLate(inv.Status, inv.DueDate, inv.IssuedOn, today),
			// The day the document was issued, not the day its draft was made:
			// the register filters on this and a draft has none.
			Issued:      inv.IssuedOn,
			IssuedLabel: issuedDayLabel(resolveLang(r), inv.IssuedOn),
			Partial:     partialLabel(resolveLang(r), item),
			Currency:    inv.Currency,
		}
		// What a sent document still owes; nothing else is owed yet.
		if inv.Status == "sent" {
			summary.OutstandingCents = item.TotalCents - item.PaidCents
			if summary.OutstandingCents > 0 {
				data.PaymentInvoices = append(data.PaymentInvoices, invoicePaymentInvoiceVM{
					ID: inv.ID, Number: inv.Number, Client: inv.ClientName, Currency: inv.Currency,
					Outstanding: moneyL(resolveLang(r), summary.OutstandingCents, inv.Currency),
				})
			}
		}
		data.Items = append(data.Items, summary)
	}
	for _, payment := range snapshot.PaymentBatches {
		vm := invoicePaymentBatchVM{
			ID: payment.ID, Date: paymentDay(resolveLang(r), payment.PaidOn), Client: payment.ClientName,
			Currency: payment.Currency, Total: moneyL(resolveLang(r), payment.AmountCents, payment.Currency),
			Allocated:        moneyL(resolveLang(r), payment.AllocatedCents, payment.Currency),
			Unallocated:      moneyL(resolveLang(r), payment.UnallocatedCents, payment.Currency),
			UnallocatedCents: payment.UnallocatedCents, Note: payment.Note,
			Source: paymentSource(resolveLang(r), payment.Source), Reversed: payment.Reversed,
			CanAllocate: payment.ID > 0 && !payment.Reversed && payment.UnallocatedCents > 0,
			CanReverse:  payment.ID > 0 && !payment.Reversed,
			Allocations: make([]invoicePaymentAllocationVM, 0, len(payment.Allocations)),
		}
		for _, allocation := range payment.Allocations {
			vm.Allocations = append(vm.Allocations, invoicePaymentAllocationVM{
				InvoiceID:     allocation.InvoiceID,
				InvoiceNumber: allocation.InvoiceNumber,
				Amount:        moneyL(resolveLang(r), allocation.AmountCents, payment.Currency),
				Reversed:      allocation.Reverses > 0,
			})
		}
		data.PaymentBatches = append(data.PaymentBatches, vm)
	}
	data.Outstanding = moneyByCurrency(resolveLang(r), outstanding)
	data.Paid = moneyByCurrency(resolveLang(r), paid)
	data.HasOutstanding = len(outstanding) > 0
	if settings, err := s.services.Teams.Settings.Settings(r.Context(), teamID(r)); err == nil {
		data.RoundMinutes, data.RoundMode = settings.Billing.RoundMinutes, settings.Billing.RoundMode
	}
	// Default window: this month.
	now := userNow(r)
	data.DefStart = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	data.DefEnd = now.Format("2006-01-02")
	want, _ := strconv.ParseInt(r.URL.Query().Get("project"), 10, 64)
	// A link that names the day it wants keeps it; everything else is the
	// form's own default, and a preselected project replaces that below.
	from := r.URL.Query().Get("from")
	if from != "" {
		if _, err := time.Parse("2006-01-02", from); err == nil {
			data.DefStart = from
		}
	}
	options := snapshot.DraftOptions
	data.Billable = options.HasBillable
	// Each client's billing period start day, by client id: the form offers the
	// window that client's books closed on instead of the calendar month, so a
	// customer billed from the 25th does not need the dates typed in again.
	billingWindows := map[int64][2]int{}
	billingCards := map[int64]string{}
	if catalog, err := s.services.Clients.List(r.Context(), appmodel.ClientCatalogQuery{TeamID: teamID(r), IncludeArchived: true}); err == nil {
		for _, client := range catalog {
			billingWindows[client.ID] = [2]int{client.BillingDay, client.BillingEndDay}
			billingCards[client.ID] = client.Contract
		}
	}
	// The companies of each card, by client id: a group's invoice names one of
	// them, and picking it changes the buyer, the реквизиты and the number.
	entitiesByClient := map[int64][]invoiceEntityOpt{}
	if entities, err := s.services.Clients.AllEntities(r.Context(), teamID(r)); err == nil {
		for _, entity := range entities {
			entitiesByClient[entity.ClientID] = append(entitiesByClient[entity.ClientID], invoiceEntityOpt{
				ID: entity.ID, Name: entity.Name, Details: entity.Details, Contract: entity.Contract,
			})
		}
	}
	unbilledSince := map[int64]time.Time{}
	for _, item := range snapshot.Unbilled {
		unbilledSince[item.ProjectID] = item.Since
	}
	for _, projectOption := range options.Projects {
		project := projectOption.Project
		option := invoiceProjectOpt{
			ID: project.ID, Name: project.Name, Selected: project.ID == want,
			Eligible: projectOption.Eligible, HasClientCard: projectOption.Client.Card,
		}
		window := billingWindows[project.ClientID]
		option.BillingDay, option.BillingEndDay = window[0], window[1]
		option.BillingLabel = billingPeriodLabel(resolveLang(r), option.BillingDay, option.BillingEndDay)
		option.PeriodStart, option.PeriodEnd = clientPeriodDates(option.BillingDay, option.BillingEndDay, unbilledSince[project.ID], now)
		// The rate prices every line of a draft, yet nothing on the page said
		// what it was: a person had to open the project to learn the number
		// the form was about to multiply by. The workspace currency is the
		// invoice's own default; a project with its own currency shows that
		// on the invoice it produces.
		if project.BillableRateCents != nil && *project.BillableRateCents > 0 {
			option.Rate = moneyL(resolveLang(r), *project.BillableRateCents, settings.Currency)
		}
		if projectOption.HasClient {
			option.ClientName = projectOption.Client.Name
			option.ClientDetails = projectOption.Client.Details
			option.ClientEmail = projectOption.Client.Email
		}
		if card, seen := billingCards[project.ClientID]; seen {
			option.Contract = card
		}
		option.Entities = entitiesByClient[project.ClientID]
		if option.Selected {
			data.Prefill = option
			// Arriving with ?project= is the same act as picking it in the
			// list, so the client's closed period is what the form opens on.
			if from == "" && option.PeriodStart != "" {
				data.DefStart, data.DefEnd = option.PeriodStart, option.PeriodEnd
			}
		}
		data.Projects = append(data.Projects, option)
	}
	data.Unbilled = unbilledViewsFrom(snapshot.Unbilled, r)
	data.Unassigned = make([]unassignedActivityView, 0, len(snapshot.Unassigned))
	for _, activity := range snapshot.Unassigned {
		data.Unassigned = append(data.Unassigned, unassignedActivityView{
			ID: activity.ID, Sessions: activity.Sessions, Name: activity.Name, Billed: activity.Billed,
		})
	}
	if flash := r.URL.Query().Get("flash"); flash != "" {
		data.Flash, data.FlashOK = decodeFlash(flash, resolveLang(r))
	}
	reconcile, err := s.reconcileOf(r, userNow(r))
	if err != nil {
		return invoicesPage{}, fmt.Errorf("reconcile invoices: %w", err)
	}
	data.Reconcile = reconcile
	return data, nil
}

// clientPeriodDates is the window the invoice form offers for a client whose
// books close on their own days, as the two dates the form takes: the start and
// the last day included.
//
// The calendar month keeps the form's own default (the running month up to
// today), which is what every workspace is used to: a rule nobody set must not
// change what the button does. Any other rule gets the window that closed, and
// it starts no earlier than the unbilled time it is meant to bill: 20 October
// to 24 November covers a client's period on the 25th while two weeks of it are
// already invoiced.
func clientPeriodDates(day, endDay int, unbilledSince time.Time, now time.Time) (string, string) {
	if day == model.DefaultBillingDay && endDay >= model.DefaultBillingEndDay {
		return "", ""
	}
	if day < 1 || day > model.MaxBillingDay {
		return "", ""
	}
	start, end := model.LastCompletedBillingPeriod(day, endDay, now, now.Location())
	if !unbilledSince.IsZero() && unbilledSince.After(start) && unbilledSince.Before(end) {
		start = time.Date(unbilledSince.Year(), unbilledSince.Month(), unbilledSince.Day(), 0, 0, 0, 0, now.Location())
	}
	// The form's end is the last day included, the same convention the manual
	// form sends; the stored end stays the exclusive midnight.
	return start.Format("2006-01-02"), end.AddDate(0, 0, -1).Format("2006-01-02")
}

// partialLabel says how far a partly paid invoice got, or nothing otherwise.
func partialLabel(lang i18n.Lang, item appmodel.InvoiceSummaryResult) string {
	if item.PaidCents <= 0 || item.PaidCents >= item.TotalCents {
		return ""
	}
	return fmt.Sprintf(i18n.T(lang, "inv.partialOf"), moneyL(lang, item.PaidCents, item.Invoice.Currency), moneyL(lang, item.TotalCents, item.Invoice.Currency))
}
