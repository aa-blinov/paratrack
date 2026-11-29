package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/aa-blinov/paratrack/internal/db"
	"github.com/aa-blinov/paratrack/internal/testutil"
)

// --- helper ---------------------------------------------------------
//
// newProjectTestServer wires up a Server on an httptest listener with
// the real mux, seeds a user + auth_session + team + membership, and
// returns everything the caller needs to drive authenticated
// /api/projects requests.

type projectTestEnv struct {
	srv    *Server
	db     *db.DB
	ts     *httptest.Server
	t      *testing.T
	cookie string
	teamID int64
}

func newProjectTestEnv(t *testing.T) *projectTestEnv {
	t.Helper()
	d, err := testutil.OpenTest(t)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })

	srv, err := newServerForTest(d, "127.0.0.1:0")
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv.routes())
	t.Cleanup(ts.Close)

	ctx := context.Background()

	var uid int64
	err = d.TestSQL().QueryRowContext(ctx,
		`INSERT INTO users (email, password_hash, name) VALUES (?, ?, ?) RETURNING id`,
		"projects@test.local", "x", "Projects Tester").Scan(&uid)
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}

	const tok = "test-token-projects"
	if _, err := d.TestSQL().ExecContext(ctx,
		`INSERT INTO auth_sessions (token, user_id, expires_at) VALUES (?, ?, ?)`,
		tok, uid, "2099-01-01T00:00:00Z"); err != nil {
		t.Fatalf("seed auth_session: %v", err)
	}

	var tid int64
	err = d.TestSQL().QueryRowContext(ctx,
		`INSERT INTO teams (slug, name, owner_id) VALUES (?, ?, ?) RETURNING id`,
		"projects-team", "Projects Team", uid).Scan(&tid)
	if err != nil {
		t.Fatalf("seed team: %v", err)
	}

	if _, err := d.TestSQL().ExecContext(ctx,
		`INSERT INTO memberships (team_id, user_id, role) VALUES (?, ?, 'owner')`,
		tid, uid); err != nil {
		t.Fatalf("seed membership: %v", err)
	}

	// Pre-select this team as the active one so middleware picks it up.
	if _, err := d.TestSQL().ExecContext(ctx,
		`UPDATE users SET name = name WHERE id = ?`, uid); err != nil {
		// no-op; just to make the variable "used" if we extend later
	}
	_ = srv

	return &projectTestEnv{srv: srv, db: d, ts: ts, t: t, cookie: tok, teamID: tid}
}

func (e *projectTestEnv) do(method, path string, body []byte, ct string) *httptest.ResponseRecorder {
	var br *bytes.Buffer
	if body != nil {
		br = bytes.NewBuffer(body)
	} else {
		br = &bytes.Buffer{}
	}
	r := httptest.NewRequest(method, path, br)
	if ct != "" {
		r.Header.Set("Content-Type", ct)
	}
	r.AddCookie(&http.Cookie{Name: "paratrack_session", Value: e.cookie})
	// Team cookie so the middleware picks our seeded team.
	r.AddCookie(&http.Cookie{Name: "paratrack_team", Value: fmt.Sprintf("%d", e.teamID)})
	// Double-submit CSRF (cookie + header).
	csrfTok, csrfCk := seedCSRF(e.t, e.srv.routes())
	r.Header.Set(csrfHeaderName, csrfTok)
	r.AddCookie(csrfCk)
	w := httptest.NewRecorder()
	e.srv.routes().ServeHTTP(w, r)
	return w
}

// --- tests ----------------------------------------------------------

