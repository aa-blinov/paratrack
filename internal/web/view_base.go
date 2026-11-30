package web

import (
	"html/template"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
)

// pageData is the common envelope every HTML page needs: title for the
// <title> tag, the nav-highlight flag, and a pre-rendered content
// fragment that base.html drops into the layout.
//
// Why pre-rendered: Go html/template does not allow `{{template .X .}}`
// with a dynamic name, so we render the page-specific block into a
// buffer first and pass the safe HTML into the layout.
type pageData struct {
	AppVersion    string // stamped at build time, shown in the footer
	Title         string
	Active        string
	User          *userView       // nil for /login, /register
	Team          *teamView       // current team (personal or shared)
	UserTeams     []teamsView     // every team the user belongs to (workspace switcher)
	RequestPath   string          // current URL path; used as next= after a switch
	CSRFToken     string          // echoed into form hidden fields
	Lang          string          // "en" | "ru" — resolved from cookie / Accept-Language
	CanManage     bool            // owner/admin: money and settings are shown
	CanPlan       bool            // owner/admin/project manager: operational writes
	CanReadTeam   bool            // owner/admin/project manager: team time and people
	Mods          map[string]bool // sections this workspace uses (modules.go)
	DurFmt        string          // user's duration format, for the JS clocks
	ReactApp      bool            // render page content from the React application
	ReactPayload  template.HTML   // JSON bootstrap data for the React application
	Tabs          []navItem       // phone tab bar (prefs)
	hiddenWidgets []string
}

func (pageData) isTemplateData() {}

func (p pageData) usesReactApp() bool { return p.ReactApp }

// userView exposes only fields used by the shared HTML layout.
type userView struct {
	ID    int64
	Email string
	Name  string
}

// teamView exposes only fields used by the shared HTML layout.
type teamView struct {
	ID        int64
	Name      string
	CreatedAt time.Time
}

// reactShellData is the deliberately small server-to-browser contract for
// the shared React application chrome.
type reactShellData struct {
	AppVersion  string          `json:"appVersion"`
	Title       string          `json:"title"`
	Active      string          `json:"active"`
	User        *shellUserView  `json:"user"`
	Team        *shellTeamView  `json:"team"`
	UserTeams   []shellTeamUser `json:"userTeams"`
	RequestPath string          `json:"requestPath"`
	CSRFToken   string          `json:"csrfToken"`
	Lang        string          `json:"lang"`
	CanManage   bool            `json:"canManage"`
	CanPlan     bool            `json:"canPlan"`
	CanReadTeam bool            `json:"canReadTeam"`
	// CanReadFinance opens the invoices, payouts and reports to an accountant.
	CanReadFinance bool            `json:"canReadFinance"`
	Mods           map[string]bool `json:"mods"`
	Tabs           []shellNavItem  `json:"tabs"`
}

type shellUserView struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

type shellTeamView struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type shellTeamUser struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type shellNavItem struct {
	Key   string `json:"key"`
	Href  string `json:"href"`
	Icon  string `json:"icon"`
	Label string `json:"label"`
}

// projectView contains presentation-safe project fields used by HTML pages.
// Billing rates stay in page-specific formatted fields and never enter the
// shared template data graph.
type projectView struct {
	ID       int64
	Slug     string
	Name     string
	Color    string
	Archived bool
	Billable bool
	// LeadUserID is the member who leads the project (0 = none).
	LeadUserID int64
}

func projectViews(projects []model.Project) []projectView {
	views := make([]projectView, 0, len(projects))
	for _, project := range projects {
		views = append(views, projectView{
			ID: project.ID, Slug: project.Slug, Name: project.Name,
			Color: project.Color, Archived: project.Archived, Billable: project.Billable, LeadUserID: project.LeadUserID,
		})
	}
	return views
}

// activityView contains only fields rendered by HTML pages.
type activityView struct {
	ID        int64
	Name      string
	Color     string
	ProjectID int64
	Archived  bool
	Lang      string
}

func activityViews(activities []model.Activity, lang string) []activityView {
	views := make([]activityView, 0, len(activities))
	for _, activity := range activities {
		views = append(views, activityView{
			ID: activity.ID, Name: activity.Name, ProjectID: activity.ProjectID,
			Color:    activityMark(activity.Color, activity.Name),
			Archived: activity.Archived, Lang: lang,
		})
	}
	return views
}

func (v activityView) T(key string) string { return i18n.T(i18n.Lang(v.Lang), key) }

type savedReportView struct {
	ID          int64
	Name        string
	Period      string
	ProjectSlug string
	Tag         string
	CreatedBy   int64
}

func savedReportViews(reports []model.SavedReport) []savedReportView {
	views := make([]savedReportView, 0, len(reports))
	for _, report := range reports {
		views = append(views, savedReportView{
			ID: report.ID, Name: report.Name, Period: report.Period,
			ProjectSlug: report.ProjectSlug, Tag: report.Tag, CreatedBy: report.CreatedBy,
		})
	}
	return views
}

func (p *pageData) setManage(v bool) { p.CanManage = v }

func (p *pageData) setPlan(v bool) { p.CanPlan = v }

func (p *pageData) setModules(m map[string]bool) { p.Mods = m }

func (p *pageData) setWidgets(hidden []string) { p.hiddenWidgets = hidden }

type widgetsCarrier interface{ setWidgets([]string) }

// On reports whether a section is switched on ({{if .On "invoices"}}).
// No set yet (logged-out pages) means on.
func (p pageData) On(key string) bool { return p.Mods == nil || p.Mods[key] }

// Widget reports whether a dashboard block is shown (user prefs).
func (p pageData) Widget(key string) bool { return !has(p.hiddenWidgets, key) }

type modulesCarrier interface{ setModules(map[string]bool) }

// manageCarrier is a page that hides money/settings from members.
type manageCarrier interface{ setManage(bool) }

// T translates a dictionary key for the page's language. Called from
// templates as {{.T "nav.dashboard"}}; inside {{range}} use {{$.T …}}.
func (p pageData) T(key string) string { return i18n.T(i18n.Lang(p.Lang), key) }

// LangName is the uppercase switcher label ("EN" / "RU").
func (p pageData) LangName() string { return strings.ToUpper(p.Lang) }

func (p *pageData) setCSRF(t string) { p.CSRFToken = t }

func (p *pageData) setLang(l string) { p.Lang = l }

// pageMeta is implemented by every page view-model so render() can
// pull Title/Active without a closed type switch.
type pageMeta interface {
	pageInfo() (title, active string)
}

func (p pageData) pageInfo() (string, string) { return p.Title, p.Active }
