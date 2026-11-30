package web

import (
	"cmp"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
)

// projectDetailData is the presentation envelope for /projects/{slug}.
type projectDetailData struct {
	// ReportURL opens the project's hours report for a manager or its lead;
	// empty for anyone else or when the workspace has no reports.
	ReportURL       string
	Weeks           []projectWeekRow
	WeeklyNormLabel string
	WeeklyNormInput string
	Title           string
	Active          string
	ReactApp        bool
	Project         projectView
	// PlannedLabel is the schedule's minutes on this project over every
	// week; People is the table of plan and tracked time per member.
	PlannedLabel string
	// TrackedLabel is the total of the people table's tracked column, empty
	// for a viewer who does not see tracked time.
	TrackedLabel string
	// RemainingLabel is the estimate less tracked time and the plan still
	// ahead; RemainingOver marks a project already past its estimate.
	RemainingLabel string
	RemainingOver  bool
	LeadLabel      string
	// Deadline: the input value for the edit form, the note on the page, and
	// whether it has passed. LeadInput and MemberOptions feed the lead picker.
	DeadlineInput   string
	DeadlineLabel   string
	DeadlineNote    string
	DeadlineOverdue bool
	LeadInput       string
	MemberOptions   []memberOption
	People          []projectPersonRow
	Activities      []activityView
	Sessions        []sessionView
	Total           string
	MonthTotal      string
	Archived        bool
	EstimateLabel   string
	EstimateInput   string
	EstimatePercent int
	RateInput       string
	RateLabel       string // "2 500 ₽ / ч" for managers; empty when unset
	Currency        string // project's own ('' = workspace's)
	TeamCurrency    string
	Currencies      []currencyOption
	Flash           string
	FlashOK         bool
	CSRFToken       string
	Lang            string
	Unbilled        []unbilledView
	CanManage       bool // rates, client and settings are for managers only
	CanPlan         bool // operational project metadata and hour norms
	Client          *clientRef
	ClientOptions   []clientRef
	Budget          budgetView
	// Stages are the estimate broken into steps, against what the work in each
	// window actually took (FIN-40); StagesOn gates the block on a workspace
	// that has invoicing, because a stage is billed.
	Stages            []projectStageRow
	StagesOn          bool
	StagesAmountLabel string
	StagesHoursLabel  string
}

// clientRef is the picker's option shape for linking a project to a card.
type clientRef struct {
	ID   int64
	Name string
}

// budgetView is the money view of a project ceiling.
//
// Every figure here is a measurement of tracked time, never an estimate: the
// product promise is that the registry is what actually happened, and a
// budget read off an estimate would quietly break it.
type budgetView struct {
	// BudgetInput is the ceiling pre-filled in the edit form, blank when
	// unset. Without it the field would render empty and look like the
	// project had no budget even after one was saved.
	BudgetInput string
	HasRate     bool
	HasBudget   bool
	// Percent is the measured share of the ceiling, already clamped at 100
	// for the bar; OverByLabel carries the overflow itself.
	Percent int
	// CurrencySourceLabel names the rule that chose the currency, so a
	// manager can tell "bills in dollars because the client says so" from
	// "because the workspace defaults to dollars".
	CurrencySourceLabel string
	BudgetLabel         string
	SpentLabel          string
	UnbilledLabel       string
	RemainingLabel      string
	Over                bool
	OverByLabel         string
	Currency            string
	// ForecastLabel is what the budget will be once the plan already on the
	// schedule is worked and priced at the hour the project has cost so far:
	// the number that says "over" while there is still time to change the plan.
	ForecastLabel string
	// ForecastOver is true when the plan ahead alone takes the project over
	// its ceiling, and ForecastShare is that forecast as a share of it.
	ForecastOver  bool
	ForecastShare int
}

// projectDetailExtras carries what the detail page needs but the project
// snapshot does not know about: the client directory and the budget read.
type projectDetailExtras struct {
	Client        *clientRef
	ClientOptions []clientRef
	Budget        budgetView
}

func (projectDetailData) isTemplateData()    {}
func (projectDetailData) usesReactApp() bool { return true }

func (p *projectDetailData) setCSRF(t string)   { p.CSRFToken = t }
func (p *projectDetailData) setManage(v bool)   { p.CanManage = v }
func (p *projectDetailData) setLang(l string)   { p.Lang = l }
func (p projectDetailData) T(key string) string { return i18n.T(i18n.Lang(p.Lang), key) }

