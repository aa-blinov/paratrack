package web

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/mail"
)

type captureMail struct {
	mu                sync.Mutex
	to, subject, html string
	files             []mail.Attachment
}

func (c *captureMail) Send(ctx context.Context, to, subject, body string) error {
	return c.Deliver(ctx, mail.Message{To: to, Subject: subject, Text: body})
}
func (c *captureMail) Deliver(_ context.Context, m mail.Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.to, c.subject, c.html, c.files = m.To, m.Subject, m.HTML, m.Files
	return nil
}

func (c *captureMail) snapshot() (string, string, []mail.Attachment) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.to, c.html, append([]mail.Attachment(nil), c.files...)
}

// The freelancer loop: unbilled → immutable invoice snapshot → queued mail →
// sent document with its ledger locked.
func TestFreelancerBillingLoop(t *testing.T) {
	e := newAPIEnv(t)
	e.register("free@x.test")
	htmx := map[string]string{"HX-Request": "true"}
	readBody(t, e.do("POST", "/projects/new", url.Values{"name": {"Ромашка"}, "rate": {"3000"}}, nil))
	readBody(t, e.do("POST", "/api/sessions/backfill", url.Values{"activity": {"вёрстка"}, "start": {"вчера 10:00"}, "end": {"вчера 12:00"}, "project_id": {"1"}}, htmx))

	dash := reactData[dashboardData](t, readBody(t, e.do("GET", "/", nil, nil)))
	if !strings.Contains(dash.UnbilledTotal, "6 000,00") {
		t.Fatalf("dashboard doesn't show 6 000,00 not invoiced: %q", dash.UnbilledTotal)
	}
	day := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	mk := func() *httpResult {
		resp := e.do("POST", "/invoices", url.Values{"confirm_unapproved": {"1"}, "project_id": {"1"}, "client": {"ООО «Ромашка»"},
			"client_email": {"buh@romashka.ru"}, "start": {day}, "end": {day}}, nil)
		defer resp.Body.Close()
		return &httpResult{resp.StatusCode, resp.Header.Get("Location")}
	}
	first := mk()
	if !strings.HasPrefix(first.loc, "/invoices/") || strings.Contains(first.loc, "flash") {
		t.Fatalf("first invoice: %+v", first)
	}
	dash = reactData[dashboardData](t, readBody(t, e.do("GET", "/", nil, nil)))
	if dash.UnbilledTotal != "" {
		t.Errorf("billed time still shown as not invoiced: %q", dash.UnbilledTotal)
	}
	if again := mk(); !strings.Contains(again.loc, "flash=") || strings.HasPrefix(again.loc, "/invoices/2") {
		t.Errorf("the same hours were billed twice: %+v", again)
	}
	if form := readBody(t, e.do("GET", "/invoices?project=1", nil, nil)); !strings.Contains(form, "buh@romashka.ru") ||
		!strings.Contains(form, `"InvoicesReact":true`) || !strings.Contains(form, `id="paratrack-react-root"`) {
		t.Error("invoice form did not bootstrap React or remember the client on the project")
	}
	detail := readBody(t, e.do("GET", first.loc, nil, nil))
	if !strings.Contains(detail, `"InvoiceReact":true`) || !strings.Contains(detail, `"InvoiceDetail":true`) || !strings.Contains(detail, `id="paratrack-react-root"`) {
		t.Fatal("invoice detail did not bootstrap React")
	}

	// Rebuild the draft from the edited ledger before sending it.
	resp := e.do("PATCH", "/api/sessions/1", url.Values{"duration": {"3h"}}, htmx)
	resp.Body.Close()
	resp = e.do("POST", first.loc+"/rebuild", nil, nil)
	resp.Body.Close()
	if page := readBody(t, e.do("GET", first.loc, nil, nil)); !strings.Contains(page, "9 000,00") {
		t.Fatal("draft rebuild didn't pick up the edited hours")
	}

	// Send it (mail is queued durably and captured by a worker).
	cm := &captureMail{}
	e.srv.runtime.Mailer = cm
	stopWorker := e.srv.startMailWorker(context.Background())
	defer stopWorker()
	resp = e.do("POST", first.loc+"/send", url.Values{"to": {"buh@romashka.ru"}}, nil)
	resp.Body.Close()
	deadline := time.Now().Add(5 * time.Second)
	var to, letter string
	var files []mail.Attachment
	var page string
	for time.Now().Before(deadline) {
		to, letter, files = cm.snapshot()
		page = readBody(t, e.do("GET", first.loc, nil, nil))
		if to != "" && reactData[invoiceDetailPage](t, page).Inv.Status == "sent" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	// The invoice, its act and the breakdown by session, in one letter.
	if to != "buh@romashka.ru" || len(files) != 3 || !strings.HasPrefix(string(files[0].Data), "%PDF") ||
		!strings.HasPrefix(files[1].Name, "act-") || !strings.HasPrefix(string(files[1].Data), "%PDF") ||
		!strings.HasSuffix(files[2].Name, "-sessions.csv") || !strings.HasPrefix(string(files[2].Data), "\ufeffДата;Начало;Конец;Исполнитель") {
		names := []string{}
		for _, f := range files {
			names = append(names, f.Name)
		}
		t.Fatalf("mail not sent with the invoice, act and breakdown: to %q files %v", to, names)
	}
	if !strings.Contains(letter, "К оплате") || !strings.Contains(letter, "9\u00a0000,00") && !strings.Contains(letter, "6\u00a0000,00") {
		t.Errorf("HTML letter lacks the amount block")
	}
	if reactData[invoiceDetailPage](t, page).Inv.Status != "sent" {
		t.Error("sending didn't mark the invoice sent")
	}

	// Sent → its hours are locked.
	resp = e.do("PATCH", "/api/sessions/1", url.Values{"duration": {"3h"}}, htmx)
	resp.Body.Close()
	if resp.StatusCode != 409 {
		t.Fatalf("editing a billed session: %d, want 409", resp.StatusCode)
	}
	resp = e.do("DELETE", "/api/sessions/1", nil, htmx)
	resp.Body.Close()
	if resp.StatusCode != 409 {
		t.Fatalf("deleting a billed session: %d, want 409", resp.StatusCode)
	}
	// A sent invoice is immutable and cannot be deleted to unlock its ledger.
	resp = e.do("POST", first.loc+"/delete", nil, nil)
	resp.Body.Close()
	resp = e.do("PATCH", "/api/sessions/1", url.Values{"duration": {"3h"}}, htmx)
	resp.Body.Close()
	if resp.StatusCode != 409 {
		t.Fatalf("sent invoice allowed ledger edit after attempted deletion: %d", resp.StatusCode)
	}
}

type httpResult struct {
	code int
	loc  string
}
