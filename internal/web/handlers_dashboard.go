package web

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
)

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	now := userNow(r)
	snapshot, err := s.services.Dashboard.Build(r.Context(), appmodel.DashboardQuery{
		TeamID: teamID(r), Now: now,
		IncludeBilling: canManage(r) && s.userModules(r)["invoices"],
	})
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	data, err := buildDashboardData(r, now, snapshot)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	if canManage(r) && s.userModules(r)["invoices"] {
		data.MonthTotal, data.MonthAmount, data.MonthUnpricedNote = s.monthWorkedSummary(r, now)
	}
	data.Mode = presetKeyForModules(s.teamModules(r))
	data.OpenTasks = s.openTaskOptions(r)
	data.Workday = s.workdayOf(r)
	data.SectionsOpen, data.SectionsTotal = sectionsOpenFor(s.userModules(r), canManage(r))
	data.SectionsPersonal = !canReadTeam(r)
	s.render(w, r, &data)
}

func (s *Server) handleAPIDashboard(w http.ResponseWriter, r *http.Request) {
	now := userNow(r)
	snapshot, err := s.services.Dashboard.Build(r.Context(), appmodel.DashboardQuery{
		TeamID: teamID(r), Now: now,
		IncludeBilling: canManage(r) && s.userModules(r)["invoices"],
	})
	if err != nil {
		s.writeInternalJSONError(w, err)
		return
	}
	data, err := buildDashboardData(r, now, snapshot)
	if err != nil {
		s.writeInternalJSONError(w, err)
		return
	}
	if canManage(r) && s.userModules(r)["invoices"] {
		data.MonthTotal, data.MonthAmount, data.MonthUnpricedNote = s.monthWorkedSummary(r, now)
	}
	data.Mode = presetKeyForModules(s.teamModules(r))
	data.OpenTasks = s.openTaskOptions(r)
	data.Workday = s.workdayOf(r)
	// Same as the page: without the counts the mode line lost «открыто N из M»
	// on every refresh, and the dashboard refreshes each minute a timer runs.
	data.SectionsOpen, data.SectionsTotal = sectionsOpenFor(s.userModules(r), canManage(r))
	data.SectionsPersonal = !canReadTeam(r)
	data.setManage(canManage(r))
	data.setPlan(canPlan(r))
	data.setModules(s.userModules(r))
	data.setWidgets(prefsOf(r).HiddenWidgets)
	data.setCSRF(ensureCSRF(w, r))
	w.Header().Set("Cache-Control", "no-store")
	s.writeJSON(w, dashboardPageResponse{Data: data})
}

// monthWorkedSummary is the month's tracked time and its current price. It is
// deliberately separate from «Оплачено за месяц» and «Ждут оплаты»: work is not
// revenue until a document is issued and paid.
func (s *Server) monthWorkedSummary(r *http.Request, now time.Time) (string, string, string) {
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	stats, err := s.services.ReportBuilder.BuildStats(r.Context(), appmodel.ReportStatsQuery{
		TeamID: teamID(r), From: start, To: now, Now: now,
		IncludePeople: canManage(r), Uncategorized: i18n.T(resolveLang(r), "dash.uncategorized"),
	})
	if err != nil {
		s.logInternalError(err)
		return "", "", ""
	}
	total := fmtDur(r, stats.Summary.TotalSeconds)
	var unpriced []string
	for _, project := range stats.Summary.Projects {
		if !project.Priced && project.Seconds > 0 {
			unpriced = append(unpriced, fmt.Sprintf("%s (%s)", project.Name, fmtDur(r, project.Seconds)))
		}
	}
	note := ""
	if len(unpriced) > 0 {
		note = fmt.Sprintf(i18n.T(resolveLang(r), "dash.monthUnpricedProjects"), strings.Join(unpriced, ", "))
	}
	if len(stats.Summary.Amounts) == 0 {
		return total, "", note
	}
	return total, moneyByCurrency(resolveLang(r), stats.Summary.Amounts), note
}
