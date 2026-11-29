package web

import (
	"net/http"

	"github.com/aa-blinov/paratrack/internal/i18n"
)

// accountingPage is the envelope of the accountant's desk.
type accountingPage struct {
	pageData
	AccountingReact bool
	Rows            []accountingRow
	// None is true for a person who keeps books nowhere: the page then says
	// what it is for instead of showing an empty table.
	None bool
}

func (p *accountingPage) setCSRF(token string) { p.CSRFToken = token }
func (p *accountingPage) setLang(lang string)  { p.Lang = lang }

// accountingRow is one served workspace as the desk lists it.
type accountingRow struct {
	TeamID       int64
	Name         string
	Role         string
	UnpaidLabel  string
	OverdueLabel string
	UnpaidCount  int
	OverdueCount int
	// Clean marks a workspace with nothing owed: the desk's whole point is to
	// say which studios need a letter today.
	Clean bool
}

// handleAccountingDesk — GET /accounting: every workspace this user keeps books
// in, with what is owed there. One screen instead of nine logins.
func (s *Server) handleAccountingDesk(w http.ResponseWriter, r *http.Request) {
	user, ok := UserFrom(r.Context())
	if !ok {
		pageRedirect(w, r)
		return
	}
	lang := resolveLang(r)
	desk, err := s.services.Invoicing.Queries.AccountantDesk(r.Context(), user.ID, userNow(r).Format("2006-01-02"))
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	data := accountingPage{
		pageData:        pageData{Title: string(i18n.T(lang, "acct.title")), Active: "accounting", Lang: string(lang), ReactApp: true},
		AccountingReact: true,
		Rows:            make([]accountingRow, 0, len(desk)),
		None:            len(desk) == 0,
	}
	for _, row := range desk {
		data.Rows = append(data.Rows, accountingRow{
			TeamID: row.TeamID, Name: row.Name,
			UnpaidLabel:  moneyL(lang, row.UnpaidCents, row.Currency),
			OverdueLabel: moneyL(lang, row.OverdueCents, row.Currency),
			UnpaidCount:  row.Unpaid, OverdueCount: row.Overdue,
			Clean: row.Unpaid == 0,
		})
	}
	s.renderPageForRequest(w, r, data.Title, "accounting", &data)
}
