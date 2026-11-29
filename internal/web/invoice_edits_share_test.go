package web

import (
	"bytes"
	"compress/zlib"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

// pdfText returns what a document says, as far as a test needs it: the streams
// of the file, inflated, with the text drawn inside them still in the UTF-16 the
// font writes.
func pdfText(t *testing.T, pdf []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	rest := pdf
	for {
		start := bytes.Index(rest, []byte("stream"))
		if start < 0 {
			break
		}
		body := rest[start+len("stream"):]
		body = bytes.TrimPrefix(body, []byte("\r\n"))
		body = bytes.TrimPrefix(body, []byte("\n"))
		end := bytes.Index(body, []byte("endstream"))
		if end < 0 {
			break
		}
		reader, err := zlib.NewReader(bytes.NewReader(body[:end]))
		if err != nil {
			rest = body[end:]
			continue
		}
		if text, readErr := io.ReadAll(reader); readErr == nil {
			out.Write(text)
		}
		_ = reader.Close()
		rest = body[end:]
	}
	return out.Bytes()
}

// utf16BE is how the PDF writes Cyrillic inside its text operators.
func utf16BE(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 0, len(units)*2)
	for _, unit := range units {
		out = append(out, byte(unit>>8), byte(unit))
	}
	return out
}

// The client's link carries the history behind the hours: the edits of the
// sessions this invoice bills, and nothing of another invoice's, because the
// link is the client's and a client's link is not a window on the workspace.
func TestClientLinkCarriesTheHistoryOfItsOwnHours(t *testing.T) {
	e := newAPIEnv(t)
	e.register("invoice-edits@x.test")
	var teamID, userID int64
	if err := e.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT user_id, team_id FROM memberships WHERE role = 'owner' ORDER BY team_id LIMIT 1`).Scan(&userID, &teamID); err != nil {
		t.Fatalf("find the workspace: %v", err)
	}
	mkInvoice := func(number string) int64 {
		t.Helper()
		var id int64
		if err := e.db.TestSQL().QueryRowContext(t.Context(),
			`INSERT INTO invoices (team_id, number, client_name, period_start, period_end, status, created_at)
			 VALUES (?, ?, 'Client', '2026-10-01T00:00:00Z', '2026-10-08T00:00:00Z', 'sent', '2026-10-08T09:00:00Z') RETURNING id`,
			teamID, number).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	var activityID int64
	if err := e.db.TestSQL().QueryRowContext(t.Context(),
		`INSERT INTO activities (name, team_id, archived, color, created_at, updated_at)
		 VALUES ('Вёрстка', ?, 0, '#7c8499', '2026-10-01T09:00:00Z', '2026-10-01T09:00:00Z') RETURNING id`,
		teamID).Scan(&activityID); err != nil {
		t.Fatal(err)
	}
	mkSession := func(invoiceID int64) int64 {
		t.Helper()
		var id int64
		if err := e.db.TestSQL().QueryRowContext(t.Context(),
			`INSERT INTO sessions (activity_id, team_id, user_id, start_at, end_at, accumulated_seconds, invoice_id, created_at, updated_at)
			 VALUES (?, ?, ?, '2026-10-05T09:00:00.000', '2026-10-05T13:00:00.000', 14400, ?, '2026-10-05T09:00:00Z', '2026-10-05T09:00:00Z') RETURNING id`,
			activityID, teamID, userID, invoiceID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	mkEdit := func(sessionID int64, meta string) {
		t.Helper()
		if _, err := e.db.TestSQL().ExecContext(t.Context(),
			`INSERT INTO audit_log (team_id, user_id, action, target, meta, ip, created_at)
			 VALUES (?, ?, 'session.edit', ?, ?, '127.0.0.1', '2026-10-07T18:00:00.000Z')`,
			teamID, userID, "session:"+strconv.FormatInt(sessionID, 10), meta); err != nil {
			t.Fatal(err)
		}
	}
	invoiceID := mkInvoice("INV-EDITS")
	otherID := mkInvoice("INV-OTHER")
	mkEdit(mkSession(invoiceID), "start_at: 2026-10-05T09:00:00.000 -> 2026-10-05T10:00:00.000")
	mkEdit(mkSession(invoiceID), "accumulated_seconds: 14400 -> 16200")
	mkEdit(mkSession(otherID), "note: другой клиент -> этого не должно быть видно")

	made := e.do("POST", "/api/invoices/"+strconv.FormatInt(invoiceID, 10)+"/share", url.Values{}, map[string]string{"Accept": "application/json"})
	body := readBody(t, made)
	start := strings.Index(body, "/share/invoices/")
	if made.StatusCode != http.StatusOK || start < 0 {
		t.Fatalf("make the link: status %d, body %s", made.StatusCode, body)
	}
	start += len("/share/invoices/")
	token := body[start : start+strings.Index(body[start:], ".pdf")]

	anonymous := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	answer, err := anonymous.Get(e.ts.URL + "/share/invoices/" + token + "/edits.pdf")
	if err != nil {
		t.Fatal(err)
	}
	pdf, _ := io.ReadAll(answer.Body)
	answer.Body.Close()
	if answer.StatusCode != http.StatusOK || !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatalf("the history answered %d as %q", answer.StatusCode, answer.Header.Get("Content-Type"))
	}
	if answer.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("the client's history may be cached: %q", answer.Header.Get("Cache-Control"))
	}
	text := pdfText(t, pdf)
	// The invoice's own edit is in the document, named in words.
	if !bytes.Contains(text, utf16BE("Начало: ")) || !bytes.Contains(text, utf16BE("05.10")) {
		t.Fatalf("the history does not name the change: %q", text)
	}
	// A stored clock and a stored number of seconds reach the client as a day
	// and a time and as a length: the log's own text is not the document.
	if bytes.Contains(text, utf16BE("2026-10-05T")) {
		t.Fatal("the history shows the stored timestamp instead of a day and a time")
	}
	if !bytes.Contains(text, utf16BE("Длительность: ")) || bytes.Contains(text, utf16BE("14400")) {
		t.Fatalf("the history shows the stored seconds instead of a length: %q", text)
	}
	// Nothing from the other invoice's session shows through.
	if bytes.Contains(text, utf16BE("другой клиент")) {
		t.Fatal("the client's link shows another invoice's edit")
	}
	if !bytes.Contains(text, utf16BE("INV-EDITS")) || bytes.Contains(text, utf16BE("INV-OTHER")) {
		t.Fatal("the document names an invoice that is not the one in the link")
	}

	wrong, err := anonymous.Get(e.ts.URL + "/share/invoices/not-a-token/edits.pdf")
	if err != nil {
		t.Fatal(err)
	}
	wrong.Body.Close()
	if wrong.StatusCode != http.StatusNotFound {
		t.Fatalf("a wrong token answered %d, want 404", wrong.StatusCode)
	}
}
