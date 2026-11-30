package web

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/aa-blinov/paratrack/internal/i18n"
)

// The pay form previews the same hours and money the run will carry, without
// writing a draft while the manager is still choosing the period.
func TestPayrollPreviewSeparatesUnapprovedTime(t *testing.T) {
	e := newAPIEnv(t)
	e.register("payroll-preview-blocked@x.test")
	readBody(t, e.do("POST", "/api/team/calendar", url.Values{"timezone": {"UTC"}, "week_start": {"mon"}}, nil))
	var me apiMeResponse
	if err := json.Unmarshal([]byte(readBody(t, e.do("GET", "/api/me", nil, nil))), &me); err != nil || me.User.ID == 0 {
		t.Fatalf("read the current member: %+v, %v", me, err)
	}
	userID := strconv.FormatInt(me.User.ID, 10)
	readBody(t, e.do("POST", "/api/member/pay", url.Values{"user_id": {userID}, "hourly_pay": {"1200"}}, nil))
	readBody(t, e.do("POST", "/api/sessions/backfill", url.Values{
		"activity": {"Одобрено"}, "start": {"2020-03-04T10:00"}, "end": {"2020-03-04T12:00"},
	}, nil))
	readBody(t, e.do("POST", "/api/sessions/backfill", url.Values{
		"activity": {"Ждёт"}, "start": {"2020-03-11T10:00"}, "end": {"2020-03-11T11:00"},
	}, nil))
	readBody(t, e.do("POST", "/api/timesheet/approve", url.Values{"start": {"2020-03-02"}, "end": {"2020-03-08"}}, nil))

	preview := payrollPreviewResponse{}
	body := readBody(t, e.do("GET", "/payroll/preview?start=2020-03-02&end=2020-03-15&user_id="+userID, nil, nil))
	if err := json.Unmarshal([]byte(body), &preview); err != nil {
		t.Fatalf("decode preview: %v\n%s", err, body)
	}
	if preview.Hours != "2,00" || preview.Amount != moneyL(i18n.Ru, 240000, "RUB") || preview.BlockedHours != "1,00" || preview.BlockedAmount != moneyL(i18n.Ru, 120000, "RUB") {
		t.Fatalf("preview = %+v, want 2 h approved and 1 h blocked", preview)
	}
}

func TestPayrollPreviewNamesAlreadyPaidRuns(t *testing.T) {
	e := newAPIEnv(t)
	e.register("payroll-preview-overlap@x.test")
	readBody(t, e.do("POST", "/api/team/calendar", url.Values{"timezone": {"UTC"}, "week_start": {"mon"}}, nil))
	var me apiMeResponse
	if err := json.Unmarshal([]byte(readBody(t, e.do("GET", "/api/me", nil, nil))), &me); err != nil || me.User.ID == 0 {
		t.Fatalf("read the current member: %+v, %v", me, err)
	}
	userID := strconv.FormatInt(me.User.ID, 10)
	readBody(t, e.do("POST", "/api/member/pay", url.Values{"user_id": {userID}, "hourly_pay": {"1200"}}, nil))
	readBody(t, e.do("POST", "/api/sessions/backfill", url.Values{
		"activity": {"Работа"}, "start": {"2020-03-04T10:00"}, "end": {"2020-03-04T12:00"},
	}, nil))
	readBody(t, e.do("POST", "/api/timesheet/approve", url.Values{"start": {"2020-03-02"}, "end": {"2020-03-08"}}, nil))
	created := e.do("POST", "/payroll", url.Values{"start": {"2020-03-02"}, "end": {"2020-03-08"}, "user_id": {userID}}, nil)
	created.Body.Close()
	if created.StatusCode != 303 {
		t.Fatalf("create the first run: status %d", created.StatusCode)
	}
	readBody(t, e.do("POST", "/payroll/1/paid", nil, nil))

	preview := payrollPreviewResponse{}
	body := readBody(t, e.do("GET", "/payroll/preview?start=2020-03-02&end=2020-03-08&user_id="+userID, nil, nil))
	if err := json.Unmarshal([]byte(body), &preview); err != nil {
		t.Fatalf("decode preview: %v\n%s", err, body)
	}
	if len(preview.Overlaps) != 0 || len(preview.PaidRuns) != 1 || preview.PaidRuns[0].Number != "PAY-2026-001" {
		t.Fatalf("preview overlaps = %v, paid runs = %v; want the paid run named without a repeat-payment confirmation", preview.Overlaps, preview.PaidRuns)
	}
	if preview.Hours != "0,00" || preview.Amount != moneyL(i18n.Ru, 0, "RUB") || preview.PaidHours != "2,00" || preview.PaidAmount != moneyL(i18n.Ru, 240000, "RUB") {
		t.Fatalf("preview = %+v, want the paid hours excluded and named", preview)
	}
}

