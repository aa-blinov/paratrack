package web

import (
	"encoding/json"
	"net/url"
	"strconv"
	"testing"

	"github.com/aa-blinov/paratrack/internal/i18n"
)

// The draft form's preview is the same read as the document it creates: no
// write happens while typing, and the amount shown before submit is the amount
// the new invoice carries.
func TestInvoicePreviewMatchesTheCreatedDraft(t *testing.T) {
	e := newAPIEnv(t)
	e.register("invoice-preview@x.test")
	readBody(t, e.do("POST", "/api/team/calendar", url.Values{"timezone": {"UTC"}, "week_start": {"mon"}}, nil))
	readBody(t, e.do("POST", "/projects/new", url.Values{"name": {"Preview work"}}, nil))
	readBody(t, e.do("POST", "/projects/preview-work/rate", url.Values{"slug": {"preview-work"}, "rate": {"3000"}, "billable": {"1"}}, nil))
	readBody(t, e.do("POST", "/api/sessions/backfill", url.Values{
		"activity": {"Разработка"}, "start": {"2020-03-04T10:00"}, "end": {"2020-03-04T12:00"}, "note": {"preview"},
	}, nil))

	var projectID, activityID int64
	if err := e.db.TestSQL().QueryRowContext(t.Context(), `SELECT id FROM projects WHERE slug = 'preview-work'`).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	if err := e.db.TestSQL().QueryRowContext(t.Context(), `SELECT activity_id FROM sessions WHERE note = 'preview'`).Scan(&activityID); err != nil {
		t.Fatal(err)
	}
	readBody(t, e.do("POST", "/api/activities/"+strconv.FormatInt(activityID, 10)+"/project", url.Values{"project_id": {strconv.FormatInt(projectID, 10)}}, nil))
	readBody(t, e.do("POST", "/api/timesheet/approve", url.Values{"start": {"2020-03-02"}, "end": {"2020-03-08"}}, nil))

	preview := invoicePreviewResponse{}
	body := readBody(t, e.do("GET", "/invoices/preview?start=2020-03-02&end=2020-03-08&project_id="+strconv.FormatInt(projectID, 10), nil, nil))
	if err := json.Unmarshal([]byte(body), &preview); err != nil {
		t.Fatalf("decode preview: %v\n%s", err, body)
	}
	if preview.Lines != 1 || preview.Hours != "2,00" || preview.Amount != moneyL(i18n.Ru, 600000, "RUB") {
		t.Fatalf("preview = %+v, want one 2 h line at 600000 cents", preview)
	}

	readBody(t, e.do("POST", "/invoices", url.Values{
		"client": {"Preview client"}, "start": {"2020-03-02"}, "end": {"2020-03-08"}, "project_id": {strconv.FormatInt(projectID, 10)},
	}, nil))
	var cents int
	if err := e.db.TestSQL().QueryRowContext(t.Context(), `SELECT COALESCE(SUM(amount_cents), 0) FROM invoice_lines`).Scan(&cents); err != nil {
		t.Fatal(err)
	}
	if cents != 600000 {
		t.Fatalf("created draft = %d cents, preview said %s", cents, preview.Amount)
	}
}
