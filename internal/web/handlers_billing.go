package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/money"
)

// ---------------------------------------------------------------------------
// Invoice documents and online payment (Stripe Checkout).
// ---------------------------------------------------------------------------

// handleInvoicePDF streams a downloadable PDF of the invoice.
// invoiceShareResponse is the link a manager just made: shown once, with its end.
type invoiceShareResponse struct {
	URL       string `json:"url"`
	ExpiresAt string `json:"expires_at"`
}

func (invoiceShareResponse) isJSONResponse() {}

// handleInvoiceShare makes a client's link to the invoice's PDF. The address is the only
// answer that carries the token; the manager sends it on (FIN-13).
func (s *Server) handleInvoiceShare(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		s.writeJSONStatus(w, http.StatusNotFound, apiErrorResponse{Error: "not found"})
		return
	}
	now := userNow(r)
	token, expires, err := s.services.Invoicing.Shares.CreateShareLink(r.Context(), appmodel.InvoiceShareRequest{
		TeamID: teamID(r), InvoiceID: id, CallerID: authenticatedUserID(r), Now: now,
	})
	if err != nil {
		switch {
		case errors.Is(err, model.ErrNotFound):
			s.writeJSONStatus(w, http.StatusNotFound, apiErrorResponse{Error: "not found"})
		case errors.Is(err, model.ErrForbidden):
			s.writeJSONStatus(w, http.StatusForbidden, apiErrorResponse{Error: "forbidden"})
		case errors.Is(err, model.ErrInvoiceNotIssued):
			s.writeJSONStatus(w, http.StatusConflict, apiErrorResponse{Error: i18n.T(resolveLang(r), "inv.linkNotIssued")})
		case errors.As(err, new(*model.RequisitesError)):
			s.writeJSONStatus(w, http.StatusConflict, apiErrorResponse{Error: s.invoiceErrorMessage(r, err)})
		default:
			s.writeInternalJSONError(w, err)
		}
		return
	}
	s.audit(r, "invoice.share", strconv.FormatInt(id, 10), "")
	s.writeJSON(w, invoiceShareResponse{
		URL:       s.publicBaseURL(r) + "/share/invoices/" + token + ".pdf",
		ExpiresAt: fmtDate(resolveLang(r), expires.In(userLoc(r))),
	})
}

// handleSharedInvoicePDF serves an invoice to a client without an account, by the link a
// manager made (FIN-13). An unknown or expired token is not found, so the answer never
// says whether an invoice exists. Nothing from the page is cached.
func (s *Server) handleSharedInvoicePDF(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSuffix(r.PathValue("token"), ".pdf")
	link, err := s.services.Invoicing.Shares.ResolveShareLink(r.Context(), token, s.config.Now())
	if errors.Is(err, model.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	team, err := s.services.Teams.Directory.FindByID(r.Context(), link.TeamID)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	r = r.WithContext(WithTeam(r.Context(), team))
	_, vm, _, err := s.invoiceVMFor(r, link.InvoiceID, false)
	if err != nil {
		s.invoiceLoadError(w, r, err)
		return
	}
	// A voided invoice says so to the client instead of a bare "not found",
	// so nobody pays a cancelled number.
	if vm.Status == "void" {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusGone)
		msg := fmt.Sprintf(i18n.T(resolveLang(r), "inv.voidShared"), vm.Number)
		if vm.VoidReason != "" {
			msg += " " + vm.VoidReason
		}
		_, _ = w.Write([]byte(msg))
		return
	}
	pdf, err := renderInvoicePDF(vm, vm.Seller, resolveLang(r))
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+invoicePDFName(vm)+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	_, _ = w.Write(pdf)
}