func TestPayrollWeekSelectionMatchesCreationAndCannotPayAWeekTwice(t *testing.T) {
	e := newAPIEnv(t)
	e.register("payroll-preview-weeks@x.test")
	readBody(t, e.do("POST", "/api/team/calendar", url.Values{"timezone": {"UTC"}, "week_start": {"mon"}}, nil))
	var me apiMeResponse
	if err := json.Unmarshal([]byte(readBody(t, e.do("GET", "/api/me", nil, nil))), &me); err != nil || me.User.ID == 0 {
		t.Fatalf("read the current member: %+v, %v", me, err)
	}
	userID := strconv.FormatInt(me.User.ID, 10)
	readBody(t, e.do("POST", "/api/member/pay", url.Values{"user_id": {userID}, "hourly_pay": {"1200"}}, nil))
	for _, start := range []string{"2020-03-04T10:00", "2020-03-11T10:00"} {
		readBody(t, e.do("POST", "/api/sessions/backfill", url.Values{
			"activity": {"Работа"}, "start": {start}, "end": {start[:10] + "T12:00"},
		}, nil))
	}
	for _, week := range [][2]string{{"2020-03-02", "2020-03-08"}, {"2020-03-09", "2020-03-15"}} {
		readBody(t, e.do("POST", "/api/timesheet/approve", url.Values{"start": {week[0]}, "end": {week[1]}}, nil))
	}

	preview := payrollPreviewResponse{}
	body := readBody(t, e.do("GET", "/payroll/preview?start=2020-03-02&end=2020-03-15&user_id="+userID+"&excluded_week=2020-03-09", nil, nil))
	if err := json.Unmarshal([]byte(body), &preview); err != nil {
		t.Fatalf("decode preview: %v\n%s", err, body)
	}
	if preview.Hours != "2,00" || preview.Fingerprint == "" || len(preview.Weeks) != 2 || preview.Weeks[1].Included {
		t.Fatalf("preview = %+v, want only the first week", preview)
	}
	readBody(t, e.do("POST", "/payroll", url.Values{
		"start": {"2020-03-02"}, "end": {"2020-03-15"}, "user_id": {userID},
		"excluded_week": {"2020-03-09"}, "expect": {preview.Fingerprint},
	}, nil))
	readBody(t, e.do("POST", "/payroll/1/paid", nil, nil))

	preview = payrollPreviewResponse{}
	body = readBody(t, e.do("GET", "/payroll/preview?start=2020-03-02&end=2020-03-15&user_id="+userID, nil, nil))
	if err := json.Unmarshal([]byte(body), &preview); err != nil {
		t.Fatalf("decode the second preview: %v\n%s", err, body)
	}
	if preview.Hours != "2,00" || preview.PaidHours != "2,00" || len(preview.Overlaps) != 0 || len(preview.PaidRuns) != 1 || preview.Weeks[0].PaidUsers != 1 {
		t.Fatalf("preview = %+v, want the paid week excluded without an overlap confirmation", preview)
	}
	readBody(t, e.do("POST", "/payroll", url.Values{
		"start": {"2020-03-02"}, "end": {"2020-03-15"}, "user_id": {userID}, "expect": {preview.Fingerprint},
	}, nil))
	var runs, seconds int
	if err := e.db.TestSQL().QueryRowContext(t.Context(), `SELECT COUNT(*), COALESCE(SUM(seconds), 0) FROM payroll_runs r JOIN payroll_lines l ON l.run_id = r.id`).Scan(&runs, &seconds); err != nil {
		t.Fatal(err)
	}
	if runs != 2 || seconds != 4*3600 {
		t.Fatalf("after two runs: %d runs, %d seconds; want each week paid once", runs, seconds)
	}
}

