package web

import (
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/money"
)

// overviewView is the manager's read of the week on the statistics page (PLAN-05): each
// project's plan against what was tracked on it, and each person's planned load against the
// time they have for clients. Overload and idle follow the schedule's rules.
type overviewView struct {
	// Span names the week the card describes («30 ноя — 6 дек»). The card is a
	// week whatever period the page's filter is on, and without the dates it
	// read as a filtered total that disagreed with the breakdown below it.
	Span     string
	DayNorm  string
	Projects []overviewProject
	People   []overviewPerson
}

type overviewProject struct {
	Name string
	Plan string
	Fact string
	Over bool
}

type overviewPerson struct {
	Name      string
	Planned   string
	Available string
	Tracked   string
	Mark      string
	Over      bool
}

// overviewOf builds the team's week: the plan from the schedule, the fact from the sessions.
func (s *Server) overviewOf(r *http.Request, now time.Time) (*overviewView, error) {
	lang := resolveLang(r)
	today := startOfDay(now)
	start := startOfWeek(r, today)
	days := make([]time.Time, 7)
	for i := range days {
		days[i] = start.AddDate(0, 0, i)
	}
	snapshot, err := s.services.Scheduling.List(r.Context(), appmodel.ScheduleQuery{TeamID: teamID(r), WeekStart: start, Now: now})
	if err != nil {
		return nil, err
	}
	trackedByDay, err := s.services.Scheduling.TrackedSecondsByPersonDay(r.Context(), appmodel.PersonDayQuery{TeamID: teamID(r), Days: days, Now: now})
	if err != nil {
		return nil, err
	}
	fact, err := s.services.Scheduling.TrackedSecondsByProject(r.Context(), appmodel.PersonDayQuery{TeamID: teamID(r), Days: days, Now: now})
	if err != nil {
		return nil, err
	}
	totalTracked := 0
	for _, values := range trackedByDay {
		for _, seconds := range values {
			totalTracked, err = money.AddInt(totalTracked, seconds)
			if err != nil {
				return nil, err
			}
		}
	}
	projectTracked := 0
	for _, seconds := range fact {
		projectTracked, err = money.AddInt(projectTracked, seconds)
		if err != nil {
			return nil, err
		}
	}
	if totalTracked > projectTracked {
		fact[0], err = money.AddInt(fact[0], totalTracked-projectTracked)
		if err != nil {
			return nil, err
		}
		if snapshot.ProjectNames == nil {
			snapshot.ProjectNames = map[int64]string{}
		}
		snapshot.ProjectNames[0] = i18n.T(lang, "dash.uncategorized")
	}
	view := &overviewView{Span: weekSpan(lang, start), DayNorm: fmtDur(r, dayNormSeconds), Projects: []overviewProject{}, People: []overviewPerson{}}
	planned := map[int64]int{}
	for _, row := range snapshot.Rows {
		for projectID, perDay := range row.ByProject {
			for _, minutes := range perDay {
				planned[projectID] += minutes
			}
		}
		trackedSeconds := 0
		for _, seconds := range trackedByDay[row.UserID] {
			trackedSeconds, err = money.AddInt(trackedSeconds, seconds)
			if err != nil {
				return nil, err
			}
		}
		view.People = append(view.People, overviewPerson{
			Name:      row.UserName,
			Planned:   fmtDur(r, row.Total*60),
			Available: fmtDur(r, row.AvailableMinutes*60),
			Tracked:   fmtDur(r, trackedSeconds),
			Mark:      loadMark(lang, row.Total, trackedSeconds/60, row.AvailableMinutes),
			Over:      max(row.Total, trackedSeconds/60) > row.AvailableMinutes,
		})
	}
	sort.SliceStable(view.People, func(i, j int) bool { return view.People[i].Name < view.People[j].Name })
	projectIDs := map[int64]bool{}
	for id := range planned {
		projectIDs[id] = true
	}
	for id := range fact {
		projectIDs[id] = true
	}
	for id := range projectIDs {
		name, ok := snapshot.ProjectNames[id]
		if !ok {
			continue
		}
		seconds := fact[id]
		view.Projects = append(view.Projects, overviewProject{
			Name: name, Plan: fmtDur(r, planned[id]*60), Fact: fmtDur(r, seconds),
			Over: planned[id] > 0 && seconds > planned[id]*60,
		})
	}
	sort.SliceStable(view.Projects, func(i, j int) bool { return view.Projects[i].Name < view.Projects[j].Name })
	return view, nil
}

// loadMark names a person's week in one cell: the share of their available time
// that the plan or the fact takes, and a word when that share leaves the
// middle. A cell that said nothing read as "no data" beside a person at 96 %,
// and one at 100 % got the same empty cell as one at 40 %: a bare word names
// the exception, a percentage names the state.
func loadMark(lang i18n.Lang, planned, tracked, available int) string {
	if available <= 0 {
		return ""
	}
	used := max(planned, tracked)
	share := used * 100 / available
	switch {
	case used > available:
		return fmt.Sprintf("%s, %d%%", i18n.T(lang, "overview.overload"), share)
	case planned > 0 && tracked > 0:
		return fmt.Sprintf(i18n.T(lang, "overview.planFact"), planned*100/available, tracked*100/available)
	case used*2 < available:
		return fmt.Sprintf("%s, %d%%", i18n.T(lang, "overview.idle"), share)
	}
	return fmt.Sprintf("%d%%", share)
}
