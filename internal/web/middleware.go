package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/requestctx"
)

// ctxKey is an unexported type so values stored under it can never
// collide with anything else living in r.Context().
type ctxKey int

const (
	ctxUserKey ctxKey = iota
	ctxTeamKey
	ctxTeamModulesKey
)

var errNoTeamMembership = errors.New("user has no team membership")
var errInvalidCredential = errors.New("invalid authentication credential")
var errReadOnlyCredential = errors.New("read-only API token cannot mutate state")

// readOnlyRequestAllowed lists the requests a read-only token may make. The MCP
// endpoint is a POST whatever the tool does, so callMCPTool refuses its write
// tools for such a token.
func readOnlyRequestAllowed(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	return r.URL.Path == "/mcp"
}

// UserFrom returns the authenticated user attached to r's context, if
// any. The second return is false for anonymous requests.
func UserFrom(ctx context.Context) (appmodel.UserIdentity, bool) {
	u, ok := ctx.Value(ctxUserKey).(appmodel.UserIdentity)
	return u, ok
}

func authenticatedUserID(r *http.Request) int64 {
	user, _ := UserFrom(r.Context())
	return user.ID
}

// TeamFrom returns the current team attached to r's context. It is
// only set when UserFrom is also set.
func TeamFrom(ctx context.Context) (model.Team, bool) {
	t, ok := ctx.Value(ctxTeamKey).(model.Team)
	return t, ok
}

// WithUser / WithTeam return a derived context with the given
// principal attached. Mostly useful in tests; production code lets the
// middleware set them.
func WithUser(ctx context.Context, u appmodel.UserIdentity) context.Context {
	return context.WithValue(ctx, ctxUserKey, u)
}
func WithTeam(ctx context.Context, t model.Team) context.Context {
	return context.WithValue(ctx, ctxTeamKey, t)
}

type authenticatedPrincipal struct {
	sessionToken string
	user         appmodel.UserIdentity
	teamID       int64
	readOnly     bool
	clearSession bool
}

// authenticateRequest resolves either a browser session or API token into a
// principal. Workspace selection and request-context policy happen later, so
// credential validation has one explicit failure boundary.
func (s *Server) authenticateRequest(ctx context.Context, r *http.Request) (authenticatedPrincipal, error) {
	principal := authenticatedPrincipal{}
	credential := ""
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
		// Match csrfExempt: when a request declares Bearer authentication,
		// never silently fall back to a browser cookie, even for an empty or
		// invalid token. Otherwise CSRF could be bypassed under cookie auth.
		credential = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	} else if cookie, err := r.Cookie(sessionCookieName); err == nil {
		credential = strings.TrimSpace(cookie.Value)
	}
	if credential == "" {
		return principal, errInvalidCredential
	}
	if strings.HasPrefix(credential, "pt_") {
		token, err := s.services.Auth.Identity.APITokenByRaw(ctx, appmodel.APITokenLookupRequest{Raw: credential})
		if err != nil {
			if errors.Is(err, appmodel.ErrAuthTokenInvalid) {
				return principal, errInvalidCredential
			}
			return principal, err
		}
		if token.ReadOnly && !readOnlyRequestAllowed(r) {
			return principal, errReadOnlyCredential
		}
		principal.teamID = token.TeamID
		principal.readOnly = token.ReadOnly
		principal.user, err = s.services.Auth.Identity.IdentityByID(ctx, token.UserID)
		if err != nil {
			if errors.Is(err, appmodel.ErrAuthNotFound) {
				return principal, errInvalidCredential
			}
			return principal, err
		}
		return principal, nil
	}
	user, err := s.services.Auth.Identity.AuthenticateSessionToken(ctx, credential)
	if err != nil {
		if errors.Is(err, appmodel.ErrAuthSessionInvalid) {
			principal.clearSession = true
			return principal, errInvalidCredential
		}
		return principal, err
	}
	principal.user = user
	principal.sessionToken = credential
	return principal, nil
}

