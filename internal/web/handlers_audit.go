package web

import (
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/timeparse"
)

// The journal widens one window instead of stepping through pages, so a link
// from a notification reopens everything the reader had already scrolled past.
// The window stops below auditWindowMax because the handler asks for one row
// past it to learn whether the log was cut, and the store refuses more than 500.
const (
	auditWindowRows = 100
	auditWindowStep = 100
	auditWindowMax  = 400
	// auditOptionRows bounds the unfiltered read that builds the action
	// choices, so the list of actions does not shrink when another filter
	// narrows the events on screen.
	auditOptionRows = 500
)

func (s *Server) handleAuditPage(w http.ResponseWriter, r *http.Request) {
	team := teamID(r)
	// The action choices come from the unfiltered trail: deriving them from the
	// filtered rows would make every other action unreachable without a reset.
	trail, err := s.services.AuditLog.List(r.Context(), appmodel.AuditListQuery{TeamID: team, Limit: auditOptionRows})
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	members, err := s.services.Teams.Directory.Members(r.Context(), team)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	// The filter offers everyone who left a row, former members included: their
	// accounts outlive the membership, so the journal can still name them. Current
	// members come first.
	actorIDs, err := s.services.AuditLog.Actors(r.Context(), team)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	ids := make([]int64, 0, len(members)+len(actorIDs))
	for _, member := range members {
		ids = append(ids, member.UserID)
	}
	ids = append(ids, actorIDs...)
	names, err := s.services.AuditLog.Labels(r.Context(), ids)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	people := make([]auditPerson, 0, len(ids))
	listed := make(map[int64]bool, len(ids))
	for _, id := range ids {
		label, named := names[id]
		if !named || listed[id] {
			continue
		}
		listed[id] = true
		people = append(people, auditPerson{ID: id, Name: label})
	}
	actions := auditActionCodes(trail)
	filters := requestedAuditFilters(r, userNow(r), people, actions)
	list, err := s.services.AuditLog.List(r.Context(), appmodel.AuditListQuery{
		TeamID: team, From: filters.from, To: filters.to,
		UserID: filters.userID, Action: filters.action, Limit: filters.window + 1,
	})
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	cut := len(list) > filters.window
	if cut {
		list = list[:filters.window]
	}
	// A role change names the member it was made for, who may have left since;
	// the name comes from the accounts, not from the current members.
	roleNames, err := s.services.AuditLog.Labels(r.Context(), auditRoleTargets(list))
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	for id, label := range roleNames {
		names[id] = label
	}
	// A restore row names the workspace it restored; the row lives in that workspace's
	// trail, so the name is the workspace's own.
	teamName := ""
	if workspace, err := s.services.Teams.Directory.FindByID(r.Context(), team); err == nil {
		teamName = workspace.Name
	}
	lang := string(resolveLang(r))
	// An empty list must reach the page as an empty array: "nothing matched"
	// is a state the filter screen has to render, not a missing field.
	data := auditPage{pageData: pageData{Title: "Audit log", Active: "settings-audit", Lang: lang, ReactApp: true}, AuditReact: true, Items: []auditRow{}}
	for _, e := range list {
		target, detail := auditRowTexts(resolveLang(r), e, names, team, teamName)
		data.Items = append(data.Items, auditRow{
			Time: e.CreatedAt.Format("2006-01-02 15:04"), Action: e.Action,
			Actor: names[e.UserID], Target: target, Detail: detail, IP: e.IP,
		})
	}
	data.From, data.To, data.UserID, data.Action = filters.fromRaw, filters.toRaw, filters.userID, filters.action
	data.People, data.Actions, data.Window = people, actions, filters.window
	data.Filtered = data.From != "" || data.To != "" || data.UserID > 0 || data.Action != ""
	data.EmptyFiltered = data.Filtered && len(data.Items) == 0
	if cut && filters.window < auditWindowMax {
		wider := filters.values()
		wider.Set("size", strconv.Itoa(filters.window+auditWindowStep))
		data.MoreURL = auditPath(wider)
	}
	s.renderPageForRequest(w, r, "Audit log", "settings-audit", &data)
}

// auditFilters is the filter state of one journal view. It is read from the
// address so that a shared link reopens the same list, and every field is
// echoed back into the controls that produced it.
type auditFilters struct {
	from    time.Time
	to      time.Time
	fromRaw string
	toRaw   string
	userID  int64
	action  string
	window  int
}

