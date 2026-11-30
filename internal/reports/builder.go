package reports

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/depcheck"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/money"
	"github.com/aa-blinov/paratrack/internal/reportstats"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

var ErrInvalidReportQuery = errors.New("invalid report query")
var ErrIncompleteBuilderDependencies = errors.New("report builder dependencies are incomplete")

type SessionReader interface {
	ClosedSessions(context.Context, appmodel.ClosedSessionsQuery) ([]appmodel.ActiveSession, error)
	ActiveSessions(context.Context, int64) ([]appmodel.ActiveSession, error)
}

type TagReader interface {
	List(context.Context, appmodel.TagListQuery) ([]model.Tag, error)
	TagsForSessions(context.Context, appmodel.SessionTagsQuery) (map[int64][]model.Tag, error)
}

type TeamReader interface {
	Members(context.Context, int64) ([]model.TeamMember, error)
	// Rates is each member's hourly rate for the client, by user id: a project
	// without a rate of its own is priced by it, as the invoice does.
	Rates(context.Context, int64) (map[int64]int, error)
	Currency(context.Context, int64) (string, error)
	BillingRules(context.Context, int64) (model.BillingRules, error)
}

type ProjectReader interface {
	List(context.Context, appmodel.ProjectCatalogQuery) ([]model.Project, error)
	GetBySlug(context.Context, appmodel.ProjectSlugQuery) (model.Project, error)
	Currencies(context.Context, int64) (map[int64]string, error)
	Summaries(context.Context, appmodel.ProjectSummariesQuery) (map[int64]appmodel.ProjectSummary, error)
}

type SessionDecorationBuilder interface {
	Build(context.Context, appmodel.SessionDecorationRequest) (appmodel.SessionDecorationSnapshot, error)
}

type UserReader interface {
	FindIdentitiesByID(context.Context, []int64) (map[int64]appmodel.UserIdentity, error)
}

// TaskLinkReader tells which activities a task holds (TIME-05).
type TaskLinkReader interface {
	LinkedActivityTasks(ctx context.Context, teamID int64) (map[int64]appmodel.ActivityTask, error)
}

type BuilderDependencies struct {
	Sessions    SessionReader
	Teams       TeamReader
	Projects    ProjectReader
	Users       UserReader
	Tags        TagReader
	Decorations SessionDecorationBuilder
	Tasks       TaskLinkReader
}

type ReportLabels = appmodel.ReportLabels
type BuildQuery = appmodel.ReportBuildQuery

// Builder coordinates report reads and applies the shared aggregation rules.
type Builder struct {
	sessions    SessionReader
	teams       TeamReader
	projects    ProjectReader
	users       UserReader
	tags        TagReader
	decorations SessionDecorationBuilder
	tasks       TaskLinkReader
}

func NewBuilder(deps BuilderDependencies) (*Builder, error) {
	missing := []struct {
		name string
		port any
	}{
		{"sessions", deps.Sessions}, {"teams", deps.Teams},
		{"projects", deps.Projects}, {"users", deps.Users}, {"tags", deps.Tags}, {"session decorations", deps.Decorations},
		{"tasks", deps.Tasks},
	}
	for _, dependency := range missing {
		if depcheck.IsNil(dependency.port) {
			return nil, fmt.Errorf("%w: %s", ErrIncompleteBuilderDependencies, dependency.name)
		}
	}
	return &Builder{
		sessions: deps.Sessions, teams: deps.Teams,
		projects: deps.Projects, users: deps.Users, tags: deps.Tags, decorations: deps.Decorations,
		tasks: deps.Tasks,
	}, nil
}

type StatsQuery = appmodel.ReportStatsQuery
type StatsResult = appmodel.ReportStatsResult
type GraphQuery = appmodel.ReportGraphQuery
type GraphResult = appmodel.ReportGraphResult