// requireAuth is the actual middleware. Pulled out as a value so it
// can be composed with route-specific work (e.g. CSRF for POSTs).
//
// Behaviour:
//   - If credentials are missing or invalid → call onFailure (which
//     for pages redirects to /login, for /api/* returns 401 JSON).
//   - Otherwise attach User + Team to the context and call the next
//     handler.
//   - Also enforces the "current team" cookie: if it points to a team
//     the user is no longer in, fall back to their personal team.
func (s *Server) requireAuth(onFailure func(w http.ResponseWriter, r *http.Request)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			principal, err := s.authenticateRequest(ctx, r)
			if err != nil {
				if errors.Is(err, errInvalidCredential) {
					if principal.clearSession {
						// Clear the dead cookie so the browser stops sending it.
						clearSessionCookie(w)
					}
					onFailure(w, r)
				} else if errors.Is(err, errReadOnlyCredential) {
					s.writeJSONStatus(w, http.StatusForbidden, apiErrorResponse{Error: i18n.T(resolveLang(r), "err.readOnlyToken")})
				} else {
					s.writeInternalError(w, err)
				}
				return
			}
			user := principal.user

			var team model.Team
			var role model.TeamRole
			if principal.teamID > 0 {
				// A token acts in the workspace it was made in, while the
				// owner is still a member there.
				membership, ok, merr := s.services.Teams.Directory.MembershipForUser(ctx, appmodel.TeamMembershipQuery{TeamID: principal.teamID, UserID: user.ID})
				if merr != nil {
					s.writeInternalError(w, merr)
					return
				}
				if !ok {
					// The token is genuine; its owner just has no seat in
					// that workspace any more. 403 says so: answering 401
					// would send them to log in again, which cannot help.
					s.writeJSONStatus(w, http.StatusForbidden, apiErrorResponse{Error: i18n.T(resolveLang(r), "err.noWorkspaceSeat")})
					return
				}
				team, role = membership.Team, membership.Role
			} else {
				team, role, err = s.resolveTeam(ctx, user, r)
			}
			if err != nil {
				if errors.Is(err, errNoTeamMembership) {
					// This is an invalid account state, not a DB outage.
					onFailure(w, r)
				} else {
					s.writeInternalError(w, err)
				}
				return
			}
			// Every authenticated web request must carry an explicit workspace.
			// A zero ID is treated as unscoped by legacy persistence queries, so
			// never let an incomplete auth adapter reach a handler with it.
			if team.ID <= 0 {
				onFailure(w, r)
				return
			}
			ctx = WithUser(ctx, user)
			ctx = WithTeam(ctx, team)
			if principal.readOnly {
				ctx = context.WithValue(ctx, ctxReadOnlyCredentialKey{}, true)
			}
			ctx = context.WithValue(ctx, ctxTeamModulesKey, &teamModulesCache{})
			ctx = context.WithValue(ctx, ctxRoleKey, role)
			ctx = requestctx.WithLocale(ctx, string(resolveLang(r)))
			ctx = requestctx.WithTeamID(ctx, team.ID)
			// Every session this request creates is the user's; a member
			// only ever sees their own time.
			ctx = requestctx.WithActor(ctx, user.ID)
			if prefs, err := s.services.Preferences.Load(ctx, user.ID); err == nil {
				if principal.sessionToken != "" {
					prefs = s.rememberLanguage(ctx, r, user.ID, team.ID, prefs)
				}
				ctx = withPrefs(ctx, prefs)
			} else if s.logger != nil {
				s.logger.Printf("web: load preferences for user %d: %v", user.ID, err)
			}
			if !role.CanReadTeam() {
				ctx = requestctx.WithScope(ctx, user.ID)
			}
			// A viewer's seat is read-only (ADM-18): the whole workspace is
			// open to read, and nothing in it answers a write. Its own
			// session and profile stay, or the person could not sign out.
			if role.ReadOnly() && !readOnlySeatKeeps(r) {
				msg := i18n.T(resolveLang(r), "err.viewerReadOnly")
				if strings.HasPrefix(r.URL.Path, "/api/") {
					s.writeJSONStatus(w, http.StatusForbidden, apiErrorResponse{Error: msg})
					return
				}
				s.toast(w, msg, "error")
				http.Error(w, msg, http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// resolveTeam picks which team the current request should be scoped
// to. Priority:
//  1. The paratrack_team cookie, if it points to a team the user is in.
//  2. The user's personal team (the first team they joined).
//
// Falls back to the personal team if the cookie references a team the
// user has been removed from, so a stale cookie can't escape auth.
func (s *Server) resolveTeam(ctx context.Context, user appmodel.UserIdentity, r *http.Request) (model.Team, model.TeamRole, error) {
	if cookie, err := r.Cookie(teamCookieName); err == nil {
		var wantID int64
		if _, scanErr := scanInt(cookie.Value, &wantID); scanErr == nil && wantID > 0 {
			membership, ok, err := s.services.Teams.Directory.MembershipForUser(ctx, appmodel.TeamMembershipQuery{TeamID: wantID, UserID: user.ID})
			if err != nil {
				return model.Team{}, "", fmt.Errorf("load selected workspace membership: %w", err)
			}
			if ok {
				return membership.Team, membership.Role, nil
			}
		}
	}
	memberships, err := s.services.Teams.Directory.MembershipsForUser(ctx, user.ID)
	if err != nil {
		return model.Team{}, "", err
	}
	if len(memberships) == 0 {
		return model.Team{}, "", errNoTeamMembership
	}
	// MembershipsForUser orders owner workspaces first.
	return memberships[0].Team, memberships[0].Role, nil
}

// pageRedirect sends the browser to /login and adds ?next= so the
// post-login redirect can return them to where they came from.
func pageRedirect(w http.ResponseWriter, r *http.Request) {
	target := "/login"
	if r.URL.Path != "/" || r.URL.RawQuery != "" {
		target += "?next=" + urlEscape(r.URL.RequestURI())
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// apiUnauthorized responds 401 with a tiny JSON body for /api calls.
func apiUnauthorized(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	body, err := json.Marshal(apiErrorResponse{Error: i18n.T(resolveLang(r), "err.tokenNotAccepted")})
	if err != nil {
		body = []byte(`{"error":"unauthorized"}`)
	}
	_, _ = w.Write(body)
}

// setSessionCookie writes the HttpOnly session token and ensures the
// browser sends it back on every request to the same origin. Secure is
// set when the request arrived over TLS (directly or via a
// TLS-terminating proxy that stamps X-Forwarded-Proto).
func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: sameSiteFor(r),
		MaxAge:   int(appmodel.SessionTTL.Seconds()),
		Secure:   isSecureRequest(r),
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// setTeamCookie remembers the user's chosen team across requests.
// Attributes follow sameSiteFor: this cookie decides which team is current
// and has to arrive with every request, not only top-level navigations.
func setTeamCookie(w http.ResponseWriter, r *http.Request, teamID int64) {
	http.SetCookie(w, &http.Cookie{
		Name:     teamCookieName,
		Value:    intToString(teamID),
		Path:     "/",
		HttpOnly: true,
		SameSite: sameSiteFor(r),
		MaxAge:   int(appmodel.SessionTTL.Seconds()),
		Secure:   isSecureRequest(r),
	})
}

func clearTeamCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     teamCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

const teamCookieName = "paratrack_team"
const sessionCookieName = "paratrack_session"

type roleKey struct{}

var ctxRoleKey = roleKey{}

// RoleFrom is the user's role in the current workspace.
func RoleFrom(ctx context.Context) model.TeamRole {
	r, _ := ctx.Value(ctxRoleKey).(model.TeamRole)
	return r
}

func canManage(r *http.Request) bool { return RoleFrom(r.Context()).CanManage() }

func canReadTeam(r *http.Request) bool { return RoleFrom(r.Context()).CanReadTeam() }

func canPlan(r *http.Request) bool { return RoleFrom(r.Context()).CanPlan() }

// canReadFinance is canManage widened to the accountant, who reads the money.
// A project manager is deliberately absent.
func canReadFinance(r *http.Request) bool { return RoleFrom(r.Context()).CanReadFinance() }

// readOnlySeatKeeps lists what a viewer may still send even though it changes
// something: reads, and the requests that belong to the person rather than to
// the workspace. Without them a viewer could not sign out, change a password
// or turn on a second factor.
func readOnlySeatKeeps(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	switch r.URL.Path {
	case "/api/logout", "/api/profile", "/api/profile/email", "/api/profile/password":
		return true
	}
	return strings.HasPrefix(r.URL.Path, "/api/profile/2fa/")
}

// financeSections are the sections an accountant opens without managing.
var financeSections = map[string]bool{"invoices": true, "payroll": true, "reports": true}

// mayOpen says whether a manager-only nav entry or section is open to the
// request's role: every one for a manager, the finance ones for an accountant,
// and hours-only reports for a project manager.
func mayOpen(r *http.Request, key string) bool {
	return canManage(r) || (financeSections[key] && canReadFinance(r)) || (key == "reports" && canPlan(r))
}

// finance guards what an accountant may do besides a manager: read the
// invoices, payouts and reports, export them, record a payment and close a
// month. The write rules stay in the database transaction.
func (s *Server) finance(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if canReadFinance(r) {
			h(w, r)
			return
		}
		s.manage(h)(w, r)
	}
}

// manage guards money and workspace settings: owner and admin only.
// Denied document GETs keep the app shell so the member can navigate away;
// APIs and mutations retain their 403 response format.
func (s *Server) manage(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if canManage(r) {
			h(w, r)
			return
		}
		msg := i18n.T(resolveLang(r), "err.managersOnly")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			s.writeJSONStatus(w, http.StatusForbidden, apiErrorResponse{Error: msg})
			return
		}
		if r.Method == http.MethodGet {
			s.renderAccessDenied(w, r)
			return
		}
		s.toast(w, msg, "error")
		http.Error(w, msg, http.StatusForbidden)
	}
}

// plan guards non-money operational writes: schedules, hour norms, approvals
// and project metadata. The database repeats the role check in the transaction.
func (s *Server) plan(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if canPlan(r) {
			h(w, r)
			return
		}
		s.manage(h)(w, r)
	}
}

// reports opens the report gallery to finance readers and project managers.
// Project managers get hours only; the report handler enforces that contract.
func (s *Server) reports(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if canPlan(r) || canReadFinance(r) {
			h(w, r)
			return
		}
		s.manage(h)(w, r)
	}
}

// owner guards the settings only the workspace owner changes: the currency, the invoice
// rules, Stripe and webhooks (ADM-15). An admin gets the same refusal a member does.
func (s *Server) owner(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if RoleFrom(r.Context()).IsOwner() {
			h(w, r)
			return
		}
		msg := i18n.T(resolveLang(r), "err.ownerOnly")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			s.writeJSONStatus(w, http.StatusForbidden, apiErrorResponse{Error: msg})
			return
		}
		if r.Method == http.MethodGet {
			s.renderAccessDenied(w, r)
			return
		}
		s.toast(w, msg, "error")
		http.Error(w, msg, http.StatusForbidden)
	}
}

// mine scopes a handler to the user's own sessions even for an owner or
// admin: timers and the timesheet are personal (a manager must not stop
// a colleague's timer from their own dashboard).
func (s *Server) mine(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u, ok := UserFrom(r.Context()); ok {
			r = r.WithContext(requestctx.WithScope(r.Context(), u.ID))
		}
		h(w, r)
	}
}
