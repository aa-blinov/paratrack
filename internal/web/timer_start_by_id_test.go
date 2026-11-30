package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestStartByActivityIDUsesStoredActivityAndRejectsDuplicate(t *testing.T) {
	e := newAPIEnv(t)
	e.register("start-by-id@x.test")
	readBody(t, e.do("POST", "/api/start", url.Values{"activity": {"work"}}, map[string]string{"HX-Request": "true"}))
	ids := activeSessionIDs(t, e)
	if len(ids) != 1 {
		t.Fatalf("active sessions = %v", ids)
	}
	readBody(t, e.do("POST", "/api/sessions/"+strconv.FormatInt(ids[0], 10)+"/stop", nil, nil))
	page := reactData[dashboardData](t, readBody(t, e.do("GET", "/", nil, nil)))
	if len(page.Activities) != 1 {
		t.Fatalf("activities = %+v", page.Activities)
	}
	activityID := page.Activities[0].ID

	resp := e.do("POST", "/api/start", url.Values{"activity_id": {strconv.FormatInt(activityID, 10)}}, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("start by id: status %d: %s", resp.StatusCode, readBody(t, resp))
	}
	resp.Body.Close()
	active := readBody(t, e.do("GET", "/api/active", nil, nil))
	if !strings.Contains(active, `"ActivityID": `+strconv.FormatInt(activityID, 10)) {
		t.Fatalf("active response does not name activity %d: %s", activityID, active)
	}
	resp = e.do("POST", "/api/start", url.Values{"activity_id": {strconv.FormatInt(activityID, 10)}}, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate start: status %d, want 409", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestStartByActivityIDValidatesIdentityFields(t *testing.T) {
	e := newAPIEnv(t)
	e.register("start-by-id-validation@x.test")
	tests := []struct {
		name   string
		fields url.Values
		status int
	}{
		{name: "both", fields: url.Values{"activity": {"work"}, "activity_id": {"1"}}, status: http.StatusBadRequest},
		{name: "project override", fields: url.Values{"activity_id": {"1"}, "project_id": {"1"}}, status: http.StatusBadRequest},
		{name: "invalid id", fields: url.Values{"activity_id": {"nope"}}, status: http.StatusBadRequest},
		{name: "missing activity", fields: url.Values{"activity_id": {"999999"}}, status: http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resp := e.do("POST", "/api/start", test.fields, nil)
			if resp.StatusCode != test.status {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, test.status, readBody(t, resp))
			}
			resp.Body.Close()
		})
	}
}

func TestDashboardTaskQuickStartUsesTaskActivity(t *testing.T) {
	e := newAPIEnv(t)
	e.register("task-quick-start@x.test")
	created := e.do("POST", "/projects/new", url.Values{"name": {"Client work"}}, nil)
	if created.StatusCode != http.StatusSeeOther {
		t.Fatalf("create project: %d", created.StatusCode)
	}
	created.Body.Close()
	resp := e.do("POST", "/api/tasks", url.Values{"title": {"Fix issue"}, "project_id": {"1"}}, nil)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create task: %d: %s", resp.StatusCode, body)
	}
	var task struct{ ID int64 }
	if err := json.Unmarshal([]byte(body), &task); err != nil || task.ID <= 0 {
		t.Fatalf("task response = %s, err %v", body, err)
	}
	page := reactData[dashboardData](t, readBody(t, e.do("GET", "/", nil, nil)))
	if len(page.OpenTasks) != 1 || page.OpenTasks[0].ID != task.ID || page.OpenTasks[0].ActivityID <= 0 {
		t.Fatalf("open tasks = %+v", page.OpenTasks)
	}
	activityID := page.OpenTasks[0].ActivityID
	resp = e.do("POST", "/api/start", url.Values{"activity_id": {strconv.FormatInt(activityID, 10)}}, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("task start: %d: %s", resp.StatusCode, readBody(t, resp))
	}
	resp.Body.Close()
	active := readBody(t, e.do("GET", "/api/active", nil, nil))
	if !strings.Contains(active, `"ActivityID": `+strconv.FormatInt(activityID, 10)) {
		t.Fatalf("task activity not active: %s", active)
	}
}
