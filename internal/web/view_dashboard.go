package web

import (
	"github.com/aa-blinov/paratrack/internal/i18n"
)

// teamsView is the minimal row the workspace switcher dropdown needs:
// team identity, role, and id (for the form post).
type teamsView struct {
	ID   int64
	Name string
	Role string
}

// sessionView is the per-row representation of an active or recent
// session in the dashboard / stats tables.
type sessionView struct {
	ID           int64
	ActivityID   int64
	PersonName   string // whose session (managers' team view)
	ActivityName string
	Color        string
	ProjectID    int64  // 0 if activity has no project
	ProjectName  string // empty if no project
	ProjectColor string // empty if no project
	ProjectSlug  string // empty if no project
	StartISO     string
	// ResumeISO anchors the live clock: the last resume, not the start.
	// Counting from the start double-counted every pause after a resume.
	ResumeISO          string
	Clock              string // H:MM:SS of the full tracked total (running list)
	StartLocal         string
	EndLocal           string
	StartInput         string // value for datetime-local
	EndInput           string
	Duration           string
	DurationSecs       int    // clipped tracked seconds behind Duration — aggregate from this, never parse the label
	DurationInput      string // user-editable representation ("1h 30m")
	AccumulatedSeconds int
	Paused             bool
	// LimitPercent is how much of a limit goal on the activity is used, the
	// fullest of its periods; 0 when the activity has no limit. The browser
	// extension colours its badge by it.
	LimitPercent int
	// Locked: the session's week is approved, so it cannot change; LockNote says why (UI-05).
	Locked   bool
	LockNote string
	Note     string
	Tags     []tagChip // attached tags from the dashboard read snapshot
	Lang     string    // i18n for fragment templates (session-row, active-list)
}

func (sessionView) isTemplateData() {}

// T translates a dictionary key. Fragment templates call {{.T "key"}}.
func (v sessionView) T(key string) string { return i18n.T(i18n.Lang(v.Lang), key) }

// dashboardData feeds dashboard.html.
type dashboardData struct {
	pageData
	Mode           string // selected workspace preset, or custom
	Widgets        map[string]bool
	Activities     []activityView
	OpenTasks      []dashboardTask // open tasks for the start form (TIME-04)
	Workday        workdayView     // the start and end of today's working day (TIME-06)
	Projects       []projectView   // for the project picker on the start form
	ActiveSessions []sessionView
	Recent         []sessionView
	ActiveCount    int
	// Running vs paused: "Активных 3" read wrong when two were paused.
	RunningCount int
	PausedCount  int
	TodayTotal   string
	// Open-timer totals for the current local day. Union is omitted when a
	// legacy timer does not have enough pause history to reconstruct it.
	ActiveSumTotal     string
	ActiveUnionTotal   string
	ActiveOverlapTotal string
	ActiveSumSecs      int
	ActiveUnionSecs    int
	ActiveOverlapSecs  int
	ActiveUnionExact   bool
	// DayNormLabel is the daily norm shown beside today's total ("6 ч").
	DayNormLabel string
	TodaySecs    int // seed for the live-ticking «учтено»
	TopToday     string
	// MonthTotal and MonthAmount are the manager's monthly answer to «сколько
	// отработано и на сколько», separate from payments and outstanding debt.
	MonthTotal        string
	MonthAmount       string
	MonthUnpricedNote string
	// Earned is the money collected this month, formatted with the workspace
	// currency; empty when the month has no payments yet. Owed is what issued
	// invoices still owe: the two lines together answer «сколько заработали и
	// сколько нам должны» without leaving the screen.
	Earned   string
	Owed     string
	Goals    []goalView
	ActiveVM activeListVM // wrapper so active-list can call {{.T}}
	GoalsVM  goalsListVM  // wrapper so goals-list can call {{.T}}

	// How many sections this workspace has open and how many the full set has:
	// the mode line says what the mode means, not just its name.
	SectionsOpen  int
	SectionsTotal int
	// SectionsPersonal: the count is what this person can open, not the team's
	// setting, so the line says «вам открыто».
	SectionsPersonal bool

	HasProject bool
	HasSession bool
	Unbilled   []unbilledView // "not invoiced yet", when there is any
	// UnbilledTotal is what those rows add up to, in the workspace currency:
	// the card that made the reader add 112 000 and 60 000 in their head.
	UnbilledTotal  string
	DefaultProject int64 // user's project for new timers (prefs), 0 = remember the last
}