// BuildGraphSessions applies report filters before the HTTP adapter builds its chart view.
func (b *Builder) BuildGraph(ctx context.Context, query GraphQuery) (GraphResult, error) {
	if query.TeamID <= 0 || query.From.IsZero() || !query.To.After(query.From) || query.Now.IsZero() {
		return GraphResult{}, ErrInvalidReportQuery
	}
	ctx, personFilter, personName, err := b.resolvePersonScope(ctx, query.TeamID, query.PersonID)
	if err != nil {
		return GraphResult{}, fmt.Errorf("resolve graph person scope: %w", err)
	}
	project, sessions, err := b.loadProjectSessions(ctx, query.TeamID, query.From, query.To, query.ProjectSlug)
	if err != nil {
		return GraphResult{}, fmt.Errorf("load graph sessions: %w", err)
	}
	filtered := sessions
	if query.Tag != "" {
		ids := make([]int64, 0, len(sessions))
		for _, session := range sessions {
			ids = append(ids, session.Session.ID)
		}
		tagsBySession, err := b.tags.TagsForSessions(ctx, appmodel.SessionTagsQuery{TeamID: query.TeamID, SessionIDs: ids})
		if err != nil {
			return GraphResult{}, fmt.Errorf("load graph session tags: %w", err)
		}
		filtered = make([]appmodel.ActiveSession, 0, len(sessions))
		for _, session := range sessions {
			for _, tag := range tagsBySession[session.Session.ID] {
				if tag.Name == query.Tag {
					filtered = append(filtered, session)
					break
				}
			}
		}
	}
	graph, err := reportstats.HourlyGraph(filtered, query.From, query.To, query.Now)
	if err != nil {
		return GraphResult{}, fmt.Errorf("aggregate hourly graph: %w", err)
	}
	return GraphResult{Project: project, Graph: graph, PersonFilter: personFilter, PersonName: personName}, nil
}

// BuildStats loads and filters the stats read model before calculating totals.
// Returned sessions have positive tracked time in the requested window.
func (b *Builder) BuildStats(ctx context.Context, query StatsQuery) (StatsResult, error) {
	if query.TeamID <= 0 || query.From.IsZero() || !query.To.After(query.From) || query.Now.IsZero() {
		return StatsResult{}, ErrInvalidReportQuery
	}
	ctx, personFilter, members, err := b.loadPersonScope(ctx, query.TeamID, query.PersonID, query.IncludePeople)
	if err != nil {
		return StatsResult{}, fmt.Errorf("resolve stats person scope: %w", err)
	}
	people := make([]appmodel.ReportPersonOption, 0, len(members))
	for _, member := range members {
		name := member.Name
		if name == "" {
			name = member.Email
		}
		if name != "" {
			people = append(people, appmodel.ReportPersonOption{UserID: member.UserID, Name: name, Selected: member.UserID == personFilter})
		}
	}
	project, sessions, err := b.loadProjectSessions(ctx, query.TeamID, query.From, query.To, query.ProjectSlug)
	if err != nil {
		return StatsResult{}, fmt.Errorf("load stats sessions: %w", err)
	}
	projects, err := b.projects.List(ctx, appmodel.ProjectCatalogQuery{TeamID: query.TeamID})
	if err != nil {
		return StatsResult{}, fmt.Errorf("load stats projects: %w", err)
	}
	projectByID := make(map[int64]model.Project, len(projects))
	for _, project := range projects {
		projectByID[project.ID] = project
	}
	tags, err := b.tags.List(ctx, appmodel.TagListQuery{TeamID: query.TeamID})
	if err != nil {
		return StatsResult{}, fmt.Errorf("load stats tags: %w", err)
	}
	ids := make([]int64, 0, len(sessions))
	visible := sessions[:0]
	for _, session := range sessions {
		if session.Session.TrackedSecondsInWindow(query.From, query.To, query.Now) <= 0 {
			continue
		}
		visible = append(visible, session)
		ids = append(ids, session.Session.ID)
	}
	sessions = visible
	tagsBySession, err := b.tags.TagsForSessions(ctx, appmodel.SessionTagsQuery{TeamID: query.TeamID, SessionIDs: ids})
	if err != nil {
		return StatsResult{}, fmt.Errorf("load stats session tags: %w", err)
	}
	if query.Tag != "" {
		filtered := sessions[:0]
		for _, session := range sessions {
			for _, tag := range tagsBySession[session.Session.ID] {
				if tag.Name == query.Tag {
					filtered = append(filtered, session)
					break
				}
			}
		}
		sessions = filtered
	}
	decorations, err := b.decorations.Build(ctx, appmodel.SessionDecorationRequest{
		TeamID: query.TeamID, Sessions: sessions, IncludeProjects: true,
	})
	if err != nil {
		return StatsResult{}, fmt.Errorf("build stats session decorations: %w", err)
	}
	summary, err := SummarizeStats(sessions, projectByID, query.From, query.To, query.Now, query.Uncategorized)
	if err != nil {
		return StatsResult{}, fmt.Errorf("summarize stats: %w", err)
	}
	if !query.SkipMoney {
		if err := b.priceStats(ctx, query.TeamID, &summary); err != nil {
			return StatsResult{}, err
		}
	}
	// The log lists stopped sessions only: a running one has no end to edit
	// and is stopped from the dashboard. Its time is in the summary above.
	stopped := make([]appmodel.ActiveSession, 0, len(sessions))
	for _, session := range sessions {
		if session.Session.EndAt != nil {
			stopped = append(stopped, session)
		}
	}
	return StatsResult{Sessions: stopped, TagsBySession: tagsBySession, ProjectsByID: decorations.ProjectsByID, People: people, PersonFilter: personFilter, Projects: projects, Project: project, Tags: tags,
		Summary: summary}, nil
}

