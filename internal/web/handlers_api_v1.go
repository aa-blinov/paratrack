package web

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
)

// API v1 provides the stable JSON surface for scripts and the extension.
// handleAPIv1Sessions — GET list / POST create.
func (s *Server) handleAPIv1Sessions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		from, to := rangeFromQuery(r)
		// Pages of ?limit= (default 100, max 500), newest first; pass the
		// returned next_cursor as ?cursor= for the next page.
		limit := 100
		// ?mine=1 is the caller's own sessions, whatever else they may read:
		// the shell's completion offers only what the person themselves did.
		var mine int64
		if r.URL.Query().Get("mine") == "1" {
			mine = authenticatedUserID(r)
		}
		if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
			limit = min(v, 500)
		}
		var after *appmodel.SessionCursor
		if c := r.URL.Query().Get("cursor"); c != "" {
			var ok bool
			if after, ok = decodeSessionCursor(c); !ok {
				s.writeJSONStatus(w, 400, apiErrorResponse{Error: "bad cursor"})
				return
			}
		}
		page, err := s.services.Tracking.Queries.SessionHistoryPage(r.Context(), appmodel.SessionHistoryPageQuery{TeamID: teamID(r), From: from, To: to, After: after, Limit: limit, UserID: mine})
		if err != nil {
			s.writeInternalJSONError(w, err)
			return
		}
		linked, err := s.services.Tasks.LinkedActivityTasks(r.Context(), teamID(r))
		if err != nil {
			s.writeInternalJSONError(w, err)
			return
		}
		emails, err := s.sessionEmails(r)
		if err != nil {
			s.writeInternalJSONError(w, err)
			return
		}
		out := []apiV1SessionResponse{}
		now := userNow(r)
		for _, as := range page.Items {
			note := ""
			if as.Session.Note != nil {
				note = *as.Session.Note
			}
			end := ""
			if as.Session.EndAt != nil {
				end = as.Session.EndAt.UTC().Format(time.RFC3339)
			}
			out = append(out, apiV1SessionResponse{
				ID: as.Session.ID, Activity: as.Activity.Name,
				UserEmail: emails[as.Session.UserID], ProjectID: as.Activity.ProjectID, TaskID: linked[as.Activity.ID].TaskID,
				Start: as.Session.StartAt.UTC().Format(time.RFC3339), End: end,
				Seconds: as.Session.DurationSeconds(now), Note: note,
			})
		}
		resp := apiV1SessionsResponse{Sessions: out}
		if page.NextCursor != nil {
			cursor := encodeSessionCursor(*page.NextCursor)
			resp.NextCursor = &cursor
		}
		s.writeJSON(w, resp)
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			s.writeJSONStatus(w, http.StatusBadRequest, apiErrorResponse{Error: i18n.T(resolveLang(r), "err.invalidInput")})
			return
		}
		name := strings.TrimSpace(r.FormValue("activity"))
		if name == "" {
			s.writeJSONStatus(w, 400, apiErrorResponse{Error: i18n.T(resolveLang(r), "err.activityRequired")})
			return
		}
		ctx := operationContext(r)
		_, sess, err := s.services.TrackingOps.StartActivity(ctx, appmodel.TimerStartByNameRequest{
			TeamID: teamID(r), CallerID: authenticatedUserID(r), ActivityName: name,
			At: userNow(r), Note: r.FormValue("note"),
		})
		if err != nil {
			switch {
			case errors.Is(err, model.ErrActiveSessionExists):
				s.writeJSONStatus(w, http.StatusConflict, apiErrorResponse{Error: "activity already has an active session"})
			case errors.Is(err, appmodel.ErrTaskArchived):
				s.writeJSONStatus(w, http.StatusConflict, apiErrorResponse{Error: "task is archived: time is not logged to its activities"})
			case errors.Is(err, appmodel.ErrInvalidSessionStart):
				s.writeJSONStatus(w, http.StatusBadRequest, apiErrorResponse{Error: "invalid timer start"})
			case errors.Is(err, model.ErrNotFound):
				s.writeJSONStatus(w, http.StatusNotFound, apiErrorResponse{Error: "activity not found"})
			case errors.Is(err, model.ErrForbidden):
				s.writeJSONStatus(w, http.StatusForbidden, apiErrorResponse{Error: "workspace membership required"})
			default:
				s.writeInternalJSONError(w, err)
			}
			return
		}
		s.writeJSON(w, apiV1SessionCreateResponse{SessionID: sess.ID, Activity: name})
	default:
		w.WriteHeader(405)
	}
}

// handleAPIv1Session — PATCH update / DELETE remove one session.
func (s *Server) handleAPIv1Session(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		w.WriteHeader(400)
		s.writeJSON(w, apiErrorResponse{Error: "bad id"})
		return
	}
	switch r.Method {
	case http.MethodPatch:
		updated, err := s.applySessionUpdateRequest(r)
		if err != nil {
			s.writeSessionUpdateError(w, r, err)
			return
		}
		s.writeJSON(w, apiV1SessionUpdateResponse{Updated: updated})
	case http.MethodDelete:
		if err := s.services.TrackingOps.Delete(operationContext(r), appmodel.SessionDeleteRequest{TeamID: teamID(r), CallerID: authenticatedUserID(r), SessionID: id}); err != nil {
			if s.writeSessionLockConflict(w, r, err) {
				return
			}
			if errors.Is(err, model.ErrNotFound) {
				s.writeJSONStatus(w, http.StatusNotFound, apiErrorResponse{Error: "session not found"})
				return
			}
			s.writeInternalJSONError(w, err)
			return
		}
		s.writeJSON(w, apiV1SessionDeleteResponse{Deleted: id})
	default:
		w.WriteHeader(405)
	}
}