func TestAPIProjects_FullCRUD(t *testing.T) {
	e := newProjectTestEnv(t)

	// Create.
	w := e.do("POST", "/api/projects",
		[]byte(`{"name":"EORA RAG","color":"#7c3aed"}`), "application/json")
	if w.Code != http.StatusCreated {
		t.Fatalf("create: code=%d body=%s", w.Code, w.Body.String())
	}
	var created struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	if err := json.NewDecoder(w.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.Name != "EORA RAG" || created.Slug != "eora-rag" {
		t.Errorf("expected slug eora-rag / name EORA RAG, got %q / %q", created.Slug, created.Name)
	}

	// List.
	w = e.do("GET", "/api/projects", nil, "")
	if w.Code != http.StatusOK {
		t.Fatalf("list: code=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "EORA RAG") {
		t.Errorf("list response missing the project: %s", w.Body.String())
	}

	// Update.
	w = e.do("PATCH", fmt.Sprintf("/api/projects/%d", created.ID),
		[]byte(`{"color":"#06b6d4"}`), "application/json")
	if w.Code != http.StatusOK {
		t.Fatalf("update: code=%d body=%s", w.Code, w.Body.String())
	}

	// Delete.
	w = e.do("DELETE", fmt.Sprintf("/api/projects/%d", created.ID), nil, "")
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: code=%d body=%s", w.Code, w.Body.String())
	}

	// List again — empty.
	w = e.do("GET", "/api/projects", nil, "")
	if strings.Contains(w.Body.String(), "EORA RAG") {
		t.Errorf("project should be gone: %s", w.Body.String())
	}
}

// A flash that lands on the page the person is looking at.
//
// Two things had to be true and neither was: the detail page never read a
// flash at all, so the confirmation was dropped; and the message itself was
// passed as free Russian text, which http.Redirect percent-encodes except
// for the space — a raw space in the query makes the follow-up request 400.
// The flash now travels as a code and the page translates it.
func TestProjectCreationConfirmsOnTheDetailPage(t *testing.T) {
	e := newProjectTestEnv(t)
	form := url.Values{"name": {"Alpha"}, "slug": {"alpha"}, "rate": {"100"}}
	w := e.do("POST", "/projects/new", []byte(form.Encode()), "application/x-www-form-urlencoded")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("create: %d", w.Code)
	}
	location := w.Header().Get("Location")

	// The redirect target must be a URL a strict client can request.
	parsed, err := url.Parse(location)
	if err != nil || strings.ContainsAny(parsed.RawQuery, " ") {
		t.Fatalf("redirect location is not a usable URL: %q", location)
	}
	got := e.do("GET", location, nil, "")
	page := got.Body.String()
	if strings.Contains(page, "400 Bad Request") {
		t.Fatalf("redirect target answered 400: %q", location)
	}
	detail := reactData[projectDetailData](t, page)
	if detail.Flash == "" || !detail.FlashOK {
		t.Fatalf("creation confirmation did not render on the detail page: flash=%q ok=%v",
			detail.Flash, detail.FlashOK)
	}
}

func TestProjectPageMutationsResolveSlugInWorkflow(t *testing.T) {
	e := newProjectTestEnv(t)
	create := url.Values{"name": {"Alpha"}, "color": {"#7c8499"}}
	w := e.do("POST", "/projects/new", []byte(create.Encode()), "application/x-www-form-urlencoded")
	// Creating confirms like updating does: errors always flashed here and
	// success was silent, so a person could not tell a saved project from a
	// failed one. Same prefix the update branch below asserts.
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(w.Header().Get("Location"), "/projects/alpha?flash=") {
		t.Fatalf("create project page: status=%d location=%q", w.Code, w.Header().Get("Location"))
	}

	update := url.Values{
		"name": {"Alpha renamed"}, "color": {"#7c8499"}, "billable": {"1"}, "estimate_minutes": {"60"},
	}
	w = e.do("POST", "/projects/alpha", []byte(update.Encode()), "application/x-www-form-urlencoded")
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(w.Header().Get("Location"), "/projects/alpha?flash=") {
		t.Fatalf("update project page: status=%d location=%q body=%s", w.Code, w.Header().Get("Location"), w.Body.String())
	}

	w = e.do("POST", "/projects/alpha/delete", nil, "application/x-www-form-urlencoded")
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(w.Header().Get("Location"), "/projects?flash=") {
		t.Fatalf("delete project page: status=%d location=%q body=%s", w.Code, w.Header().Get("Location"), w.Body.String())
	}
}