func (b *Builder) resolvePersonScope(ctx context.Context, teamID, requestedID int64) (context.Context, int64, string, error) {
	ctx, selectedID, members, err := b.loadPersonScope(ctx, teamID, requestedID, false)
	if err != nil || selectedID == 0 {
		return ctx, selectedID, "", err
	}
	for _, member := range members {
		if member.UserID == selectedID {
			if member.Name != "" {
				return ctx, selectedID, member.Name, nil
			}
			return ctx, selectedID, member.Email, nil
		}
	}
	return ctx, 0, "", nil
}

func (b *Builder) loadPersonScope(ctx context.Context, teamID, requestedID int64, includePeople bool) (context.Context, int64, []model.TeamMember, error) {
	if requestedID <= 0 && !includePeople {
		return ctx, 0, nil, nil
	}
	members, err := b.teams.Members(ctx, teamID)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("list workspace members: %w", err)
	}
	for _, member := range members {
		if requestedID <= 0 || member.UserID != requestedID {
			continue
		}
		if member.Name == "" && member.Email == "" {
			return ctx, 0, members, nil
		}
		return requestctx.WithScope(ctx, member.UserID), member.UserID, members, nil
	}
	return ctx, 0, members, nil
}

// loadProjectSessions resolves an optional slug and applies its workspace
// scope before either stats or graph presentation adds its own filters.
// Running timers come too: the totals count time as it runs, like the
// timesheet and the dashboard, so one day reads the same on every screen.
func (b *Builder) loadProjectSessions(ctx context.Context, teamID int64, from, to time.Time, slug string) (model.Project, []appmodel.ActiveSession, error) {
	project, err := b.resolveProjectSlug(ctx, teamID, slug)
	if err != nil {
		return model.Project{}, nil, err
	}
	var sessions []appmodel.ActiveSession
	query := appmodel.ClosedSessionsQuery{TeamID: teamID, Start: from, End: to}
	if project.ID > 0 {
		query.ProjectID = &project.ID
	}
	sessions, err = b.sessions.ClosedSessions(ctx, query)
	if err != nil {
		return project, nil, err
	}
	running, err := b.sessions.ActiveSessions(ctx, teamID)
	if err != nil {
		return project, nil, fmt.Errorf("load running sessions: %w", err)
	}
	for _, item := range running {
		if project.ID == 0 || item.Activity.ProjectID == project.ID {
			sessions = append(sessions, item)
		}
	}
	return project, sessions, nil
}

func (b *Builder) resolveProjectSlug(ctx context.Context, teamID int64, slug string) (model.Project, error) {
	if slug == "" {
		return model.Project{}, nil
	}
	project, err := b.projects.GetBySlug(ctx, appmodel.ProjectSlugQuery{TeamID: teamID, Slug: slug})
	if errors.Is(err, model.ErrNotFound) {
		return model.Project{}, nil
	}
	if err != nil {
		return model.Project{}, fmt.Errorf("resolve report project: %w", err)
	}
	return project, nil
}