// handleSharedInvoiceEditsPDF is the same client's link, one document further:
// the history behind the hours this invoice bills. It is what a freelancer hands
// to a client who asks who moved the hours, and it carries only the sessions of
// that invoice — no other client's projects, no ids, no workspace pages.
func (s *Server) handleSharedInvoiceEditsPDF(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSuffix(r.PathValue("token"), ".pdf")
	link, err := s.services.Invoicing.Shares.ResolveShareLink(r.Context(), token, s.config.Now())
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		s.writeInternalError(w, err)
		return
	}
	team, err := s.services.Teams.Directory.FindByID(r.Context(), link.TeamID)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	r = r.WithContext(WithTeam(r.Context(), team))
	inv, vm, _, err := s.invoiceVMFor(r, link.InvoiceID, false)
	if err != nil {
		s.invoiceLoadError(w, r, err)
		return
	}
	if vm.Status == "void" {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusGone)
		_, _ = w.Write([]byte(fmt.Sprintf(i18n.T(resolveLang(r), "inv.voidShared"), vm.Number)))
		return
	}
	lang := resolveLang(r)
	rows, err := s.services.Invoicing.Queries.SessionEdits(r.Context(), appmodel.InvoiceLookupQuery{TeamID: link.TeamID, InvoiceID: inv.ID})
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	hide, err := s.invoiceHidesNames(r, inv)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	pdf, err := renderInvoiceEditsPDF(vm, editRowsVM(rows, userLoc(r), hide, lang), vm.Seller, lang)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+invoicePDFName(vm)+`-edits.pdf"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	_, _ = w.Write(pdf)
}

// editChange writes one edit as the client reads it: the field name, and the
// value before and after in the shape that field has. Seconds become a length,
// timestamps a day and a time in the reader's zone; an unknown field keeps what
// the log stored.
func editChange(lang i18n.Lang, loc *time.Location, row appmodel.SessionEditRow) string {
	label := sessionFieldLabel(lang, row.Field)
	if label == "" {
		return sessionEditDetail(lang, row.Meta)
	}
	_, rest, ok := strings.Cut(row.Meta, ": ")
	if !ok {
		return sessionEditDetail(lang, row.Meta)
	}
	before, after, ok := strings.Cut(rest, " -> ")
	if !ok {
		return label + ": " + rest
	}
	switch row.Field {
	case "start_at", "end_at":
		before, after = editClock(before, loc), editClock(after, loc)
	case "accumulated_seconds":
		before, after = editLength(lang, before), editLength(lang, after)
	}
	return label + ": " + before + " → " + after
}

// editClock writes a stored timestamp as a day and a time, leaving a value it
// cannot read as it came.
func editClock(value string, loc *time.Location) string {
	// A session stores its clock without a zone ("2026-11-05T09:00:00.000"),
	// so the reading is done in UTC and moved to the reader's zone after.
	for _, layout := range []string{
		"2006-01-02T15:04:05.000Z", time.RFC3339Nano, time.RFC3339,
		"2006-01-02T15:04:05.000", "2006-01-02T15:04:05", "2006-01-02 15:04:05",
	} {
		if at, err := time.ParseInLocation(layout, value, time.UTC); err == nil {
			return at.In(loc).Format("02.01 15:04")
		}
	}
	return value
}

// editLength writes a stored number of seconds as a length.
func editLength(lang i18n.Lang, value string) string {
	if seconds, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && seconds >= 0 {
		return fmtDurL(lang, seconds)
	}
	return value
}

// editRowsVM turns the audit rows into the document's lines: the day the hour
// belongs to, the work, and the change written as a person reads it.
func editRowsVM(rows []appmodel.SessionEditRow, loc *time.Location, hidePeople bool, lang i18n.Lang) []editRowVM {
	out := make([]editRowVM, 0, len(rows))
	for _, row := range rows {
		actor := row.Actor
		if hidePeople {
			actor = ""
		}
		out = append(out, editRowVM{
			When:   row.At.In(loc).Format("02.01 15:04"),
			Day:    row.Start.In(loc).Format("02.01"),
			Work:   row.Activity,
			Actor:  actor,
			Change: editChange(lang, loc, row),
		})
	}
	return out
}

// handleInvoicesExportCSV is the accountant's download: the lines of the issued invoices,
// one row each, for one client and a period of invoice dates in the viewer's zone (FIN-05).
func (s *Server) handleInvoicesExportCSV(w http.ResponseWriter, r *http.Request) {
	loc := userLoc(r)
	query := appmodel.InvoiceExportQuery{TeamID: teamID(r), Client: strings.TrimSpace(r.URL.Query().Get("export_client")), Zone: loc}
	query.ClientProjects = s.clientCardProjects(r, query.Client)
	valid := true
	if value := r.URL.Query().Get("export_from"); value != "" {
		day, err := time.ParseInLocation("2006-01-02", value, loc)
		query.From, valid = day, valid && err == nil
	}
	if value := r.URL.Query().Get("export_to"); value != "" {
		day, err := time.ParseInLocation("2006-01-02", value, loc)
		query.To, valid = day.AddDate(0, 0, 1), valid && err == nil
	}
	if !valid || (!query.From.IsZero() && !query.To.IsZero() && query.To.Before(query.From)) {
		http.Error(w, i18n.T(resolveLang(r), "export.invalidPeriod"), http.StatusBadRequest)
		return
	}
	rows, err := s.services.Invoicing.Queries.ExportLines(r.Context(), query)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	s.audit(r, "invoice.export", "", "")
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="invoices-export.csv"`)
	// An issued invoice is exported as it went out: its kept line labels and
	// seller, so the register and the document agree.
	seller := s.sellerName(r)
	issued := map[int64]invoiceIssued{}
	position := map[int64]int{}
	for i := range rows {
		id := rows[i].InvoiceID
		snap, seen := issued[id]
		if !seen {
			if raw, err := s.services.Invoicing.Queries.IssuedSnapshot(r.Context(), appmodel.InvoiceLookupQuery{TeamID: teamID(r), InvoiceID: id}); err == nil && raw != "" {
				_ = json.Unmarshal([]byte(raw), &snap)
			}
			issued[id] = snap
		}
		position[id]++
	}
	// The kept labels replace the live ones only when the invoice has as many
	// lines as were kept, as on the document; otherwise the live ones stand.
	lines := map[int64]int{}
	for _, row := range rows {
		lines[row.InvoiceID]++
	}
	position = map[int64]int{}
	for i := range rows {
		id := rows[i].InvoiceID
		if snap := issued[id]; len(snap.Labels) == lines[id] {
			rows[i].Label = snap.Labels[position[id]]
		}
		position[id]++
	}
	executor := func(id int64) string {
		if name := issued[id].Seller; name != "" {
			return name
		}
		return seller
	}
	if err := writeInvoicesExportCSV(w, rows, executor, loc, dialectOf(r)); err != nil {
		s.logInternalError(err)
	}
}