func TestAPIProjects_DuplicateReturns409(t *testing.T) {
	e := newProjectTestEnv(t)
	if w := e.do("POST", "/api/projects",
		[]byte(`{"name":"A"}`), "application/json"); w.Code != http.StatusCreated {
		t.Fatalf("first create: code=%d body=%s", w.Code, w.Body.String())
	}
	w := e.do("POST", "/api/projects",
		[]byte(`{"name":"A"}`), "application/json")
	if w.Code != http.StatusConflict {
		t.Fatalf("duplicate should be 409, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestAPIProjects_RejectsBadColor(t *testing.T) {
	e := newProjectTestEnv(t)
	w := e.do("POST", "/api/projects",
		[]byte(`{"name":"X","color":"red"}`), "application/json")
	if w.Code != http.StatusBadRequest {
		t.Errorf("bad color should be 400, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestAPIProjects_UnauthenticatedRejected(t *testing.T) {
	d, err := testutil.OpenTest(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	srv, err := newServerForTest(d, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.routes())
	t.Cleanup(ts.Close)

	r := httptest.NewRequest("GET", "/api/projects", nil)
	w := httptest.NewRecorder()
	srv.routes().ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther && w.Code != http.StatusUnauthorized {
		t.Errorf("expected redirect/unauth without session, got %d", w.Code)
	}
}

// Saving a project that already has a budget sends the field back as it was
// displayed — grouped, with kopecks ("600 000,00"). That amount used to be
// read as a plain decimal and rejected, so the second save of any project with
// a ceiling failed, blaming the rate, which had not changed.
func TestProjectUpdate_AcceptsFormattedBudgetFromTheForm(t *testing.T) {
	e := newProjectTestEnv(t)
	project := createProject(t, e, "Сайт", "sait")

	form := url.Values{"name": {"Сайт"}, "color": {"#7c8499"}, "budget": {"600 000,00"}}
	w := e.do("POST", "/projects/"+project, []byte(form.Encode()), "application/x-www-form-urlencoded")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("save: code=%d", w.Code)
	}
	if location := w.Header().Get("Location"); strings.Contains(location, "e%3A") || strings.Contains(location, "flash=e:") {
		t.Fatalf("a budget displayed back at the user must save, got %q", location)
	}
	var budget *int
	if err := e.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT budget_cents FROM projects WHERE slug = ?`, project).Scan(&budget); err != nil {
		t.Fatal(err)
	}
	if budget == nil || *budget != 600_000_00 {
		t.Fatalf("budget = %v, want %d cents", budget, 600_000_00)
	}
}

// The client picker posts an empty value for "no client", and the form always
// carries it. Read with ParseInt straight, that empty value was a broken id:
// the save was refused with «Клиент не найден» and every other field of the
// form went with it, so a project without a client could not be edited at all
// once the clients section was on.
func TestProjectUpdate_SavesWithoutAClient(t *testing.T) {
	e := newProjectTestEnv(t)
	project := createProject(t, e, "Сайт", "sait")

	form := url.Values{
		"name": {"Сайт"}, "color": {"#7c8499"}, "budget": {"250000"},
		"client_id": {""}, "billable": {"1"}, "estimate_minutes": {""},
		"rate": {""}, "currency": {""}, "deadline": {""}, "lead_user_id": {""},
	}
	w := e.do("POST", "/projects/"+project, []byte(form.Encode()), "application/x-www-form-urlencoded")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("save: code=%d", w.Code)
	}
	if location := w.Header().Get("Location"); strings.Contains(location, "flash=e%3A") || strings.Contains(location, "flash=e:") {
		t.Fatalf("a project with no client must save, got %q", location)
	}
	var budget *int
	var clientID *int64
	if err := e.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT budget_cents, client_id FROM projects WHERE slug = ?`, project).Scan(&budget, &clientID); err != nil {
		t.Fatal(err)
	}
	if budget == nil || *budget != 250_000_00 {
		t.Fatalf("budget = %v, want %d cents", budget, 250_000_00)
	}
	if clientID != nil {
		t.Fatalf("client_id = %v, want no client", *clientID)
	}
}
