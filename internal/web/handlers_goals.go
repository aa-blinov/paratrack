package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
)

// ---------- Goals ---------------------------------------------------

// handleGoals serves the /goals management page.
func (s *Server) handleGoals(w http.ResponseWriter, r *http.Request) {
	now := userNow(r)
	snapshot, err := s.services.Goals.Management(r.Context(), appmodel.GoalProgressQuery{TeamID: teamID(r), Now: now})
	if err != nil {
		s.writeInternalError(w, err)
		return
	}

	gv := toGoalViews(snapshot.Progress, resolveLang(r), s.activityColors(r))
	lang := string(resolveLang(r))
	for i := range gv {
		gv[i].Lang = lang
		gv[i].PeriodRangeLabel = periodRangeLabel(gv[i].Period, i18n.Lang(lang))
	}
	data := goalsPageData{
		pageData:   pageData{Title: "Goals", Active: "goals", Lang: lang},
		Activities: activityViews(snapshot.Activities, lang),
		Goals:      gv,
		GoalsVM:    goalsListVM{Lang: lang, Goals: gv, CanManage: canPlan(r)},
	}
	data.ReactApp = true
	data.GoalsReact = true
	s.renderPageForRequest(w, r, data.Title, data.Active, &data)
}

type goalsPageData struct {
	pageData
	GoalsReact bool
	Activities []activityView
	Goals      []goalView
	GoalsVM    goalsListVM
}

func (goalsPageData) usesReactApp() bool { return true }

// handleGoalsList returns all configured goals as JSON (no progress).
func (s *Server) handleGoalsList(w http.ResponseWriter, r *http.Request) {
	goals, err := s.services.Goals.List(r.Context(), appmodel.GoalListQuery{TeamID: teamID(r)})
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	if goals == nil {
		goals = []model.Goal{}
	}
	s.writeJSON(w, goalsListResponse{Goals: goalsFor(goals)})
}

// handleGoalsProgress returns goal + current-period progress for each
// configured goal. Powers the dashboard widget.
//
// The response is JSON for the page and for scripts.
func (s *Server) handleGoalsProgress(w http.ResponseWriter, r *http.Request) {
	progress, err := s.services.Goals.Progress(r.Context(), appmodel.GoalProgressQuery{TeamID: teamID(r), Now: userNow(r)})
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	if progress == nil {
		progress = []appmodel.GoalProgress{}
	}
	s.writeJSON(w, goalProgressListResponse{Progress: goalProgressFor(progress)})
}

// handleGoalsUpsert creates or replaces a goal. Body params:
//
//	activity   (required)
//	period     required — daily | weekly | monthly
//	minutes    required — integer target in minutes
func (s *Server) handleGoalsUpsert(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18n.T(resolveLang(r), "err.invalidInput"), http.StatusBadRequest)
		return
	}
	activityName := strings.TrimSpace(r.FormValue("activity"))
	period := strings.TrimSpace(r.FormValue("period"))
	minsStr := strings.TrimSpace(r.FormValue("minutes"))
	if activityName == "" || period == "" || minsStr == "" {
		http.Error(w, i18n.T(resolveLang(r), "err.goalRequired"), 400)
		return
	}
	mins, err := strconv.Atoi(minsStr)
	if err != nil {
		http.Error(w, i18n.T(resolveLang(r), "err.goalMinutes"), 400)
		return
	}
	g, err := s.services.Goals.UpsertForManager(r.Context(), appmodel.GoalUpsertRequest{TeamID: teamID(r), CallerID: authenticatedUserID(r), ActivityName: activityName, Period: period, Minutes: mins, Kind: strings.TrimSpace(r.FormValue("kind"))})
	if err != nil {
		if isGoalValidationError(err) {
			http.Error(w, i18n.T(resolveLang(r), "err.goalInvalid"), 400)
		} else {
			s.writeInternalError(w, err)
		}
		return
	}
	s.toastL(w, r, "toast.saved", activityName, "success")
	s.writeJSON(w, goalFor(g))
}

