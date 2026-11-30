package web

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/documentformat"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
)

// handleInvoiceExchange builds a deterministic package from the issued
// document, never from live client or project data. The download acknowledgement
// is an explicit gate: the package is prepared for import, not proof that 1C or
// an EDO operator has accepted it.
func (s *Server) handleInvoiceExchange(w http.ResponseWriter, r *http.Request) {
	inv, vm, _, err := s.loadInvoiceVM(r, false)
	if err != nil {
		s.invoiceLoadError(w, r, err)
		return
	}
	if inv.Status != "sent" && inv.Status != "paid" {
		http.Error(w, i18n.T(resolveLang(r), "exchange.onlyIssued"), http.StatusConflict)
		return
	}
	if r.URL.Query().Get("accept_gates") != "1" {
		http.Error(w, i18n.T(resolveLang(r), "exchange.gateRequired"), http.StatusBadRequest)
		return
	}
	profile := documentformat.Profile(r.URL.Query().Get("profile"))
	if profile == "" {
		profile = documentformat.ProfileAll
	}
	lang := resolveLang(r)
	loc := userLoc(r)
	issued, err := time.ParseInLocation("2006-01-02", inv.IssuedOn, loc)
	if err != nil {
		http.Error(w, i18n.T(lang, "exchange.dateMissing"), http.StatusConflict)
		return
	}
	seller := model.ParseRequisites(vm.SellerDetails)
	buyer := model.ParseRequisites(vm.ClientDetails)
	sellerName := seller.Org
	if sellerName == "" {
		sellerName = vm.Seller
	}
	buyerName := buyer.Org
	if buyerName == "" {
		buyerName = vm.ClientName
	}
	if seller.INN == "" || buyer.INN == "" {
		http.Error(w, i18n.T(lang, "exchange.innMissing"), http.StatusUnprocessableEntity)
		return
	}
	doc := documentformat.Document{
		Number: inv.Number, Date: issued, Status: inv.Status, Currency: inv.Currency,
		Seller:   documentformat.Party{Name: sellerName, INN: seller.INN, KPP: seller.KPP, Address: vm.SellerDetails, RawDetails: vm.SellerDetails},
		Buyer:    documentformat.Party{Name: buyerName, INN: buyer.INN, KPP: buyer.KPP, Address: vm.ClientDetails, RawDetails: vm.ClientDetails},
		Contract: vm.Contract, VATRateBasisPoints: int64(inv.VATRate) * 100,
	}
	if doc.Contract == "" {
		doc.Contract = "Не указан"
	}
	for _, line := range vm.Lines {
		quantity := "1"
		if line.Seconds > 0 {
			quantity = exchangeQuantityHours(line.Seconds)
		}
		doc.Lines = append(doc.Lines, documentformat.Line{Label: line.Label, Quantity: quantity, AmountCents: int64(line.AmountCents)})
	}
	rows, err := s.services.Invoicing.Queries.Sessions(r.Context(), appmodel.InvoiceLookupQuery{TeamID: teamID(r), InvoiceID: inv.ID})
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	for _, row := range rows {
		doc.Sessions = append(doc.Sessions, documentformat.Session{
			Start: row.Start, End: row.End, Seconds: int64(row.Seconds),
			Person: row.Person, Project: row.Project, Activity: row.Activity,
		})
	}
	vm.Sessions, vm.SessionsWithPeople = s.actSessions(r, inv.ID, lang)
	invoicePDF, err := renderInvoicePDF(vm, vm.Seller, lang)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	actPDF, err := renderDocPDF(vm, vm.Seller, lang, true)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	archive, err := documentformat.Build(doc, documentformat.Options{
		Profile: profile, InvoicePDF: invoicePDF, ActPDF: actPDF,
		ImportGates: documentformat.ImportGates{OneC: true, EDO: true},
	})
	if err != nil {
		s.writeExchangeError(w, r, err)
		return
	}
	if err := documentformat.Verify(archive); err != nil {
		s.writeInternalError(w, err)
		return
	}
	sum := sha256.Sum256(archive)
	s.audit(r, "invoice.exchange_export", inv.Number, fmt.Sprintf("profile=%s sha256=%s", profile, hex.EncodeToString(sum[:])))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(inv.Number, " ", "-")+`-exchange.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Content-SHA256", hex.EncodeToString(sum[:]))
	_, _ = w.Write(archive)
}

func (s *Server) writeExchangeError(w http.ResponseWriter, r *http.Request, err error) {
	var field *documentformat.FieldError
	if errors.As(err, &field) {
		http.Error(w, fmt.Sprintf(i18n.T(resolveLang(r), "exchange.invalidField"), field.Field, field.Rule), http.StatusUnprocessableEntity)
		return
	}
	if errors.Is(err, documentformat.ErrInvalidProfile) {
		http.Error(w, i18n.T(resolveLang(r), "exchange.badProfile"), http.StatusBadRequest)
		return
	}
	if errors.Is(err, documentformat.ErrSchema) {
		http.Error(w, i18n.T(resolveLang(r), "exchange.schemaFailed"), http.StatusUnprocessableEntity)
		return
	}
	s.writeInternalError(w, err)
}

func exchangeQuantityHours(seconds int) string {
	milli := (int64(seconds)*1000 + 1800) / 3600
	whole := milli / 1000
	fraction := milli % 1000
	if fraction == 0 {
		return strconv.FormatInt(whole, 10)
	}
	return fmt.Sprintf("%d.%03d", whole, fraction)
}
