package web

import (
	"bytes"
	"testing"

	"github.com/aa-blinov/paratrack/internal/i18n"
)

// The act carries the work behind the hours: a month of tracked time is longer
// than a page, and the table has to break pages by itself. The invoice for the
// same lines stays as it was — its breakdown is the sessions CSV beside it.
func TestTheActCarriesTheBreakdownAcrossPages(t *testing.T) {
	pages := func(inv invoiceVM, act bool) int {
		t.Helper()
		pdf, err := renderDocPDF(inv, "Студия", i18n.Lang("ru"), act)
		if err != nil {
			t.Fatal(err)
		}
		return bytes.Count(pdf, []byte("/Type /Page\n"))
	}
	inv := invoiceVM{Number: "INV-2026-010", Status: "sent", Currency: "RUB", TotalCents: 100000, Total: "1 000,00 ₽", ClientName: "Клиент",
		Lines: []invoiceLineVM{{Label: "Вёрстка", Hours: "1,00", Rate: "1 000,00 ₽", Amount: "1 000,00 ₽"}}}

	without := pages(inv, true)
	if without != 1 {
		t.Fatalf("an act with no sessions is %d pages, want one", without)
	}
	for i := 0; i < 60; i++ {
		inv.Sessions = append(inv.Sessions, actSession{Day: "05.11", Person: "Мария", Project: "Сайт", Activity: "Вёрстка", Hours: "1,50"})
	}
	inv.SessionsWithPeople = true
	if got := pages(inv, true); got < 2 {
		t.Fatalf("60 sessions made %d pages, want more than one", got)
	}
	if got := pages(inv, false); got != without {
		t.Fatalf("the invoice grew to %d pages from the act's sessions", got)
	}
	// The names left out: no person column, and the table still renders.
	inv.SessionsWithPeople = false
	for i := range inv.Sessions {
		inv.Sessions[i].Person = ""
	}
	if got := pages(inv, true); got < 2 {
		t.Fatalf("a nameless breakdown made %d pages, want more than one", got)
	}
}