func TestPayrollCreateRefusesAStalePreview(t *testing.T) {
	e := newAPIEnv(t)
	e.register("payroll-preview-stale@x.test")
	readBody(t, e.do("POST", "/api/team/calendar", url.Values{"timezone": {"UTC"}, "week_start": {"mon"}}, nil))
	var me apiMeResponse
	if err := json.Unmarshal([]byte(readBody(t, e.do("GET", "/api/me", nil, nil))), &me); err != nil || me.User.ID == 0 {
		t.Fatalf("read the current member: %+v, %v", me, err)
	}
	userID := strconv.FormatInt(me.User.ID, 10)
	readBody(t, e.do("POST", "/api/member/pay", url.Values{"user_id": {userID}, "hourly_pay": {"1200"}}, nil))
	readBody(t, e.do("POST", "/api/sessions/backfill", url.Values{
		"activity": {"Работа"}, "start": {"2020-03-04T10:00"}, "end": {"2020-03-04T12:00"},
	}, nil))
	readBody(t, e.do("POST", "/api/timesheet/approve", url.Values{"start": {"2020-03-02"}, "end": {"2020-03-08"}}, nil))
	preview := payrollPreviewResponse{}
	body := readBody(t, e.do("GET", "/payroll/preview?start=2020-03-02&end=2020-03-08&user_id="+userID, nil, nil))
	if err := json.Unmarshal([]byte(body), &preview); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.TestSQL().ExecContext(t.Context(), `UPDATE memberships SET hourly_pay_cents = 2400 WHERE team_id = 1 AND user_id = ?`, me.User.ID); err != nil {
		t.Fatal(err)
	}
	response := e.do("POST", "/payroll", url.Values{
		"start": {"2020-03-02"}, "end": {"2020-03-08"}, "user_id": {userID}, "expect": {preview.Fingerprint},
	}, nil)
	defer response.Body.Close()
	if response.StatusCode != 303 || !strings.Contains(response.Header.Get("Location"), "flash=") {
		t.Fatalf("stale preview status=%d location=%q", response.StatusCode, response.Header.Get("Location"))
	}
	var runs int
	if err := e.db.TestSQL().QueryRowContext(t.Context(), `SELECT COUNT(*) FROM payroll_runs`).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	if runs != 0 {
		t.Fatalf("stale preview created %d runs", runs)
	}
}

func TestPayrollPreviewMatchesTheCreatedRun(t *testing.T) {
	e := newAPIEnv(t)
	e.register("payroll-preview@x.test")
	readBody(t, e.do("POST", "/api/team/calendar", url.Values{"timezone": {"UTC"}, "week_start": {"mon"}}, nil))
	var me apiMeResponse
	if err := json.Unmarshal([]byte(readBody(t, e.do("GET", "/api/me", nil, nil))), &me); err != nil || me.User.ID == 0 {
		t.Fatalf("read the current member: %+v, %v", me, err)
	}
	userID := strconv.FormatInt(me.User.ID, 10)
	readBody(t, e.do("POST", "/api/member/pay", url.Values{"user_id": {userID}, "hourly_pay": {"1200"}}, nil))
	readBody(t, e.do("POST", "/api/sessions/backfill", url.Values{
		"activity": {"Работа"}, "start": {"2020-03-04T10:00"}, "end": {"2020-03-04T12:00"},
	}, nil))
	readBody(t, e.do("POST", "/api/timesheet/approve", url.Values{"start": {"2020-03-02"}, "end": {"2020-03-08"}}, nil))

	preview := payrollPreviewResponse{}
	body := readBody(t, e.do("GET", "/payroll/preview?start=2020-03-02&end=2020-03-08&user_id="+userID, nil, nil))
	if err := json.Unmarshal([]byte(body), &preview); err != nil {
		t.Fatalf("decode preview: %v\n%s", err, body)
	}
	if preview.Lines != 1 || preview.Hours != "2,00" || preview.Amount != moneyL(i18n.Ru, 240000, "RUB") {
		t.Fatalf("preview = %+v, want one 2 h line at 240000 cents", preview)
	}

	readBody(t, e.do("POST", "/payroll", url.Values{
		"start": {"2020-03-02"}, "end": {"2020-03-08"}, "user_id": {userID},
	}, nil))
	var cents int
	if err := e.db.TestSQL().QueryRowContext(t.Context(), `SELECT COALESCE(SUM(amount_cents), 0) FROM payroll_lines`).Scan(&cents); err != nil {
		t.Fatal(err)
	}
	if cents != 240000 {
		t.Fatalf("created run = %d cents, preview said %s", cents, preview.Amount)
	}
}