// handleInvoiceSessionsCSV is the invoice's appendix: the sessions it bills, one row
// each, by day, in the viewer's zone (FIN-06). The page lists the invoice's lines summed;
// this is where the hours can be checked against the time they came from.
func (s *Server) handleInvoiceSessionsCSV(w http.ResponseWriter, r *http.Request) {
	inv, _, _, err := s.loadInvoiceVM(r, false)
	if err != nil {
		s.invoiceLoadError(w, r, err)
		return
	}
	body, err := s.invoiceSessionsCSV(r, inv.ID)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	s.audit(r, "invoice.sessions", inv.Number, "")
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="invoice-%d-sessions.csv"`, inv.ID))
	_, _ = w.Write(body)
}

// invoiceSessionsCSV is the invoice's appendix as a file: one row per billed
// session, people's names left out when the workspace hides them on invoices.
func (s *Server) invoiceSessionsCSV(r *http.Request, invoiceID int64) ([]byte, error) {
	rows, err := s.invoiceSessionRows(r, invoiceID)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	// The appendix goes to the client's accountant: the dialect a person opens.
	// Names are already left out of the rows when the invoice hides them.
	if err := writeInvoiceSessionsCSV(&buf, rows, userLoc(r), false, excelDialect(r)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// invoiceSessionRows is what the documents show behind the hours: the sessions
// the invoice bills, as the client was given them once the invoice was issued,
// and as they are now while it is a draft. People's names are left out when the
// invoice hides them.
func (s *Server) invoiceSessionRows(r *http.Request, invoiceID int64) ([]appmodel.InvoiceSessionRow, error) {
	rows, err := s.liveInvoiceSessions(r, invoiceID)
	if err != nil {
		return nil, err
	}
	// An issued invoice's appendix is the one the client was given.
	if raw, err := s.services.Invoicing.Queries.IssuedSnapshot(r.Context(), appmodel.InvoiceLookupQuery{TeamID: teamID(r), InvoiceID: invoiceID}); err == nil && raw != "" {
		var issued invoiceIssued
		if json.Unmarshal([]byte(raw), &issued) == nil && issued.Sessions != nil {
			rows = issued.Sessions
		}
	}
	return rows, nil
}

// actSessions shapes those rows for the act: the day in the viewer's zone, the
// hours as the document writes them, and no person column at all when every
// name was left out — a column of dashes says less than no column.
func (s *Server) actSessions(r *http.Request, invoiceID int64, lang i18n.Lang) ([]actSession, bool) {
	rows, err := s.invoiceSessionRows(r, invoiceID)
	if err != nil {
		s.logInternalError(err)
		return nil, false
	}
	loc := userLoc(r)
	out := make([]actSession, 0, len(rows))
	withPeople := false
	for _, row := range rows {
		if row.Person != "" {
			withPeople = true
		}
		out = append(out, actSession{
			Day: row.Start.In(loc).Format("02.01"), Person: row.Person,
			Project: row.Project, Activity: row.Activity,
			Hours: fmtHoursL(lang, money.HoursHundredths(row.Seconds)),
		})
	}
	return out, withPeople
}

// liveInvoiceSessions reads the billed sessions as they are now, with the
// people's names left out when the invoice hides them.
func (s *Server) liveInvoiceSessions(r *http.Request, invoiceID int64) ([]appmodel.InvoiceSessionRow, error) {
	rows, err := s.services.Invoicing.Queries.Sessions(r.Context(), appmodel.InvoiceLookupQuery{TeamID: teamID(r), InvoiceID: invoiceID})
	if err != nil {
		return nil, err
	}
	hide, err := s.invoiceHidesNames(r, model.Invoice{ID: invoiceID})
	if err != nil {
		return nil, err
	}
	if hide {
		for i := range rows {
			rows[i].Person = ""
		}
	}
	return rows, nil
}

func (s *Server) handleInvoicePDF(w http.ResponseWriter, r *http.Request) {
	inv, vm, _, err := s.loadInvoiceVM(r, false)
	if err != nil {
		s.invoiceLoadError(w, r, err)
		return
	}
	pdf, err := renderInvoicePDF(vm, vm.Seller, resolveLang(r))
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	s.audit(r, "invoice.pdf", inv.Number, "")
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+invoicePDFName(vm)+`"`)
	w.Write(pdf)
}

