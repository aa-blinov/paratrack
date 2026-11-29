package web

import (
	"encoding/json"
	"io"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/model"
)

// payloadOf returns the React page data the server embedded in a page, so a
// test can read what the screen was given without a browser.
func payloadOf(t *testing.T, e *apiEnv, path string) map[string]any {
	t.Helper()
	resp := e.do("GET", path, nil, nil)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	page := string(body)
	const marker = `<div id="react-page-data" hidden>`
	start := strings.Index(page, marker)
	if start < 0 {
		t.Fatalf("%s has no React payload", path)
	}
	start += len(marker)
	end := strings.Index(page[start:], `</div>`)
	if end < 0 {
		t.Fatalf("%s has a broken React payload", path)
	}
	var payload struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(page[start:start+end]), &payload); err != nil {
		t.Fatalf("decode %s payload: %v", path, err)
	}
	return payload.Data
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

// A client card keeps the day its books close on, and the new invoice offers
// the window that period closed on instead of the calendar month: a studio that
// bills a customer on the 25th should not retype two dates every month.
func TestClientBillingDayReachesTheInvoiceForm(t *testing.T) {
	e := newAPIEnv(t)
	e.register("billing-period@x.test")
	e.chooseSections("studio")

	e.do("POST", "/clients", url.Values{
		"name": {"Ромашка"}, "email": {"buh@romashka.test"},
		"details": {"ИНН 7707083893"}, "currency": {""}, "billing_day": {"25"},
	}, nil).Body.Close()
	var clientID int64
	if err := e.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT id FROM clients WHERE name = 'Ромашка'`).Scan(&clientID); err != nil {
		t.Fatalf("the card was not saved: %v", err)
	}

	created := readBody(t, e.do("POST", "/api/projects", url.Values{"name": {"Сайт"}, "color": {"#2563eb"}}, map[string]string{"Accept": "application/json"}))
	var project struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(created), &project); err != nil {
		t.Fatalf("decode project: %v (%s)", err, created)
	}
	if _, err := e.db.TestSQL().ExecContext(t.Context(),
		`UPDATE projects SET client_id = ? WHERE id = ?`, clientID, project.ID); err != nil {
		t.Fatalf("link the project to the card: %v", err)
	}

	// The directory carries the rule, so the edit form opens on the saved day.
	directory := mustJSON(t, payloadOf(t, e, "/clients"))
	if !strings.Contains(directory, `"BillingDay":25`) {
		t.Fatalf("the client list does not carry the day: %s", directory)
	}

	invoices := payloadOf(t, e, "/invoices")
	start, end := model.LastCompletedBillingPeriod(25, 24, time.Now(), time.Now().Location())
	wantStart, wantEnd := start.Format("2006-01-02"), end.AddDate(0, 0, -1).Format("2006-01-02")
	options, _ := invoices["Projects"].([]any)
	if len(options) == 0 {
		t.Fatalf("the invoice form offered no projects: %s", mustJSON(t, invoices))
	}
	found := false
	for _, raw := range options {
		option, _ := raw.(map[string]any)
		if option["ID"] != float64(project.ID) {
			continue
		}
		found = true
		if option["BillingDay"] != float64(25) || option["PeriodStart"] != wantStart || option["PeriodEnd"] != wantEnd {
			t.Fatalf("the form offers day %v, %v..%v, want 25, %s..%s",
				option["BillingDay"], option["PeriodStart"], option["PeriodEnd"], wantStart, wantEnd)
		}
	}
	if !found {
		t.Fatalf("the project is missing from the form: %s", mustJSON(t, invoices))
	}

	// A link that names the project is the same act as picking it in the list,
	// so the form opens on the client's closed window rather than the month.
	selected := payloadOf(t, e, "/invoices?project="+strconv.FormatInt(project.ID, 10))
	if selected["DefStart"] != wantStart || selected["DefEnd"] != wantEnd {
		t.Fatalf("the preselected project opened on %v..%v, want %s..%s",
			selected["DefStart"], selected["DefEnd"], wantStart, wantEnd)
	}
	// A day of its own in the link still wins.
	own := payloadOf(t, e, "/invoices?project="+strconv.FormatInt(project.ID, 10)+"&from=2020-03-04")
	if own["DefStart"] != "2020-03-04" {
		t.Fatalf("the link's own day was overruled: %v", own["DefStart"])
	}

	// The card's own screen names the rule, and the edit form submits it back.
	detail := mustJSON(t, payloadOf(t, e, "/clients/"+strconv.FormatInt(clientID, 10)))
	if !strings.Contains(detail, `"BillingPeriod":"с 25-го числа по 24-е"`) {
		t.Fatalf("the card does not say when the client's period starts: %s", detail)
	}
	e.do("POST", "/clients/"+strconv.FormatInt(clientID, 10), url.Values{
		"name": {"Ромашка"}, "email": {"buh@romashka.test"},
		"details": {"ИНН 7707083893"}, "currency": {""}, "billing_day": {"1"},
	}, nil).Body.Close()
	var day int
	if err := e.db.TestSQL().QueryRowContext(t.Context(), `SELECT billing_day FROM clients WHERE id = ?`, clientID).Scan(&day); err != nil {
		t.Fatal(err)
	}
	if day != model.DefaultBillingDay {
		t.Fatalf("the form saved day %d, want the calendar month back", day)
	}
}

// A client billed twice a month runs from the 1st to the 15th: the form offers
// the first half that closed, and the card says so in words.
func TestShortBillingPeriodReachesTheInvoiceForm(t *testing.T) {
	e := newAPIEnv(t)
	e.register("billing-short@x.test")
	e.chooseSections("studio")

	e.do("POST", "/clients", url.Values{
		"name": {"Половина"}, "billing_day": {"1"}, "billing_end_day": {"15"},
	}, nil).Body.Close()
	var clientID int64
	if err := e.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT id FROM clients WHERE name = 'Половина'`).Scan(&clientID); err != nil {
		t.Fatalf("the card was not saved: %v", err)
	}
	created := readBody(t, e.do("POST", "/api/projects", url.Values{"name": {"Этап"}, "color": {"#2563eb"}}, map[string]string{"Accept": "application/json"}))
	var project struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(created), &project); err != nil {
		t.Fatalf("decode project: %v (%s)", err, created)
	}
	if _, err := e.db.TestSQL().ExecContext(t.Context(),
		`UPDATE projects SET client_id = ? WHERE id = ?`, clientID, project.ID); err != nil {
		t.Fatalf("link the project to the card: %v", err)
	}

	invoices := payloadOf(t, e, "/invoices")
	start, end := model.LastCompletedBillingPeriod(1, 15, time.Now(), time.Now().Location())
	wantStart, wantEnd := start.Format("2006-01-02"), end.AddDate(0, 0, -1).Format("2006-01-02")
	options, _ := invoices["Projects"].([]any)
	for _, raw := range options {
		option, _ := raw.(map[string]any)
		if option["ID"] != float64(project.ID) {
			continue
		}
		if option["BillingEndDay"] != float64(15) {
			t.Fatalf("the option ends on day %v, want 15", option["BillingEndDay"])
		}
		if option["PeriodStart"] != wantStart || option["PeriodEnd"] != wantEnd {
			t.Fatalf("the form offers %v..%v, want %s..%s",
				option["PeriodStart"], option["PeriodEnd"], wantStart, wantEnd)
		}
		return
	}
	t.Fatalf("the project is missing from the form: %s", mustJSON(t, invoices))
}

// A day no month is guaranteed to have is refused: the schedule would otherwise
// compute a period February does not contain.
func TestClientBillingDayOutOfRangeIsRefused(t *testing.T) {
	e := newAPIEnv(t)
	e.register("billing-refused@x.test")

	resp := e.do("POST", "/clients", url.Values{
		"name": {"Ромашка"}, "billing_day": {"31"},
	}, nil)
	resp.Body.Close()
	if location := resp.Header.Get("Location"); !strings.Contains(location, "clients.billingDayInvalid") {
		t.Fatalf("redirect = %q, want the refusal to name the field", location)
	}
	var count int
	if err := e.db.TestSQL().QueryRowContext(t.Context(), `SELECT COUNT(*) FROM clients WHERE name = 'Ромашка'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("the card was saved with day 31")
	}
}