// handleAPIv1Projects — GET list.
func (s *Server) handleAPIv1Projects(w http.ResponseWriter, r *http.Request) {
	list, err := s.services.Projects.Queries.List(r.Context(), appmodel.ProjectCatalogQuery{TeamID: teamID(r), IncludeArchived: r.URL.Query().Get("archived") == "1"})
	if err != nil {
		s.writeInternalJSONError(w, err)
		return
	}
	s.writeJSON(w, apiV1ProjectsResponse{Projects: projectsFor(r, list)})
}

// handleAPIv1Report — GET summary totals for a window.
func (s *Server) handleAPIv1Report(w http.ResponseWriter, r *http.Request) {
	from, to := rangeFromQuery(r)
	result, err := s.services.ReportBuilder.Build(r.Context(), appmodel.ReportBuildQuery{
		TeamID: teamID(r), From: from, To: to, Now: userNow(r),
		GroupBy: appmodel.ReportGroupActivity, SkipMoney: true, Labels: appmodel.ReportLabels{
			Uncategorized: i18n.T(resolveLang(r), "dash.uncategorized"),
		},
	})
	if err != nil {
		s.writeInternalJSONError(w, err)
		return
	}
	byActivity := make(map[string]int, len(result.Rows))
	labels := appmodel.ActivityLabels(result.Rows)
	for i, row := range result.Rows {
		byActivity[labels[i]] = row.Seconds
	}
	s.writeJSON(w, apiV1ReportResponse{
		From: from.Format("2006-01-02"), To: to.Format("2006-01-02"),
		TotalSeconds: result.TotalSeconds, ByActivity: byActivity,
	})
}

func rangeFromQuery(r *http.Request) (time.Time, time.Time) {
	now := userNow(r)
	from := now.AddDate(0, 0, -30)
	to := now.Add(24 * time.Hour)
	if v := r.URL.Query().Get("from"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			from = t
		}
	}
	if v := r.URL.Query().Get("to"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			to = t.AddDate(0, 0, 1)
		}
	}
	return from, to
}

// Cursors are opaque to clients: base64 of "start|id".
func encodeSessionCursor(c appmodel.SessionCursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.Start + "|" + strconv.FormatInt(c.ID, 10)))
}

func decodeSessionCursor(s string) (*appmodel.SessionCursor, bool) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	start, idStr, ok := strings.Cut(string(b), "|")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if !ok || err != nil {
		return nil, false
	}
	if _, err := time.Parse(time.RFC3339Nano, start); err != nil || id <= 0 {
		return nil, false
	}
	return &appmodel.SessionCursor{Start: start, ID: id}, true
}

// sessionEmails maps the members to the email the API names on their sessions. A team
// reader sees everyone's, former members included; anyone else sees only their own,
// because a member's token reads only their own sessions (ADM-12).
func (s *Server) sessionEmails(r *http.Request) (map[int64]string, error) {
	emails := map[int64]string{}
	if user, ok := UserFrom(r.Context()); ok {
		emails[user.ID] = user.Email
	}
	if !canReadTeam(r) {
		return emails, nil
	}
	members, err := s.services.Teams.Directory.Members(r.Context(), teamID(r))
	if err != nil {
		return nil, err
	}
	for _, member := range members {
		emails[member.UserID] = member.Email
	}
	former, err := s.services.Teams.Directory.FormerMembers(r.Context(), teamID(r))
	if err != nil {
		return nil, err
	}
	for _, member := range former {
		emails[member.UserID] = member.Email
	}
	return emails, nil
}

type apiV1MeResponse struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	TeamID   int64  `json:"team_id"`
	TeamName string `json:"team_name"`
	Role     string `json:"role"`
}

func (apiV1MeResponse) isJSONResponse() {}

// handleAPIv1Me names the caller, the workspace the token reads, and the caller's role there (ADM-12).
func (s *Server) handleAPIv1Me(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFrom(r.Context())
	team, _ := TeamFrom(r.Context())
	s.writeJSON(w, apiV1MeResponse{
		ID: user.ID, Name: user.Name, Email: user.Email,
		TeamID: team.ID, TeamName: team.Name, Role: string(RoleFrom(r.Context())),
	})
}

type apiV1Member struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type apiV1MembersResponse struct {
	Members []apiV1Member `json:"members"`
}

func (apiV1MembersResponse) isJSONResponse() {}

// handleAPIv1Members lists the workspace members with their roles for people
// who read the team's work. The answer never carries compensation fields.
func (s *Server) handleAPIv1Members(w http.ResponseWriter, r *http.Request) {
	if !canReadTeam(r) {
		s.writeJSONStatus(w, http.StatusForbidden, apiErrorResponse{Error: i18n.T(resolveLang(r), "err.managersOnly")})
		return
	}
	members, err := s.services.Teams.Directory.Members(r.Context(), teamID(r))
	if err != nil {
		s.writeInternalJSONError(w, err)
		return
	}
	out := make([]apiV1Member, 0, len(members))
	for _, member := range members {
		out = append(out, apiV1Member{ID: member.UserID, Name: member.Name, Email: member.Email, Role: string(member.Role)})
	}
	s.writeJSON(w, apiV1MembersResponse{Members: out})
}