func (b *Builder) Build(ctx context.Context, query BuildQuery) (AggregateResult, error) {
	if query.TeamID <= 0 || query.From.IsZero() || !query.To.After(query.From) || query.Now.IsZero() || !query.GroupBy.Valid() {
		return AggregateResult{}, ErrInvalidReportQuery
	}
	sessions, err := b.sessions.ClosedSessions(ctx, appmodel.ClosedSessionsQuery{TeamID: query.TeamID, Start: query.From, End: query.To})
	if err != nil {
		return AggregateResult{}, fmt.Errorf("load report sessions: %w", err)
	}
	// Running timers come too, the same as the stats and graph paths: the
	// totals count time as it runs, so one day reads the same on every
	// screen. The window clips what the running session contributes.
	running, err := b.sessions.ActiveSessions(ctx, query.TeamID)
	if err != nil {
		return AggregateResult{}, fmt.Errorf("load report running sessions: %w", err)
	}
	sessions = append(sessions, running...)
	linked, err := b.tasks.LinkedActivityTasks(ctx, query.TeamID)
	if err != nil {
		return AggregateResult{}, fmt.Errorf("load report task links: %w", err)
	}
	billable := query.Billable && !query.SkipMoney
	teamCurrency := ""
	if !query.SkipMoney {
		teamCurrency, err = b.teams.Currency(ctx, query.TeamID)
		if err != nil {
			return AggregateResult{}, fmt.Errorf("load report currency: %w", err)
		}
	}
	var roundSeconds func(int) int
	if billable {
		// The same rounding rule the invoices use, so a billable report and an
		// invoice for the same time agree.
		rules, err := b.teams.BillingRules(ctx, query.TeamID)
		if err != nil {
			return AggregateResult{}, fmt.Errorf("load report billing rules: %w", err)
		}
		roundSeconds = func(seconds int) int {
			return money.RoundBilledSeconds(seconds, rules.RoundMinutes, rules.RoundMode)
		}
	}
	projects, err := b.projects.List(ctx, appmodel.ProjectCatalogQuery{TeamID: query.TeamID, IncludeArchived: true})
	if err != nil {
		return AggregateResult{}, fmt.Errorf("load report projects: %w", err)
	}
	projectByID := make(map[int64]model.Project, len(projects))
	for _, project := range projects {
		projectByID[project.ID] = project
	}
	if query.ProjectID > 0 || query.ClientID > 0 {
		kept := sessions[:0]
		for _, session := range sessions {
			project, ok := projectByID[session.Activity.ProjectID]
			if query.ProjectID > 0 && session.Activity.ProjectID != query.ProjectID {
				continue
			}
			if query.ClientID > 0 && (!ok || project.ClientID != query.ClientID) {
				continue
			}
			kept = append(kept, session)
		}
		sessions = kept
	}
	unlinkedSeconds := 0
	for _, session := range sessions {
		if _, ok := linked[session.Activity.ID]; !ok {
			unlinkedSeconds += session.Session.TrackedSecondsInWindow(query.From, query.To, query.Now)
		}
	}
	projectCurrencies := map[int64]string{}
	if !query.SkipMoney {
		projectCurrencies, err = b.projects.Currencies(ctx, query.TeamID)
		if err != nil {
			return AggregateResult{}, fmt.Errorf("load report project currencies: %w", err)
		}
	}
	memberRates := map[int64]int{}
	if billable {
		memberRates, err = b.teams.Rates(ctx, query.TeamID)
		if err != nil {
			return AggregateResult{}, fmt.Errorf("load report member rates: %w", err)
		}
	}
	userNames := make(map[int64]string)
	if query.GroupBy == appmodel.ReportGroupUser || query.GroupBy == appmodel.ReportGroupDayPerson {
		members, err := b.teams.Members(ctx, query.TeamID)
		if err != nil {
			return AggregateResult{}, fmt.Errorf("load report members: %w", err)
		}
		for _, member := range members {
			userNames[member.UserID] = member.Name
			if member.Name == "" {
				userNames[member.UserID] = member.Email
			}
		}
		var formerIDs []int64
		for _, session := range sessions {
			userID := session.Session.UserID
			if userID <= 0 {
				continue
			}
			if _, ok := userNames[userID]; ok {
				continue
			}
			userNames[userID] = query.Labels.FormerMember
			formerIDs = append(formerIDs, userID)
		}
		formerUsers, err := b.users.FindIdentitiesByID(ctx, formerIDs)
		if err != nil {
			return AggregateResult{}, fmt.Errorf("load former report members: %w", err)
		}
		for userID, user := range formerUsers {
			userNames[userID] = user.Name + " (" + query.Labels.FormerMember + ")"
		}
	}
	titles := make(map[int64]string, len(linked))
	for activityID, task := range linked {
		titles[activityID] = task.Title
	}
	result, err := Aggregate(AggregateInput{
		Sessions: sessions, Projects: projectByID, ProjectCurrencies: projectCurrencies, ActivityTasks: titles,
		UserNames: userNames, TeamCurrency: teamCurrency, MemberRates: memberRates,
		Uncategorized: query.Labels.Uncategorized, UnassignedUser: query.Labels.Unassigned,
		GroupBy: query.GroupBy, Billable: billable, RoundSeconds: roundSeconds,
		From: query.From, To: query.To, Now: query.Now, Location: query.Location,
	})
	if err != nil {
		return AggregateResult{}, fmt.Errorf("aggregate report: %w", err)
	}
	result.UnlinkedSeconds = unlinkedSeconds
	return result, nil
}