func (s *Server) buildProjectDetailPage(r *http.Request, snapshot appmodel.ProjectPageSnapshot, extras projectDetailExtras) projectDetailData {
	detail := snapshot.Detail
	p := detail.Project
	now := userNow(r)
	from := now.Add(-30 * 24 * time.Hour)
	activity := detail.Activity
	sessions := make([]sessionView, 0, min(len(activity.Recent), 50))
	for _, item := range activity.Recent {
		view := toSessionView(item.Session, item.Activity, from, now, now, resolveLang(r), durFmtOf(r))
		if len(sessions) < 50 {
			sessions = append(sessions, view)
		}
	}
	totalSeconds := activity.TotalSeconds // all history, tracked time with pauses excluded
	recentSeconds := activity.RecentSeconds
	// A running timer counts as it runs here too, like the timesheet.
	for _, item := range s.runningSessions(r) {
		if item.Activity.ProjectID == p.ID {
			totalSeconds += item.Session.TrackedSecondsInWindow(time.Time{}, now, now)
			recentSeconds += item.Session.TrackedSecondsInWindow(from, now, now)
		}
	}
	attachSessionTags(sessions, snapshot.TagsBySession)
	attachSessionProjects(sessions, snapshot.ProjectsByID)

	estimateLabel, estimateInput, estimatePercent, rateInput := "", "", 0, ""
	if p.EstimateMinutes != nil && *p.EstimateMinutes > 0 {
		estimateLabel = fmtMinutesL(resolveLang(r), *p.EstimateMinutes)
		estimateInput = strconv.Itoa(*p.EstimateMinutes)
		estimatePercent = detail.EstimatePercent
	}
	if p.BillableRateCents != nil && canManage(r) {
		rateInput = formatMoneyInput(resolveLang(r), *p.BillableRateCents)
	}
	data := projectDetailData{
		Title: p.Name, Active: "projects", ReactApp: true,
		Project: projectView{
			ID: p.ID, Slug: p.Slug, Name: p.Name, Color: p.Color,
			Archived: p.Archived, Billable: p.Billable,
		},
		Activities: activityViews(detail.Activities, string(resolveLang(r))), Sessions: sessions,
		Total: fmtDur(r, totalSeconds), MonthTotal: fmtDur(r, recentSeconds),
		Archived: p.Archived, EstimateLabel: estimateLabel, EstimateInput: estimateInput,
		RateInput: rateInput, EstimatePercent: estimatePercent, Currencies: currencyOptions(),
		CanManage: canManage(r), CanPlan: canPlan(r),
	}
	data.Currency = detail.Currency
	if s.teamModules(r)["reports"] && (canReadTeam(r) || (p.LeadUserID > 0 && p.LeadUserID == authenticatedUserID(r))) {
		data.ReportURL = "/reports/run?id=by-day-person&project_id=" + strconv.FormatInt(p.ID, 10)
	}
	if canManage(r) && s.teamModules(r)["invoices"] {
		data.Unbilled = unbilledViewsFrom(snapshot.Unbilled, r)
	}
	data.TeamCurrency = snapshot.TeamCurrency
	data.Client = extras.Client
	data.ClientOptions = extras.ClientOptions
	data.Budget = extras.Budget
	if p.BillableRateCents != nil && canManage(r) {
		// The budget already resolved client → project → workspace currency.
		cur := data.Budget.Currency
		if cur == "" {
			cur = cmp.Or(detail.Currency, data.TeamCurrency)
		}
		lang := resolveLang(r)
		data.RateLabel = moneyL(lang, *p.BillableRateCents, cur) + " / " + i18n.T(lang, "inv.hoursShort")
	}
	if flash := r.URL.Query().Get("flash"); flash != "" {
		data.Flash, data.FlashOK = decodeFlash(flash, resolveLang(r))
	}
	return data
}

// projectPersonRow is one member's plan and tracked time on a project. The
// tracked column is for team readers, as on the schedule.
type projectPersonRow struct {
	Name    string
	Planned string
	Tracked string
}

// memberOption is one team member in a picker: the id is what a form posts.
type memberOption struct {
	ID   int64
	Name string
}

// memberOptions lists the workspace's members for a picker; empty for anyone
// who may not change a project.
func (s *Server) memberOptions(r *http.Request) []memberOption {
	if !canPlan(r) {
		return nil
	}
	members, err := s.services.Teams.Directory.Members(r.Context(), teamID(r))
	if err != nil {
		return nil
	}
	out := make([]memberOption, 0, len(members))
	for _, member := range members {
		name := member.Name
		if name == "" {
			name = member.Email
		}
		out = append(out, memberOption{ID: member.UserID, Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