// handleInvoiceAct shows the certificate of completion for an invoice.
func (s *Server) handleInvoiceAct(w http.ResponseWriter, r *http.Request) {
	inv, vm, _, err := s.loadInvoiceVM(r, false)
	if err != nil {
		s.invoiceLoadError(w, r, err)
		return
	}
	// The act prints its own proof: the breakdown of the work behind the hours.
	// The PDF always had it and the screen did not, so a printed act said less
	// than the file beside it.
	vm.Sessions, vm.SessionsWithPeople = s.actSessions(r, inv.ID, resolveLang(r))
	data := invoiceDetailPage{pageData: pageData{Title: inv.Number, Active: "invoices", Lang: string(resolveLang(r))}, InvoiceActReact: true, Inv: vm}
	data.Seller = vm.Seller
	s.renderPageForRequest(w, r, inv.Number, "invoices", &data)
}

func (s *Server) handleInvoiceActPDF(w http.ResponseWriter, r *http.Request) {
	inv, vm, _, err := s.loadInvoiceVM(r, false)
	if err != nil {
		s.invoiceLoadError(w, r, err)
		return
	}
	lang := resolveLang(r)
	vm.Sessions, vm.SessionsWithPeople = s.actSessions(r, inv.ID, lang)
	pdf, err := renderDocPDF(vm, vm.Seller, lang, true)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	s.audit(r, "invoice.act_pdf", inv.Number, "")
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="act-`+strings.ReplaceAll(inv.Number, " ", "-")+`.pdf"`)
	w.Write(pdf)
}

// handleInvoicePayLink creates a Stripe Checkout session (or accepts a
// manual payment URL) and stores it on the invoice.
//
// Form: mode=stripe|manual, url (for manual).
func (s *Server) handleInvoicePayLink(w http.ResponseWriter, r *http.Request) {
	invoiceID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || invoiceID <= 0 {
		s.invoiceLoadError(w, r, model.ErrNotFound)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18n.T(resolveLang(r), "err.invalidInput"), http.StatusBadRequest)
		return
	}
	mode := strings.TrimSpace(r.PostForm.Get("mode"))
	fail := func(msg string) {
		http.Redirect(w, r, "/invoices/"+strconv.FormatInt(invoiceID, 10)+"?flash="+encodeFlash(false, msg),
			http.StatusSeeOther)
	}
	if mode == "manual" {
		link := strings.TrimSpace(r.PostForm.Get("url"))
		if err := s.services.Invoicing.PaymentLinks.SetManualPaymentLink(operationContext(r), appmodel.InvoiceManualLinkRequest{TeamID: teamID(r), InvoiceID: invoiceID, CallerID: authenticatedUserID(r), PaymentURL: link}); err != nil {
			if errors.Is(err, appmodel.ErrInvalidPaymentLink) {
				fail("payment link must be an http(s) URL")
				return
			}
			fail(s.invoiceErrorMessage(r, err))
			return
		}
		http.Redirect(w, r, "/invoices/"+strconv.FormatInt(invoiceID, 10)+"?flash="+encodeFlash(true, "payment link saved"),
			http.StatusSeeOther)
		return
	}

	// Stripe Checkout
	_, err = s.services.Invoicing.PaymentLinks.CreateStripePaymentLink(operationContext(r), appmodel.InvoiceStripeLinkRequest{
		TeamID: teamID(r), InvoiceID: invoiceID, CallerID: authenticatedUserID(r),
		SuccessURL: s.publicBaseURL(r) + "/invoices/" + strconv.FormatInt(invoiceID, 10),
	})
	if err != nil {
		if errors.Is(err, model.ErrForbidden) || errors.Is(err, appmodel.ErrInvalidInvoice) {
			fail(s.invoiceErrorMessage(r, err))
		} else if reason, ok := stripeLinkReason(resolveLang(r), err); ok {
			s.logger.Printf("web: stripe payment link for invoice %d: %v", invoiceID, err)
			fail(reason)
		} else {
			s.logInternalError(err)
			fail(i18n.T(resolveLang(r), "err.internal"))
		}
		return
	}
	http.Redirect(w, r, "/invoices/"+strconv.FormatInt(invoiceID, 10)+"?flash="+encodeFlash(true, "payment link created"),
		http.StatusSeeOther)
}

// stripeLinkReason names the setting a refused Stripe link depends on. ok is false for
// an outage or any other failure: the owner cannot fix those in the settings, so they
// keep the general sentence and go to the log.
func stripeLinkReason(lang i18n.Lang, err error) (reason string, ok bool) {
	switch {
	case errors.Is(err, appmodel.ErrStripeKeyRejected):
		return i18n.T(lang, "stripe.keyRejected"), true
	case errors.Is(err, appmodel.ErrStripeUnavailable):
		return i18n.T(lang, "stripe.notConfigured"), true
	}
	return "", false
}

// handleStripeWebhook marks an invoice paid when Stripe says
// checkout.session.completed. Body is verified against the team's
// webhook secret when present (or STRIPE_WEBHOOK_SECRET).
func (s *Server) handleStripeWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", 400)
		return
	}
	_, err = s.services.Billing.ProcessStripeWebhook(r.Context(), appmodel.StripeWebhookRequest{
		Event: appmodel.StripePaymentEvent{
			Signature: r.Header.Get("Stripe-Signature"), Body: body, ReceivedAt: userNow(r),
		},
		ClientIP: clientIP(r),
	})
	if err != nil {
		if errors.Is(err, appmodel.ErrInvalidStripePayload) {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if errors.Is(err, appmodel.ErrInvalidStripeSignature) {
			http.Error(w, "bad signature", http.StatusBadRequest)
			return
		}
		if errors.Is(err, appmodel.ErrMissingStripePaymentStatus) {
			http.Error(w, "missing checkout payment status", http.StatusBadRequest)
			return
		}
		if errors.Is(err, appmodel.ErrInvalidStripeMetadata) {
			http.Error(w, "invalid payment metadata", http.StatusBadRequest)
			return
		}
		if errors.Is(err, model.ErrNotFound) {
			w.WriteHeader(200) // not ours to retry
			return
		}
		if errors.Is(err, appmodel.ErrStripeSessionMismatch) {
			w.WriteHeader(200) // stale or unrelated checkout session; retry cannot repair it
			return
		}
		if errors.Is(err, appmodel.ErrStripeSessionPending) {
			http.Error(w, "checkout session is not persisted yet", http.StatusServiceUnavailable)
			return // the provider should retry after payment-link persistence commits
		}
		s.writeInternalError(w, err) // Stripe retries
		return
	}
	w.WriteHeader(200)
}

// handleInvoiceMarkPaid is the manual "record payment" button.
func (s *Server) handleInvoiceMarkPaid(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if inv, vm, _, err := s.invoiceVMFor(r, id, false); err == nil && inv.Status == "draft" {
		if err := s.freezeIssuedUnlessKept(r, inv, &vm); err != nil {
			s.logInternalError(err)
		}
	}
	if err := s.services.Billing.RecordManualPayment(r.Context(), appmodel.ManualPaymentRequest{
		TeamID: teamID(r), InvoiceID: id, CallerID: authenticatedUserID(r), ClientIP: clientIP(r),
	}); err != nil {
		http.Redirect(w, r, "/invoices/"+strconv.FormatInt(id, 10)+"?flash="+encodeFlash(false, s.invoiceErrorMessage(r, err)),
			http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/invoices/"+strconv.FormatInt(id, 10)+"?flash="+encodeFlash(true, "marked paid"),
		http.StatusSeeOther)
}

func (s *Server) invoiceLoadError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, model.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	s.writeInternalError(w, err)
}

// handlePaymentLedgerCSV is the accountant's ledger of received payments: one
// row per payment, by the day it was paid, for a period and optionally one
// client, in the same dialects as the invoice export (?format=excel for 1С).
func (s *Server) handlePaymentLedgerCSV(w http.ResponseWriter, r *http.Request) {
	loc := userLoc(r)
	query := appmodel.InvoiceExportQuery{TeamID: teamID(r), Client: strings.TrimSpace(r.URL.Query().Get("export_client")), Zone: loc}
	query.ClientProjects = s.clientCardProjects(r, query.Client)
	valid := true
	if value := r.URL.Query().Get("export_from"); value != "" {
		day, err := time.ParseInLocation("2006-01-02", value, loc)
		query.From, valid = day, valid && err == nil
	}
	if value := r.URL.Query().Get("export_to"); value != "" {
		day, err := time.ParseInLocation("2006-01-02", value, loc)
		query.To, valid = day.AddDate(0, 0, 1), valid && err == nil
	}
	if !valid || (!query.From.IsZero() && !query.To.IsZero() && query.To.Before(query.From)) {
		http.Error(w, i18n.T(resolveLang(r), "export.invalidPeriod"), http.StatusBadRequest)
		return
	}
	rows, err := s.services.Invoicing.Queries.PaymentLedger(r.Context(), query)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	s.audit(r, "invoice.payments_export", "", "")
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="payments.csv"`)
	if err := writePaymentLedgerCSV(w, rows, dialectOf(r)); err != nil {
		s.logInternalError(err)
	}
}

