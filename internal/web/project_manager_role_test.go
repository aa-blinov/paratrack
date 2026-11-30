package web

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/db"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

func TestProjectManagerReadsTeamWorkButNeverMoney(t *testing.T) {
	owner := newAPIEnv(t)
	owner.register("pm-owner@x.test")
	manager := newAPIEnvSharedDB(t, owner)
	manager.register("pm-user@x.test")
	ids := joinStudio(t, owner, map[string]*apiEnv{"pm-user@x.test": manager}, "pm-user@x.test")
	managerID := ids[0]
	if resp := owner.do("POST", "/api/team/members/"+managerID+"/role", url.Values{"role": {"project_manager"}}, nil); resp.StatusCode >= 400 {
		t.Fatalf("assign project manager: %d", resp.StatusCode)
	}

	var teamID, ownerID int64
	if err := owner.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT m.team_id, m.user_id FROM memberships m JOIN users u ON u.id = m.user_id
		 WHERE u.email = 'pm-owner@x.test' AND m.role = 'owner' ORDER BY m.team_id DESC LIMIT 1`).Scan(&teamID, &ownerID); err != nil {
		t.Fatal(err)
	}

	readBody(t, owner.do("POST", "/projects/new", url.Values{
		"name": {"PM project"}, "rate": {"3000"}, "budget": {"100000"},
	}, nil))
	var projectID int64
	var slug string
	if err := owner.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT id, slug FROM projects WHERE team_id = ? AND name = 'PM project'`, teamID).Scan(&projectID, &slug); err != nil {
		t.Fatal(err)
	}
	readBody(t, owner.do("POST", "/clients", url.Values{"name": {"PM Client"}}, nil))
	var clientID int64
	if err := owner.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT id FROM clients WHERE team_id = ? AND name = 'PM Client'`, teamID).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	readBody(t, owner.do("POST", "/api/sessions/backfill", url.Values{
		"activity": {"owner work"}, "project_id": {itoa64(projectID)}, "start": {"2026-11-20 10:00"}, "end": {"2026-11-20 12:00"},
	}, nil))
	readBody(t, manager.do("POST", "/api/sessions/backfill", url.Values{
		"activity": {"manager work"}, "project_id": {itoa64(projectID)}, "start": {"2026-11-20 13:00"}, "end": {"2026-11-20 14:00"},
	}, nil))
	var ownerSessionID int64
	if err := owner.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT id FROM sessions WHERE team_id = ? AND user_id = ? ORDER BY id DESC LIMIT 1`, teamID, ownerID).Scan(&ownerSessionID); err != nil {
		t.Fatal(err)
	}

	ctx := requestctx.WithActor(t.Context(), ownerID)
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	invoice, err := owner.db.CreateInvoice(ctx, appmodel.InvoiceCreateRequest{
		TeamID: teamID, CallerID: ownerID, Number: "INV-PM-1", Client: "Client", Start: start, End: start.AddDate(0, 1, 0),
		Lines: []model.InvoiceLine{{Label: "Work", Seconds: 3600, RateCents: 100000, AmountCents: 100000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.db.TestSQL().ExecContext(ctx,
		`INSERT INTO crm_deals (team_id, title, stage, owner_id, amount_cents, currency, created_at, updated_at)
		 VALUES (?, 'PM deal', 'new', ?, 100000, 'RUB', ?, ?)`,
		teamID, ownerID, db.FormatTime(start), db.FormatTime(start)); err != nil {
		t.Fatal(err)
	}

	readBody(t, manager.do("POST", "/projects/"+slug, url.Values{
		"name": {"PM project updated"}, "color": {"#123456"}, "estimate_minutes": {"120"},
		"client_id": {""}, "deadline": {"2026-12-31"}, "lead_user_id": {itoa64(ownerID)},
	}, nil))
	var estimate int
	if err := owner.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT estimate_minutes FROM projects WHERE id = ?`, projectID).Scan(&estimate); err != nil || estimate != 120 {
		t.Fatalf("project manager operational update = %d, %v", estimate, err)
	}
	if resp := manager.do("POST", "/api/goals", url.Values{
		"activity": {"manager work"}, "period": {"daily"}, "minutes": {"60"},
	}, nil); resp.StatusCode != 200 {
		t.Fatalf("project manager cannot set a goal: %d", resp.StatusCode)
	}

	for _, path := range []string{
		"/stats?period=custom&start=2026-11-01&end=2026-11-30",
		"/schedule",
		"/timesheet?date=2026-11-20",
		"/reports",
		"/reports/run?id=by-project&from=2026-11-01&to=2026-11-30&money=1",
		"/projects/" + slug,
		"/clients",
		"/clients/" + itoa64(clientID),
		"/settings/profile",
	} {
		body := readBody(t, manager.do("GET", path, nil, nil))
		assertNoProjectManagerMoney(t, path, body)
	}

	stats := readBody(t, manager.do("GET", "/stats?period=custom&start=2026-11-01&end=2026-11-30", nil, nil))
	if !strings.Contains(stats, `"TeamWeek"`) || !strings.Contains(stats, `"Overview"`) {
		t.Fatal("project manager did not receive team fact and load views")
	}
	timesheet := reactData[timesheetData](t, readBody(t, manager.do("GET", "/timesheet?date=2026-11-20", nil, nil)))
	if len(timesheet.People) == 0 || len(timesheet.TeamSummary) == 0 {
		t.Fatal("project manager did not receive the team timesheet")
	}

	sessions := readBody(t, manager.do("GET", "/api/v1/sessions?from=2026-11-01&to=2026-11-30", nil, nil))
	if !strings.Contains(sessions, "owner work") || !strings.Contains(sessions, "manager work") {
		t.Fatalf("project manager does not read all team sessions: %s", sessions)
	}
	members := readBody(t, manager.do("GET", "/api/v1/members", nil, nil))
	if !strings.Contains(members, "pm-owner@x.test") || strings.Contains(members, "hourly_pay_cents") || strings.Contains(members, "monthly_pay_cents") {
		t.Fatalf("unsafe member directory: %s", members)
	}
	projects := readBody(t, manager.do("GET", "/api/v1/projects", nil, nil))
	if strings.Contains(projects, "billable_rate_cents") {
		t.Fatalf("project manager reads a project rate: %s", projects)
	}
	deals := readBody(t, manager.do("GET", "/api/crm/deals", nil, nil))
	if !strings.Contains(deals, `"amount_visible": false`) || strings.Contains(deals, "amount_cents") {
		t.Fatalf("project manager reads a CRM amount: %s", deals)
	}

	shell := readBody(t, manager.do("GET", "/projects", nil, nil))
	if !strings.Contains(shell, `"canPlan":true`) || !strings.Contains(shell, `"canReadTeam":true`) ||
		!strings.Contains(shell, `"canManage":false`) || !strings.Contains(shell, `"canReadFinance":false`) {
		t.Fatalf("project manager shell capabilities are wrong: %s", shell)
	}

	for _, path := range []string{
		"/invoices", "/invoices/" + itoa64(invoice.ID), "/invoices/export.csv", "/payroll", "/accounting",
		"/settings/money", "/settings/members", "/settings/audit", "/export/workspace.json",
	} {
		resp := manager.do("GET", path, nil, nil)
		resp.Body.Close()
		if resp.StatusCode != 403 && resp.StatusCode != 404 {
			t.Errorf("project manager GET %s: %d, want denial", path, resp.StatusCode)
		}
	}
	if resp := manager.do("PATCH", "/api/v1/sessions/"+itoa64(ownerSessionID), url.Values{"duration": {"3h"}}, nil); resp.StatusCode != 403 && resp.StatusCode != 404 {
		t.Fatalf("project manager edits another member's session: %d, want denial", resp.StatusCode)
	}
	for _, path := range []string{
		"/api/member/pay", "/api/team/currency", "/api/team/requisites", "/api/period/close",
		"/api/team/members/" + managerID + "/role",
	} {
		resp := manager.do("POST", path, url.Values{"user_id": {itoa64(ownerID)}, "role": {"admin"}, "amount": {"1"}}, nil)
		resp.Body.Close()
		if resp.StatusCode != 403 {
			t.Errorf("project manager POST %s: %d, want 403", path, resp.StatusCode)
		}
	}

	if resp := manager.do("POST", "/api/schedule/cell", url.Values{
		"user_id": {itoa64(ownerID)}, "project_id": {itoa64(projectID)}, "date": {"2026-11-20"}, "minutes": {"60"},
	}, nil); resp.StatusCode != 200 {
		t.Fatalf("project manager cannot plan: %d", resp.StatusCode)
	}
	if resp := manager.do("POST", "/api/timesheet/approve", url.Values{
		"start": {"2026-11-16"}, "end": {"2026-11-22"},
	}, nil); resp.StatusCode >= 400 {
		t.Fatalf("project manager cannot approve a week: %d", resp.StatusCode)
	}

	before := countProjectManagerProjects(t, owner, teamID)
	manager.do("POST", "/projects/new", url.Values{
		"name": {"Forbidden priced project"}, "rate": {"1000"},
	}, nil).Body.Close()
	if after := countProjectManagerProjects(t, owner, teamID); after != before {
		t.Fatal("project manager created a project with a rate")
	}
}

func TestProjectManagerInviteCarriesTheSeat(t *testing.T) {
	owner := newAPIEnv(t)
	owner.register("pm-invite-owner@x.test")
	guest := newAPIEnvSharedDB(t, owner)
	guest.register("pm-invite-guest@x.test")
	resp := owner.do("POST", "/api/team/invites", url.Values{"role": {"project_manager"}}, nil)
	location, _ := url.QueryUnescape(resp.Header.Get("Location"))
	resp.Body.Close()
	token := location[strings.LastIndex(location, "/invites/")+len("/invites/"):]
	if resp := guest.do("POST", "/api/invites/"+token+"/accept", nil, nil); resp.StatusCode >= 400 {
		t.Fatalf("accept project manager invite: %d", resp.StatusCode)
	}
	var role string
	if err := owner.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT m.role FROM memberships m JOIN users u ON u.id = m.user_id
		 WHERE u.email = 'pm-invite-guest@x.test' AND m.role <> 'owner'`).Scan(&role); err != nil || role != "project_manager" {
		t.Fatalf("invited role = %q, %v", role, err)
	}
}

func assertNoProjectManagerMoney(t *testing.T, path, body string) {
	t.Helper()
	for _, field := range []string{"AmountTotal", "RateLabel", "BudgetLabel", "SpentLabel", "UnbilledLabel", "AmountLabel", "ActualAmountLabel", "StagesAmountLabel", "PayOpen", "PayPaid", "TotalAmount", "Amount", "Rate"} {
		if strings.Contains(body, `"`+field+`":"`) {
			// Empty strings are the deliberate money-stripped shape.
			needle := `"` + field + `":"`
			for start := 0; ; {
				index := strings.Index(body[start:], needle)
				if index < 0 {
					break
				}
				valueStart := start + index + len(needle)
				valueEnd := strings.IndexByte(body[valueStart:], '"')
				if valueEnd < 0 {
					t.Errorf("%s: malformed %s", path, field)
					break
				}
				if body[valueStart:valueStart+valueEnd] != "" {
					t.Errorf("%s leaks %s=%q", path, field, body[valueStart:valueStart+valueEnd])
				}
				start = valueStart + valueEnd + 1
			}
		}
	}
	if strings.Contains(body, `"Pay":[{`) {
		t.Errorf("%s leaks payroll lines", path)
	}
	if strings.Contains(body, `"amount_visible": true`) {
		t.Errorf("%s exposes CRM amounts", path)
	}
}

func countProjectManagerProjects(t *testing.T, env *apiEnv, teamID int64) int {
	t.Helper()
	var count int
	if err := env.db.TestSQL().QueryRowContext(t.Context(), `SELECT COUNT(*) FROM projects WHERE team_id = ?`, teamID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}
