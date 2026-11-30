package web

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
)

// reconcileView is the reconciliation card on the invoices page (FIN-04): one row per
// client for the window the manager asked for, with the time in each column.
type reconcileView struct {
	From  string
	To    string
	Rows  []reconcileRow
	Note  string
	Notes []string
}

type reconcileRow struct {
	Client         string
	Worked         string
	Billed         string
	NotBilled      string
	Difference     string
	WorkedMoney    string
	BilledMoney    string
	NotBilledMoney string
	Mismatched     bool
}

// reconcileOf answers the reconciliation for the window in the query, both days included
// in the viewer's zone. Without a window the card asks for one.
func (s *Server) reconcileOf(r *http.Request, now time.Time) (*reconcileView, error) {
	loc := userLoc(r)
	from, errFrom := time.ParseInLocation("2006-01-02", r.URL.Query().Get("reconcile_from"), loc)
	to, errTo := time.ParseInLocation("2006-01-02", r.URL.Query().Get("reconcile_to"), loc)
	if errFrom != nil || errTo != nil {
		return nil, nil
	}
	view := &reconcileView{From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), Rows: []reconcileRow{}}
	if to.Before(from) {
		view.Note = i18n.T(resolveLang(r), "fin.reconcileBadPeriod")
		return view, nil
	}
	rows, err := s.services.Invoicing.Queries.Reconcile(r.Context(), appmodel.ReconcileQuery{
		TeamID: teamID(r), From: from, Until: to.AddDate(0, 0, 1), Now: now,
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		worked, billed, notBilled := map[string]int{}, map[string]int{}, map[string]int{}
		for _, amount := range row.Amounts {
			worked[amount.Currency] += amount.WorkedCents
			billed[amount.Currency] += amount.BilledCents
			notBilled[amount.Currency] += amount.NotBilledCents
		}
		rowView := reconcileRow{
			Client:     row.ClientName,
			Worked:     fmtDur(r, row.WorkedSeconds),
			Billed:     fmtDur(r, row.BilledSeconds),
			NotBilled:  fmtDur(r, row.NotBilledSeconds),
			Difference: fmtDurSigned(r, row.DiffSeconds),
			Mismatched: row.DiffSeconds != 0,
		}
		if len(row.Amounts) > 0 {
			rowView.WorkedMoney = moneyByCurrency(resolveLang(r), worked)
			rowView.BilledMoney = moneyByCurrency(resolveLang(r), billed)
			rowView.NotBilledMoney = moneyByCurrency(resolveLang(r), notBilled)
		}
		view.Rows = append(view.Rows, rowView)
		if len(row.PartialInvoices) > 0 {
			labels := make([]string, 0, len(row.PartialInvoices))
			for _, invoice := range row.PartialInvoices {
				period := periodSpan(resolveLang(r), fmtDay(resolveLang(r), invoice.Start.In(userLoc(r))), fmtDay(resolveLang(r), invoice.End.In(userLoc(r)).AddDate(0, 0, -1)))
				labels = append(labels, fmt.Sprintf("%s (%s, %s, %s)", invoice.Number, invoice.ClientName, period, moneyL(resolveLang(r), invoice.AmountCents, invoice.Currency)))
			}
			view.Notes = append(view.Notes, fmt.Sprintf(i18n.T(resolveLang(r), "fin.reconcilePartial"), strings.Join(labels, "; ")))
		}
	}
	return view, nil
}