// invoiceShareRevokeResponse says how many client links were closed.
type invoiceShareRevokeResponse struct {
	Revoked int64 `json:"revoked"`
}

func (invoiceShareRevokeResponse) isJSONResponse() {}

// handleInvoiceShareRevoke closes every client link to the invoice now.
func (s *Server) handleInvoiceShareRevoke(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		s.writeJSONStatus(w, http.StatusNotFound, apiErrorResponse{Error: "not found"})
		return
	}
	// ?link= closes one link, sent to the wrong person; without it, all.
	linkID, _ := strconv.ParseInt(r.URL.Query().Get("link"), 10, 64)
	n, err := s.services.Invoicing.Shares.RevokeShareLinks(r.Context(), appmodel.InvoiceShareRevokeRequest{TeamID: teamID(r), InvoiceID: id, CallerID: authenticatedUserID(r), LinkID: linkID})
	if err != nil {
		switch {
		case errors.Is(err, model.ErrNotFound):
			s.writeJSONStatus(w, http.StatusNotFound, apiErrorResponse{Error: "not found"})
		case errors.Is(err, model.ErrForbidden):
			s.writeJSONStatus(w, http.StatusForbidden, apiErrorResponse{Error: "forbidden"})
		default:
			s.writeInternalJSONError(w, err)
		}
		return
	}
	s.audit(r, "invoice.share_revoke", strconv.FormatInt(id, 10), strconv.FormatInt(n, 10))
	s.writeJSON(w, invoiceShareRevokeResponse{Revoked: n})
}

