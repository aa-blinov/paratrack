package web

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/go-pdf/fpdf"

	"github.com/aa-blinov/paratrack/internal/i18n"
)

// Inter, the UI face, embedded as TTF: the PDF core fonts are cp1252 and
// turned Cyrillic into dots. Licence: pdffonts/Inter-LICENSE.txt (OFL).
var (
	//go:embed pdffonts/Inter-Regular.ttf
	interRegular []byte
	//go:embed pdffonts/Inter-SemiBold.ttf
	interSemiBold []byte
)

// renderInvoicePDF builds a one-page A4 invoice in the reader's language.
// Layout is plain: title and number, seller and client, dates, the lines
// table, total, notes. It prints cleanly anywhere.
// editRowVM is one line of the history behind an invoice's hours: when it was
// changed, the day it belongs to, the work, and who changed it to what.
type editRowVM struct {
	When, Day, Work, Actor, Change string
}

// renderInvoiceEditsPDF draws that history as a document the client can keep.
// It carries the invoice's own number and period and nothing else: the link is
// the client's, and a client's link must not open a window on the workspace.
func renderInvoiceEditsPDF(inv invoiceVM, rows []editRowVM, teamName string, lang i18n.Lang) ([]byte, error) {
	T := func(k string) string { return i18n.T(lang, k) }
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8FontFromBytes("Inter", "", interRegular)
	pdf.AddUTF8FontFromBytes("Inter", "B", interSemiBold)
	pdf.SetAutoPageBreak(true, 18)
	pdf.SetMargins(15, 15, 15)
	pdf.AddPage()
	grey := func() { pdf.SetTextColor(105, 105, 110) }
	ink := func() { pdf.SetTextColor(20, 20, 24) }
	ink()
	pdf.SetFont("Inter", "B", 15)
	pdf.CellFormat(0, 9, T("edits.title"), "", 1, "L", false, 0, "")
	pdf.SetFont("Inter", "", 9)
	grey()
	pdf.CellFormat(0, 5, T("inv.invoice")+" "+inv.Number+" · "+inv.PeriodLabel, "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 5, T("pdf.from")+": "+teamName+" · "+T("pdf.billedTo")+": "+inv.ClientName, "", 1, "L", false, 0, "")
	pdf.Ln(3)
	ink()
	if len(rows) == 0 {
		pdf.SetFont("Inter", "", 10)
		pdf.MultiCell(0, 5, T("edits.empty"), "", "L", false)
		_, _ = pdf, rows
		var buf bytes.Buffer
		if err := pdf.Output(&buf); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	cols := []struct {
		width float64
		align string
		name  string
	}{
		{22, "L", T("edits.when")},
		{18, "L", T("csv.date")},
		{38, "L", T("csv.activity")},
		{92, "L", T("edits.change")},
	}
	if rows[0].Actor != "" {
		cols = append(cols[:3:3], append([]struct {
			width float64
			align string
			name  string
		}{{30, "L", T("csv.person")}}, cols[3:]...)...)
		cols[3].width, cols[4].width = 30, 92
	}
	header := func() {
		pdf.SetFont("Inter", "B", 8)
		grey()
		for _, col := range cols {
			pdf.CellFormat(col.width, 6, col.name, "B", 0, col.align, false, 0, "")
		}
		pdf.Ln(-1)
		pdf.SetFont("Inter", "", 8)
		ink()
	}
	header()
	_, pageH := pdf.GetPageSize()
	for _, row := range rows {
		if pdf.GetY()+6 > pageH-24 {
			pdf.AddPage()
			header()
		}
		values := []string{row.When, row.Day, row.Work, row.Change}
		if row.Actor != "" {
			values = []string{row.When, row.Day, row.Work, row.Actor, row.Change}
		}
		for j, col := range cols {
			text := values[j]
			for pdf.GetStringWidth(text) > col.width-2 && len([]rune(text)) > 4 {
				text = truncateRunes(text, len([]rune(text))-2) + "…"
				text = strings.TrimSuffix(text, "……")
			}
			pdf.CellFormat(col.width, 5, text, "B", 0, col.align, false, 0, "")
		}
		pdf.Ln(-1)
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// actSession is one row of the act's breakdown: the work behind the hours, as
// the client's accountant has to see it to post the document. A PDF is the
// only file an ЭДО operator takes, and the sessions CSV beside it is the wrong
// shape for the case: the act has to carry its own proof.
type actSession struct {
	Day, Person, Project, Activity, Hours string
}

// drawActBreakdown writes the sessions under the statement: day, person when
// the invoice names them, project, work and hours. It breaks pages by itself
// and repeats the column headers, because a month of tracked time is longer
// than one page and a table without headers on page two is unreadable.
func drawActBreakdown(pdf *fpdf.Fpdf, inv invoiceVM, T func(string) string) {
	if len(inv.Sessions) == 0 {
		return
	}
	pdf.Ln(6)
	pdf.SetFont("Inter", "B", 10)
	ink := func() { pdf.SetTextColor(20, 20, 24) }
	grey := func() { pdf.SetTextColor(105, 105, 110) }
	ink()
	pdf.CellFormat(0, 6, T("act.breakdown"), "", 1, "L", false, 0, "")
	cols := []struct {
		width float64
		align string
		name  string
	}{
		{22, "L", T("csv.date")},
		{38, "L", T("csv.person")},
		{38, "L", T("csv.project")},
		{60, "L", T("csv.activity")},
		{22, "R", T("csv.hours")},
	}
	if !inv.SessionsWithPeople {
		cols = append(cols[:1:1], cols[2:]...)
		cols[2].width = 60
		cols[3].width = 76
	}
	header := func() {
		pdf.SetFont("Inter", "B", 8)
		grey()
		for _, col := range cols {
			pdf.CellFormat(col.width, 6, col.name, "B", 0, col.align, false, 0, "")
		}
		pdf.Ln(-1)
		pdf.SetFont("Inter", "", 8)
		ink()
	}
	header()
	_, pageH := pdf.GetPageSize()
	for i, row := range inv.Sessions {
		if pdf.GetY()+6 > pageH-26 {
			pdf.AddPage()
			header()
		}
		values := []string{row.Day, row.Person, row.Project, row.Activity, row.Hours}
		if !inv.SessionsWithPeople {
			values = []string{row.Day, row.Project, row.Activity, row.Hours}
		}
		for j, col := range cols {
			text := values[j]
			for pdf.GetStringWidth(text) > col.width-2 && len([]rune(text)) > 4 {
				text = truncateRunes(text, len([]rune(text))-2) + "…"
				text = strings.TrimSuffix(text, "……")
			}
			pdf.CellFormat(col.width, 5, text, "B", 0, col.align, false, 0, "")
		}
		pdf.Ln(-1)
		if i == len(inv.Sessions)-1 {
			pdf.Ln(1)
		}
	}
	pdf.Ln(2)
}

func renderInvoicePDF(inv invoiceVM, teamName string, lang i18n.Lang) ([]byte, error) {
	return renderDocPDF(inv, teamName, lang, false)
}

// renderDocPDF draws the invoice, or with act=true the certificate of
// completion for the same lines (statement + signature lines).
func renderDocPDF(inv invoiceVM, teamName string, lang i18n.Lang, act bool) ([]byte, error) {
	T := func(k string) string { return i18n.T(lang, k) }
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8FontFromBytes("Inter", "", interRegular)
	pdf.AddUTF8FontFromBytes("Inter", "B", interSemiBold)
	pdf.SetAutoPageBreak(true, 18)
	pdf.SetMargins(15, 15, 15)
	pdf.AddPage()
	grey := func() { pdf.SetTextColor(105, 105, 110) }
	ink := func() { pdf.SetTextColor(20, 20, 24) }
	ink()
	if img, typ := logoBytes(string(inv.Logo)); img != nil {
		opt := fpdf.ImageOptions{ImageType: typ, ReadDpi: false}
		pdf.RegisterImageOptionsReader("logo", opt, bytes.NewReader(img))
		if pdf.Ok() {
			pdf.ImageOptions("logo", 15, 15, 0, 12, false, opt, 0, "")
			pdf.SetY(15 + 12 + 4)
		} else {
			pdf.ClearError() // a broken logo mustn't cost the invoice
		}
	}

	// Title + number, date on the right.
	pdf.SetFont("Inter", "B", 18)
	title := T("inv.invoice") + " " + inv.Number
	if act {
		title = T("act.heading") + " " + inv.Number
	}
	pdf.CellFormat(130, 9, title, "", 0, "L", false, 0, "")
	pdf.SetFont("Inter", "", 9)
	grey()
	pdf.CellFormat(0, 9, T("pdf.issued")+" "+inv.IssuedLabel, "", 1, "R", false, 0, "")
	if inv.Status == "void" {
		pdf.SetFont("Inter", "B", 12)
		pdf.SetTextColor(185, 28, 28)
		pdf.CellFormat(0, 7, T("pdf.void")+voidReasonSuffix(inv.VoidReason), "", 1, "L", false, 0, "")
		grey()
	}
	pdf.Ln(4)

	// Seller | client, then the period.
	y := pdf.GetY()
	party := func(x float64, label, name, details string) {
		pdf.SetXY(x, y)
		pdf.SetFont("Inter", "", 8)
		grey()
		pdf.CellFormat(85, 5, strings.ToUpper(label), "", 2, "L", false, 0, "")
		pdf.SetFont("Inter", "B", 11)
		ink()
		pdf.MultiCell(85, 6, name, "", "L", false)
		if details != "" {
			pdf.SetX(x)
			pdf.SetFont("Inter", "", 8.5)
			pdf.MultiCell(85, 4.2, details, "", "L", false)
		}
	}
	party(15, T("pdf.from"), teamName, inv.SellerDetails)
	yLeft := pdf.GetY()
	party(110, T("pdf.billedTo"), inv.ClientName, inv.ClientDetails)
	pdf.SetY(max(yLeft, pdf.GetY()) + 2)
	pdf.SetFont("Inter", "", 9)
	grey()
	pdf.CellFormat(0, 5, T("inv.period")+": "+inv.PeriodLabel, "", 1, "L", false, 0, "")
	// The agreement the document stands on: a client's lawyer and their
	// procurement both look for it, and a document without it comes back.
	// The act names it once, in the sentence under the work (act.grounds),
	// so the header does not repeat it there.
	if inv.Contract != "" && !act {
		pdf.CellFormat(0, 5, T("pdf.contract")+": "+inv.Contract, "", 1, "L", false, 0, "")
	}
	if inv.DueLabel != "" {
		pdf.CellFormat(0, 5, T("inv.due")+": "+inv.DueLabel, "", 1, "L", false, 0, "")
	}
	ink()
	pdf.Ln(5)

	// Lines. Hairline rules, figures right-aligned.
	cols := []float64{95, 25, 30, 30}
	pdf.SetDrawColor(200, 200, 205)
	pdf.SetFont("Inter", "B", 9)
	for i, h := range []string{T("pdf.work"), T("inv.hours"), T("inv.rate"), T("inv.amount")} {
		align := "R"
		if i == 0 {
			align = "L"
		}
		pdf.CellFormat(cols[i], 8, h, "B", 0, align, false, 0, "")
	}
	pdf.Ln(-1)
	pdf.SetFont("Inter", "", 9)
	for _, l := range inv.Lines {
		label := l.Label
		for pdf.GetStringWidth(label) > cols[0]-3 && len([]rune(label)) > 4 {
			label = truncateRunes(label, len([]rune(label))-2) + "…"
			label = strings.TrimSuffix(label, "……") // keep one ellipsis while shrinking
		}
		pdf.CellFormat(cols[0], 7, label, "B", 0, "L", false, 0, "")
		pdf.CellFormat(cols[1], 7, l.Hours, "B", 0, "R", false, 0, "")
		pdf.CellFormat(cols[2], 7, l.Rate, "B", 0, "R", false, 0, "")
		pdf.CellFormat(cols[3], 7, l.Amount, "B", 0, "R", false, 0, "")
		pdf.Ln(-1)
	}
	pdf.SetFont("Inter", "B", 10)
	pdf.CellFormat(cols[0], 9, T("pdf.total"), "", 0, "L", false, 0, "")
	pdf.CellFormat(cols[1], 9, inv.Hours, "", 0, "R", false, 0, "")
	pdf.CellFormat(cols[2], 9, "", "", 0, "R", false, 0, "")
	pdf.CellFormat(cols[3], 9, inv.Total, "", 1, "R", false, 0, "")
	if inv.VATIncluded != "" {
		pdf.SetFont("Inter", "", 9)
		pdf.CellFormat(0, 6, inv.VATIncluded, "", 1, "R", false, 0, "")
	}
	if inv.VATNote != "" {
		pdf.SetFont("Inter", "", 9)
		pdf.CellFormat(0, 6, inv.VATNote, "", 1, "L", false, 0, "")
	}
	if inv.Receipt != "" {
		pdf.SetFont("Inter", "", 9)
		pdf.MultiCell(0, 5, T("inv.receipt")+": "+inv.Receipt, "", "L", false)
	}
	// What this document took from the client's prepaid package, stated on the
	// document: the screen said «списано 8 ч, осталось 32 ч» and the PDF said
	// nothing, so the buyer asked where their prepaid hours went.
	if inv.PackageDrawnLabel != "" && !act {
		pdf.SetFont("Inter", "", 9)
		label := T("inv.packageDrawn")
		label = strings.Replace(label, "%s", inv.PackageDrawnLabel, 1)
		label = strings.Replace(label, "%s", inv.PackageLeftLabel, 1)
		pdf.MultiCell(0, 5, label, "", "L", false)
	}
	if act {
		pdf.Ln(6)
		pdf.SetFont("Inter", "", 9)
		pdf.MultiCell(0, 5, T("act.statement"), "", "L", false)
		if inv.Contract != "" {
			pdf.MultiCell(0, 5, T("act.grounds")+": "+inv.Contract, "", "L", false)
		}
		drawActBreakdown(pdf, inv, T)
		// Two parties, two signatures, two stamps: a certificate of completion
		// is signed by both, and an act without the lines is a draft nobody can
		// sign. The names sit above the rules, the captions under them.
		yy := pdf.GetY() + 12
		pdf.SetDrawColor(120, 120, 126)
		for i, side := range []struct{ role, name string }{
			{T("act.executor"), teamName},
			{T("act.customer"), inv.ClientName},
		} {
			x := 15.0 + float64(i)*95
			pdf.SetFont("Inter", "", 8)
			ink()
			pdf.SetXY(x, yy-7)
			pdf.CellFormat(80, 4, side.role+": "+side.name, "", 0, "L", false, 0, "")
			pdf.Line(x, yy, x+80, yy)
			grey()
			pdf.SetXY(x, yy+1.5)
			pdf.CellFormat(80, 4, T("act.signature"), "", 0, "R", false, 0, "")
			pdf.SetXY(x, yy+6)
			pdf.CellFormat(80, 4, T("act.stamp"), "", 0, "L", false, 0, "")
			ink()
		}
		pdf.SetY(yy + 12)
	}

	if inv.Notes != "" {
		pdf.Ln(6)
		pdf.SetFont("Inter", "", 9)
		pdf.MultiCell(0, 5, inv.Notes, "", "L", false)
	}
	// The bank-app payment code, beside the totals' block it pays.
	if !act {
		if png := paymentQRPNG(inv, teamName); png != nil {
			opt := fpdf.ImageOptions{ImageType: "PNG", ReadDpi: false}
			pdf.RegisterImageOptionsReader("payqr", opt, bytes.NewReader(png))
			if pdf.Ok() {
				pdf.Ln(4)
				// An image does not break the page by itself: start a new
				// one when the code would run past the bottom margin.
				if _, pageH := pdf.GetPageSize(); pdf.GetY()+36 > pageH-18 {
					pdf.AddPage()
				}
				y := pdf.GetY()
				pdf.ImageOptions("payqr", 15, y, 32, 32, false, opt, 0, "")
				pdf.SetXY(50, y+10)
				pdf.SetFont("Inter", "", 9)
				pdf.MultiCell(0, 5, T("inv.payQR"), "", "L", false)
				pdf.SetY(y + 34)
			} else {
				pdf.ClearError()
			}
		}
	}
	if inv.PaymentURL != "" && !act {
		pdf.Ln(3)
		pdf.SetFont("Inter", "", 9)
		pdf.MultiCell(0, 5, T("inv.payOnline")+": "+inv.PaymentURL, "", "L", false)
	}
	pdf.Ln(6)
	pdf.SetFont("Inter", "", 8)
	grey()
	pdf.MultiCell(0, 4, T("inv.footNote"), "", "L", false)

	var buf strings.Builder
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return []byte(buf.String()), nil
}

// truncateRunes cuts a string to n runes (for PDF cells).
func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// invoicePDFName is the download filename.
func invoicePDFName(inv invoiceVM) string {
	return fmt.Sprintf("%s.pdf", strings.ReplaceAll(inv.Number, " ", "-"))
}

// logoBytes decodes the stored data: URL into image bytes and fpdf's type.
func logoBytes(v string) ([]byte, string) {
	for prefix, typ := range map[string]string{"data:image/png;base64,": "PNG", "data:image/jpeg;base64,": "JPG"} {
		if rest, ok := strings.CutPrefix(v, prefix); ok {
			b, err := base64.StdEncoding.DecodeString(rest)
			if err != nil {
				return nil, ""
			}
			return b, typ
		}
	}
	return nil, ""
}

// voidReasonSuffix appends the reason to the void mark when there is one.
func voidReasonSuffix(reason string) string {
	if reason == "" {
		return ""
	}
	return ": " + reason
}