// requestedAuditFilters reads the filter state out of the address. Choices the
// log or the workspace does not contain are dropped instead of being shown as
// active filters that can never match — the treatment an unknown project slug
// already gets on the stats screen.
func requestedAuditFilters(r *http.Request, now time.Time, people []auditPerson, actions []string) auditFilters {
	query := r.URL.Query()
	filters := auditFilters{window: auditWindow(query.Get("size"))}
	if raw := strings.TrimSpace(query.Get("from")); raw != "" {
		if start, err := timeparse.ParseDateTime(raw, now); err == nil {
			filters.from, filters.fromRaw = start, raw
		}
	}
	if raw := strings.TrimSpace(query.Get("to")); raw != "" {
		// A bare date covers its whole day, so the bound is the next midnight.
		if end, err := timeparse.ParseDateTime(raw, now); err == nil {
			filters.to, filters.toRaw = end.AddDate(0, 0, 1), raw
		}
	}
	if !filters.from.IsZero() && !filters.to.IsZero() && !filters.to.After(filters.from) {
		// An inverted range would hide every event; read it as no period at all.
		filters.from, filters.to, filters.fromRaw, filters.toRaw = time.Time{}, time.Time{}, "", ""
	}
	for _, person := range people {
		if strconv.FormatInt(person.ID, 10) == strings.TrimSpace(query.Get("user")) {
			filters.userID = person.ID
		}
	}
	// The control is named "event", not "action": a form control named after an
	// HTMLFormElement property shadows it, and the browser would submit the form
	// to the control instead of the journal.
	if action := strings.TrimSpace(query.Get("event")); auditActionKnown(actions, action) {
		filters.action = action
	}
	return filters
}

// auditWindow rounds a requested ?size= down to a whole step, so the address
// says exactly how many rows the screen shows.
func auditWindow(size string) int {
	rows, err := strconv.Atoi(strings.TrimSpace(size))
	if err != nil || rows <= auditWindowRows {
		return auditWindowRows
	}
	if rows >= auditWindowMax {
		return auditWindowMax
	}
	return rows / auditWindowStep * auditWindowStep
}

// auditActionCodes lists the action types the workspace has actually recorded,
// alphabetically, so the filter offers codes instead of a free-text guess.
func auditActionCodes(trail []model.AuditEntry) []string {
	seen := make(map[string]bool, len(trail))
	codes := make([]string, 0, len(trail))
	for _, entry := range trail {
		if entry.Action == "" || seen[entry.Action] {
			continue
		}
		seen[entry.Action] = true
		codes = append(codes, entry.Action)
	}
	sort.Strings(codes)
	return codes
}

// values renders the filters that are actually in effect, so every link this
// page generates carries the state the screen shows. A hand-edited address that
// resolved to "no filter" must not leak its rejected junk into the next link.
func (f auditFilters) values() url.Values {
	values := url.Values{}
	if f.fromRaw != "" {
		values.Set("from", f.fromRaw)
	}
	if f.toRaw != "" {
		values.Set("to", f.toRaw)
	}
	if f.userID > 0 {
		values.Set("user", strconv.FormatInt(f.userID, 10))
	}
	if f.action != "" {
		values.Set("event", f.action)
	}
	if f.window != auditWindowRows {
		values.Set("size", strconv.Itoa(f.window))
	}
	return values
}

// auditPath is the journal address for a set of filter parameters.
func auditPath(values url.Values) string {
	if len(values) == 0 {
		return "/settings/audit"
	}
	return "/settings/audit?" + values.Encode()
}

// auditActionKnown reports whether the workspace has recorded an action code,
// so a hand-edited link cannot put the filter into a state nothing matches.
func auditActionKnown(actions []string, want string) bool {
	if want == "" {
		return false
	}
	for _, action := range actions {
		if action == want {
			return true
		}
	}
	return false
}

type auditRow struct {
	Time   string
	Action string
	Actor  string
	Target string
	Detail string
	IP     string
}

// auditPerson is one actor choice of the filter.
type auditPerson struct {
	ID   int64
	Name string
}

type auditPage struct {
	pageData
	AuditReact bool
	Items      []auditRow
	Flash      string
	FlashOK    bool

	// Filter state, echoed into the controls so the current view reads without
	// relying on colour.
	From    string
	To      string
	UserID  int64
	Action  string
	People  []auditPerson
	Actions []string
	// Window is how many rows this view asked for; MoreURL widens it.
	Window        int
	MoreURL       string
	Filtered      bool // a filter is narrowing the trail
	EmptyFiltered bool // filters are on, but nothing matched them
}