// clientCardProjects lists the projects of the client card with this name,
// so an export for a client follows the card, as the reports do.
func (s *Server) clientCardProjects(r *http.Request, name string) []int64 {
	if name == "" {
		return nil
	}
	cards, err := s.services.Clients.List(r.Context(), appmodel.ClientCatalogQuery{TeamID: teamID(r), IncludeArchived: true})
	if err != nil {
		return nil
	}
	var cardID int64
	for _, c := range cards {
		if strings.EqualFold(strings.TrimSpace(c.Name), name) {
			cardID = c.ID
			break
		}
	}
	if cardID == 0 {
		return nil
	}
	projects, err := s.services.Projects.Queries.List(r.Context(), appmodel.ProjectCatalogQuery{TeamID: teamID(r), IncludeArchived: true})
	if err != nil {
		return nil
	}
	var ids []int64
	for _, p := range projects {
		if p.ClientID == cardID {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

// invoiceShareLinksResponse lists an invoice's client links that still open.
type invoiceShareLinksResponse struct {
	Links []invoiceShareLinkItem `json:"links"`
}

type invoiceShareLinkItem struct {
	ID      int64  `json:"id"`
	Created string `json:"created"`
	Expires string `json:"expires"`
}

func (invoiceShareLinksResponse) isJSONResponse() {}

// handleInvoiceShareList lists the client links of an invoice, so one sent
// to the wrong person can be closed alone.
func (s *Server) handleInvoiceShareList(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		s.writeJSONStatus(w, http.StatusNotFound, apiErrorResponse{Error: "not found"})
		return
	}
	links, err := s.services.Invoicing.Shares.ShareLinks(r.Context(), appmodel.InvoiceShareLookupQuery{TeamID: teamID(r), InvoiceID: id, Now: s.config.Now()})
	if err != nil {
		s.writeInternalJSONError(w, err)
		return
	}
	lang := resolveLang(r)
	out := invoiceShareLinksResponse{Links: []invoiceShareLinkItem{}}
	for _, l := range links {
		out.Links = append(out.Links, invoiceShareLinkItem{ID: l.ID, Created: fmtDay(lang, l.CreatedAt.In(userLoc(r))), Expires: fmtDay(lang, l.ExpiresAt.In(userLoc(r)))})
	}
	s.writeJSON(w, out)
}
