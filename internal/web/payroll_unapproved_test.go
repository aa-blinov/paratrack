package web

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/i18n"
)

// The payroll page names the finished weeks with tracked time that no approval
// covers, and drops them once the manager approves the week.
func TestPayrollPageNamesUnapprovedWeeksUntilApproved(t *testing.T) {
	e := newAPIEnv(t)
	e.register("payroll-hint@x.test")
	var me apiMeResponse
	if err := json.Unmarshal([]byte(readBody(t, e.do("GET", "/api/me", nil, nil))), &me); err != nil || me.User.ID == 0 {
		t.Fatalf("read the current member: %+v, %v", me, err)
	}
	if resp := e.do("POST", "/api/member/pay", url.Values{"user_id": {strconv.FormatInt(me.User.ID, 10)}, "hourly_pay": {"1200"}}, nil); resp.StatusCode != 303 {
		t.Fatalf("set the hourly pay: status %d", resp.StatusCode)
	}
	fortnight := time.Now().AddDate(0, 0, -14)
	monday := fortnight.AddDate(0, 0, -(int(fortnight.Weekday())+6)%7)
	resp := e.do("POST", "/api/sessions/backfill", url.Values{
		"activity": {"Вёрстка"},
		"start":    {fortnight.Format("2006-01-02") + " 09:00"},
		"end":      {fortnight.Format("2006-01-02") + " 11:00"},
	}, map[string]string{"HX-Request": "true"})
	resp.Body.Close()

	page := reactData[payrollPage](t, readBody(t, e.do("GET", "/payroll", nil, nil)))
	if len(page.UnapprovedWeeks) != 1 || page.UnapprovedWeeks[0].Date != monday.Format("2006-01-02") || page.UnapprovedWeeks[0].Count != 1 {
		t.Fatalf("payroll does not name the unapproved week: %+v", page.UnapprovedWeeks)
	}
	if strings.ReplaceAll(page.UnapprovedWeeks[0].Hours, " ", " ") != "2 ч" || page.UnapprovedWeeks[0].Amount != moneyL(i18n.Ru, 240000, "RUB") {
		t.Fatalf("the unapproved week does not show its delayed pay: %+v", page.UnapprovedWeeks[0])
	}

	approve := e.do("POST", "/api/timesheet/approve", url.Values{
		"start": {monday.Format("2006-01-02")},
		"end":   {monday.AddDate(0, 0, 6).Format("2006-01-02")},
	}, nil)
	approve.Body.Close()
	if approve.StatusCode != 303 {
		t.Fatalf("approve the week: status %d", approve.StatusCode)
	}
	page = reactData[payrollPage](t, readBody(t, e.do("GET", "/payroll", nil, nil)))
	if len(page.UnapprovedWeeks) != 0 {
		t.Fatalf("approved week still listed: %+v", page.UnapprovedWeeks)
	}
}

// The payroll page's default period ends on the last finished day, so a fresh
// visit does not start with a period the current week would refuse.
func TestPayrollDefaultPeriodEndsBeforeTheCurrentWeek(t *testing.T) {
	e := newAPIEnv(t)
	e.register("payroll-default@x.test")
	page := reactData[payrollPage](t, readBody(t, e.do("GET", "/payroll", nil, nil)))
	now := time.Now()
	lastFinished := startOfWeek(nil, now).AddDate(0, 0, -1)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	if page.DefEnd != lastFinished.Format("2006-01-02") {
		t.Fatalf("default period ends %s, want the last finished day %s", page.DefEnd, lastFinished.Format("2006-01-02"))
	}
	if lastFinished.Before(monthStart) && page.DefStart != lastFinished.AddDate(0, 0, -6).Format("2006-01-02") {
		t.Fatalf("default period starts %s, want the last completed week", page.DefStart)
	}
}
