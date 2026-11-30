package web

import (
	"encoding/json"
	"net/url"
	"strconv"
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
	if len(preview.Overlaps) != 1 || preview.Overlaps[0].Number != "PAY-2026-001" {
		t.Fatalf("preview overlaps = %v, want [PAY-2026-001]", preview.Overlaps)
	}
	if preview.Hours != "0,00" || preview.Amount != moneyL(i18n.Ru, 0, "RUB") || preview.PaidHours != "2,00" || preview.PaidAmount != moneyL(i18n.Ru, 240000, "RUB") {
		t.Fatalf("preview = %+v, want the paid hours excluded and named", preview)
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
