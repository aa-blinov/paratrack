package web

import (
	"encoding/json"
	"net/url"
	"strconv"
	"testing"
	"time"
)

func TestDashboardExposesExactActiveSumAndUnion(t *testing.T) {
	e := newAPIEnv(t)
	e.register("timer-totals@x.test")
	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	alphaStart, betaStart := now.Add(-3*time.Hour), now.Add(-2*time.Hour)
	for _, start := range []struct {
		name string
		at   time.Time
	}{{"alpha", alphaStart}, {"beta", betaStart}} {
		resp := e.do("POST", "/api/start", url.Values{
			"activity": {start.name}, "client_ts": {strconv.FormatInt(start.at.UnixMilli(), 10)},
		}, nil)
		if resp.StatusCode != 204 {
			t.Fatalf("start %s: %d: %s", start.name, resp.StatusCode, readBody(t, resp))
		}
		resp.Body.Close()
	}
	resp := e.do("GET", "/api/dashboard", nil, nil)
	body := readBody(t, resp)
	if resp.StatusCode != 200 {
		t.Fatalf("dashboard: %d: %s", resp.StatusCode, body)
	}
	var payload struct{ Data dashboardData }
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatal(err)
	}
	data := payload.Data
	if !data.ActiveUnionExact {
		t.Fatal("new timers should have exact pause history")
	}
	alphaStart = maxTime(alphaStart, dayStart)
	betaStart = maxTime(betaStart, dayStart)
	wantSum := int(now.Sub(alphaStart).Seconds() + now.Sub(betaStart).Seconds())
	wantUnion := int(now.Sub(alphaStart).Seconds())
	if data.ActiveSumSecs < wantSum-5 || data.ActiveSumSecs > wantSum+5 {
		t.Fatalf("active sum = %d, want about %d", data.ActiveSumSecs, wantSum)
	}
	if data.ActiveUnionSecs < wantUnion-5 || data.ActiveUnionSecs > wantUnion+5 {
		t.Fatalf("active union = %d, want about %d", data.ActiveUnionSecs, wantUnion)
	}
	if data.ActiveOverlapSecs != data.ActiveSumSecs-data.ActiveUnionSecs {
		t.Fatalf("overlap = %d, sum %d, union %d", data.ActiveOverlapSecs, data.ActiveSumSecs, data.ActiveUnionSecs)
	}
	if data.ActiveSumTotal == "" || data.ActiveUnionTotal == "" || data.ActiveOverlapTotal == "" {
		t.Fatalf("formatted totals = %+v", data)
	}
}

func TestDashboardUnionExcludesRecordedPause(t *testing.T) {
	e := newAPIEnv(t)
	e.register("timer-pause-union@x.test")
	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	alphaStart := now.Add(-4 * time.Hour)
	betaStart := now.Add(-3 * time.Hour)
	pauseAt, resumeAt := now.Add(-2*time.Hour), now.Add(-time.Hour)
	resp := e.do("POST", "/api/start", url.Values{
		"activity": {"alpha"}, "client_ts": {strconv.FormatInt(alphaStart.UnixMilli(), 10)},
	}, nil)
	if resp.StatusCode != 204 {
		t.Fatalf("start alpha: %d: %s", resp.StatusCode, readBody(t, resp))
	}
	resp.Body.Close()
	alphaID := activeSessionIDs(t, e)[0]
	resp = e.do("POST", "/api/start", url.Values{
		"activity": {"beta"}, "client_ts": {strconv.FormatInt(betaStart.UnixMilli(), 10)},
	}, nil)
	if resp.StatusCode != 204 {
		t.Fatalf("start beta: %d: %s", resp.StatusCode, readBody(t, resp))
	}
	resp.Body.Close()
	for _, action := range []struct {
		name string
		at   time.Time
	}{{"pause", pauseAt}, {"resume", resumeAt}} {
		resp = e.do("POST", "/api/sessions/"+strconv.FormatInt(alphaID, 10)+"/"+action.name, url.Values{
			"client_ts": {strconv.FormatInt(action.at.UnixMilli(), 10)},
		}, nil)
		if resp.StatusCode != 204 {
			t.Fatalf("%s alpha: %d: %s", action.name, resp.StatusCode, readBody(t, resp))
		}
		resp.Body.Close()
	}
	resp = e.do("GET", "/api/dashboard", nil, nil)
	body := readBody(t, resp)
	if resp.StatusCode != 200 {
		t.Fatalf("dashboard: %d: %s", resp.StatusCode, body)
	}
	var payload struct{ Data dashboardData }
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatal(err)
	}
	data := payload.Data
	if !data.ActiveUnionExact {
		t.Fatal("recorded pause history should produce an exact union")
	}
	alphaStart = maxTime(alphaStart, dayStart)
	betaStart = maxTime(betaStart, dayStart)
	pauseAt = maxTime(pauseAt, dayStart)
	resumeAt = maxTime(resumeAt, dayStart)
	wantSum := int(pauseAt.Sub(alphaStart).Seconds() + now.Sub(resumeAt).Seconds() + now.Sub(betaStart).Seconds())
	wantUnion := int(now.Sub(alphaStart).Seconds())
	if data.ActiveSumSecs < wantSum-5 || data.ActiveSumSecs > wantSum+5 {
		t.Fatalf("sum = %d, want about %d", data.ActiveSumSecs, wantSum)
	}
	if data.ActiveUnionSecs < wantUnion-5 || data.ActiveUnionSecs > wantUnion+5 {
		t.Fatalf("union = %d, want about %d", data.ActiveUnionSecs, wantUnion)
	}
}

func maxTime(left, right time.Time) time.Time {
	if left.After(right) {
		return left
	}
	return right
}