func (p *auditPage) setCSRF(t string) { p.pageData.setCSRF(t) }

// auditExportRows bounds the journal download: the store refuses more than 500
// rows in one read, and a file nobody can load is not an audit trail.
const auditExportRows = 500

// handleAuditExportCSV is the journal as a file, under the same filters as the
// screen: what an auditor, a works council or a customer's procurement asks for
// when they cannot be given a login (ADM-24). The words are the ones the screen
// shows, so the file and the page cannot disagree.
func (s *Server) handleAuditExportCSV(w http.ResponseWriter, r *http.Request) {
	team := teamID(r)
	trail, err := s.services.AuditLog.List(r.Context(), appmodel.AuditListQuery{TeamID: team, Limit: auditOptionRows})
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	members, err := s.services.Teams.Directory.Members(r.Context(), team)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	actorIDs, err := s.services.AuditLog.Actors(r.Context(), team)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	ids := make([]int64, 0, len(members)+len(actorIDs))
	for _, member := range members {
		ids = append(ids, member.UserID)
	}
	ids = append(ids, actorIDs...)
	names, err := s.services.AuditLog.Labels(r.Context(), ids)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	people := make([]auditPerson, 0, len(ids))
	listed := make(map[int64]bool, len(ids))
	for _, id := range ids {
		label, named := names[id]
		if !named || listed[id] {
			continue
		}
		listed[id] = true
		people = append(people, auditPerson{ID: id, Name: label})
	}
	filters := requestedAuditFilters(r, userNow(r), people, auditActionCodes(trail))
	list, err := s.services.AuditLog.List(r.Context(), appmodel.AuditListQuery{
		TeamID: team, From: filters.from, To: filters.to,
		UserID: filters.userID, Action: filters.action, Limit: auditExportRows,
	})
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	roleNames, err := s.services.AuditLog.Labels(r.Context(), auditRoleTargets(list))
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	for id, label := range roleNames {
		names[id] = label
	}
	teamName := ""
	if workspace, err := s.services.Teams.Directory.FindByID(r.Context(), team); err == nil {
		teamName = workspace.Name
	}
	lang := resolveLang(r)
	rows := make([]auditCSVRow, 0, len(list))
	for _, entry := range list {
		target, detail := auditRowTexts(lang, entry, names, team, teamName)
		rows = append(rows, auditCSVRow{
			At:     entry.CreatedAt.In(userLoc(r)).Format("2006-01-02 15:04:05"),
			Actor:  names[entry.UserID],
			Action: auditActionName(lang, entry.Action),
			Target: target,
			Detail: detail,
			IP:     entry.IP,
		})
	}
	s.audit(r, "audit.export", "", "")
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="audit-log.csv"`)
	if err := writeAuditCSV(w, rows, dialectOf(r)); err != nil {
		s.logInternalError(err)
	}
}

// auditActionName is what an action is called in the reader's language. An action
// whose label has not been written yet keeps its code: a file with a blank column
// where the action should be is worse than one that shows a code.
func auditActionName(lang i18n.Lang, code string) string {
	key := "audit.act." + code
	if name := i18n.T(lang, key); name != key {
		return name
	}
	return code
}

// auditCSVRow is one journal row as a file carries it.
type auditCSVRow struct {
	At     string
	Actor  string
	Action string
	Target string
	Detail string
	IP     string
}

// auditCSVHeader is the column order of the journal download (ADM-24).
var auditCSVHeader = []string{"at", "actor", "action", "target", "detail", "ip"}

// writeAuditCSV writes the journal the way the export names its columns: a code
// header for a program, the reader's words in the Excel dialect.
func writeAuditCSV(w io.Writer, rows []auditCSVRow, d csvDialect) error {
	out, err := d.writer(w)
	if err != nil {
		return err
	}
	if err := out.Write(d.header(auditCSVHeader)); err != nil {
		return err
	}
	for _, row := range rows {
		if err := out.Write([]string{
			row.At, csvNeutralizeCell(row.Actor), csvNeutralizeCell(row.Action),
			csvNeutralizeCell(row.Target), csvNeutralizeCell(row.Detail), csvNeutralizeCell(row.IP),
		}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}