// handleGoalsDelete removes a goal. Query params: activity + period.
func (s *Server) handleGoalsDelete(w http.ResponseWriter, r *http.Request) {
	activityName := strings.TrimSpace(r.URL.Query().Get("activity"))
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	if activityName == "" || period == "" {
		http.Error(w, i18n.T(resolveLang(r), "err.goalRequired"), 400)
		return
	}
	if err := s.services.Goals.DeleteForManager(r.Context(), appmodel.GoalDeleteRequest{TeamID: teamID(r), CallerID: authenticatedUserID(r), ActivityName: activityName, Period: period}); err != nil {
		if isGoalValidationError(err) {
			http.Error(w, i18n.T(resolveLang(r), "err.goalInvalid"), 400)
			return
		}
		if errors.Is(err, model.ErrNotFound) {
			http.Error(w, i18n.T(resolveLang(r), "err.activityNotFound"), 404)
			return
		}
		if errors.Is(err, model.ErrGoalNotFound) {
			http.Error(w, i18n.T(resolveLang(r), "err.goalNotFound"), 404)
			return
		}
		s.writeInternalError(w, err)
		return
	}
	s.toastL(w, r, "toast.deleted", activityName, "success")
	w.WriteHeader(200)
}

func isGoalValidationError(err error) bool {
	return errors.Is(err, appmodel.ErrInvalidGoalTeam) ||
		errors.Is(err, appmodel.ErrInvalidGoalActivity) ||
		errors.Is(err, appmodel.ErrInvalidGoalPeriod) ||
		errors.Is(err, appmodel.ErrInvalidGoalTarget)
}

// toGoalViews renders goal progress as the view-models used by
// dashboard and /goals pages.
func toGoalViews(progress []appmodel.GoalProgress, lang i18n.Lang, colors map[string]string) []goalView {
	out := make([]goalView, 0, len(progress))
	for _, p := range progress {
		// Lang is stamped by the caller after this returns.
		class := ""
		switch {
		case p.PercentComplete >= 100:
			class = "exceeded"
		case p.PercentComplete >= 80:
			class = "met"
		}
		out = append(out, goalView{
			ID:               p.Goal.ID,
			ActivityName:     p.ActivityName,
			Color:            activityColor(colors, p.ActivityName),
			Period:           p.Goal.Period,
			Kind:             p.Goal.Kind,
			TargetMinutes:    p.Goal.TargetMinutes,
			TargetLabel:      fmtMinutesL(lang, p.Goal.TargetMinutes),
			AchievedMinutes:  p.AchievedMinutes,
			AchievedLabel:    fmtMinutesL(lang, p.AchievedMinutes),
			Percent:          p.PercentComplete,
			AchievedClass:    class,
			PeriodStartLabel: fmtDay(lang, p.PeriodStart),
			// The window's end is exclusive, as the store keeps it; the label
			// names the last day it covers, which is what the page's own
			// refresh already did. Printing the edge read as "30 ноя – 1 дек"
			// for one day and as an eight-day week.
			PeriodEndLabel:   fmtDay(lang, p.PeriodEnd.AddDate(0, 0, -1)),
			PeriodRangeLabel: periodRangeLabel(p.Goal.Period, i18n.En), // caller re-stamps with page lang
		})
	}
	return out
}

// formatMinutes renders an integer minute count as a short label.
// periodRangeLabel returns a short human label for the goal period.
func periodRangeLabel(period string, lang i18n.Lang) string {
	switch period {
	case "daily":
		return i18n.T(lang, "period.today")
	case "weekly":
		return i18n.T(lang, "period.thisWeek")
	case "monthly":
		return i18n.T(lang, "period.thisMonth")
	}
	return period
}

type exportPage struct {
	pageData
	ReportsEnabled     bool
	CanReadReports     bool
	CanExportWorkspace bool
}

// countRunning counts the timers that are ticking (not paused).
