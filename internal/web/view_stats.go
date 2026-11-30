package web

import (
	"github.com/aa-blinov/paratrack/internal/timeparse"
)

// statsData feeds stats.html.
type personOpt struct {
	ID       int64
	Name     string
	Selected bool
}

type statsData struct {
	pageData
	Period timeparse.Period
	// The custom range's fields, as on the graph: a custom period keeps its
	// dates across chip and filter links.
	PeriodStartInput string
	PeriodEndInput   string
	Aggregated       []aggRow        // activity-level breakdown
	ByProject        []projectAggRow // project-grouped breakdown (with activities nested)
	Projects         []projectView   // for the project-filter chip row
	ProjectFilter    string          // current ?project=slug value, empty if unfiltered
	People           []personOpt     // managers of a shared workspace: filter by person
	PersonFilter     int64
	// TeamWeek is the workspace's week for managers (PLAN-04); nil for members.
	TeamWeek *teamWeekView
	// Overview is the manager's read of the week: plan against fact per project and load per person (PLAN-05).
	Overview *overviewView
	// MarkWeek is the viewer's own week for marking an overload or idle day (TIME-13).
	MarkWeek *markWeekView
	Sessions []sessionView
	Total    string
	// AmountTotal sums what the priced projects earned in the period, per
	// currency. Unpriced counts the projects the total leaves out, so a
	// short total never reads as a deflated one.
	AmountTotal  string
	Unpriced     int
	UnpricedNote string
	SessionCount int
	// Running timers are not in the totals until they stop; the page says
	// how many run and how much time they hold in this period.
	RunningCount int
	RunningTotal string
	SessionsCut  bool // the log shows only the newest statsLogRows
	MeID         int64
	ShowAllURL   string   // this view with the whole log
	TagFilter    string   // current ?tag= value, empty if unfiltered
	AllTagNames  []string // for the inline-add input autocomplete
	SavedReports []savedReportView
	// Elsewhere names the switcher periods that hold time when the selected
	// one holds none; empty while the period itself has sessions.
	Elsewhere []statsPeriodOption
}

// statsPeriodOption is one switcher period that holds tracked time, with the
// time it holds, so the empty state can offer it instead of leaving the reader
// to hunt through the switcher.
type statsPeriodOption struct {
	Label string // "yesterday", "week", … — a ?period= value
	Count int
	Total string
}

func (statsData) usesReactApp() bool { return true }

type aggRow struct {
	ActivityName string
	Color        string
	Duration     string
	Share        float64
}

// projectAggRow groups the activity-level breakdown under one
// project, so /stats can show "EORA RAG (45%)" with the activities
// nested underneath. Uncategorized activities appear in a single
// row with ProjectID == 0 and an empty Name.
type projectAggRow struct {
	ProjectID   int64
	ProjectName string // empty for "Uncategorized"
	Slug        string
	Color       string
	Duration    string
	Share       float64
	Activities  []aggRow
	// Amount is the money the project's hours come to at the project's own
	// rate; empty when the project has no rate and its hours are unpriced.
	Amount string
}

// graphData feeds graph.html.
type graphData struct {
	pageData
	GraphReact       bool
	Period           timeparse.Period
	PeriodStartInput string
	PeriodEndInput   string
	Chart            ChartData
	ChartJSON        string // pre-serialised JSON for the data-chart attribute
	ProjectFilter    string
	ProjectName      string
	TagFilter        string
	PersonFilter     int64
	PersonName       string
	// Same note as /stats: the chart draws stopped sessions only.
	RunningCount int
	RunningTotal string
}