// BuildExport loads, decorates and filters the closed session rows used by
// CSV export. Project names are fetched in one scoped batch for all sessions.
func (b *Builder) BuildExport(ctx context.Context, query appmodel.ExportBuildQuery) (appmodel.ExportSnapshot, error) {
	if query.TeamID <= 0 || query.Start.IsZero() || !query.End.After(query.Start) || query.Now.IsZero() {
		return appmodel.ExportSnapshot{}, ErrInvalidReportQuery
	}
	sessions, err := b.sessions.ClosedSessions(ctx, appmodel.ClosedSessionsQuery{TeamID: query.TeamID, Start: query.Start, End: query.End})
	if err != nil {
		return appmodel.ExportSnapshot{}, fmt.Errorf("load export sessions: %w", err)
	}
	visible := make([]appmodel.ActiveSession, 0, len(sessions))
	projectIDs := make([]int64, 0)
	seenProjects := make(map[int64]struct{})
	for _, session := range sessions {
		if (query.HasFrom && session.Session.StartAt.Before(query.Start)) ||
			(query.HasTo && !session.Session.StartAt.Before(query.End)) {
			continue
		}
		visible = append(visible, session)
		projectID := session.Activity.ProjectID
		if projectID <= 0 {
			continue
		}
		if _, seen := seenProjects[projectID]; seen {
			continue
		}
		seenProjects[projectID] = struct{}{}
		projectIDs = append(projectIDs, projectID)
	}
	projectNames := make(map[int64]appmodel.ProjectSummary)
	if len(projectIDs) > 0 {
		projectNames, err = b.projects.Summaries(ctx, appmodel.ProjectSummariesQuery{TeamID: query.TeamID, ProjectIDs: projectIDs})
		if err != nil {
			return appmodel.ExportSnapshot{}, fmt.Errorf("load export project names: %w", err)
		}
	}
	rows := make([]appmodel.ExportRow, 0, len(visible))
	for _, session := range visible {
		row := appmodel.ExportRow{
			SessionID: session.Session.ID, ActivityName: session.Activity.Name,
			ProjectName: projectNames[session.Activity.ProjectID].Name,
			StartAt:     session.Session.StartAt,
		}
		if session.Session.EndAt != nil {
			end := *session.Session.EndAt
			row.EndAt = &end
			row.DurationSeconds = session.Session.DurationSeconds(query.Now)
		}
		if session.Session.Note != nil {
			row.Note = *session.Session.Note
		}
		rows = append(rows, row)
	}
	return appmodel.ExportSnapshot{Rows: rows}, nil
}

// priceStats prices the summarized hours at each project's own rate, with the
// workspace rounding rule, so the stats screen can answer "what is this worth"
// the same way an invoice for the same hours would. A failed read is an error:
// a report that silently cost every hour nothing would be read as free work.
func (b *Builder) priceStats(ctx context.Context, teamID int64, summary *reportstats.StatsSummary) error {
	// A builder assembled without the team port cannot read a rate or a
	// rounding rule. That is a partial builder, not a workspace without rates,
	// so the hours stay unpriced instead of crashing the page.
	if b.projects == nil || b.teams == nil {
		return nil
	}
	projects, err := b.projects.List(ctx, appmodel.ProjectCatalogQuery{TeamID: teamID, IncludeArchived: true})
	if err != nil {
		return fmt.Errorf("load stats pricing projects: %w", err)
	}
	projectByID := make(map[int64]model.Project, len(projects))
	for _, project := range projects {
		projectByID[project.ID] = project
	}
	currencies, err := b.projects.Currencies(ctx, teamID)
	if err != nil {
		return fmt.Errorf("load stats project currencies: %w", err)
	}
	teamCurrency, err := b.teams.Currency(ctx, teamID)
	if err != nil {
		return fmt.Errorf("load stats currency: %w", err)
	}
	rules, err := b.teams.BillingRules(ctx, teamID)
	if err != nil {
		return fmt.Errorf("load stats billing rules: %w", err)
	}
	roundSeconds := func(seconds int) int {
		return money.RoundBilledSeconds(seconds, rules.RoundMinutes, rules.RoundMode)
	}
	if err := reportstats.PriceProjects(summary, projectByID, currencies, teamCurrency, roundSeconds); err != nil {
		return fmt.Errorf("price stats: %w", err)
	}
	return nil
}
