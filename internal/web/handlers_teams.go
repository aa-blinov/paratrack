package web

import (
	"github.com/aa-blinov/paratrack/internal/appmodel"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
)

// settingsPageData is the common envelope for /settings/* pages.
type settingsPageData struct {
	Title             string
	Active            string
	TeamSettingsReact bool
	MembersReact      bool
	InvitesReact      bool
	Team              teamView
	User              userView
	// Members + invites populated by their respective handlers.
	Members []memberView
	// Seats splits the members into the ones with hours and the viewers
	// (ADM-18): a hosted plan prices those two apart.
	Seats seatsView
	// Former are the people who left the workspace and can be brought back (ADM-04).
	Former  []formerMemberView
	Invites []inviteView
	Pay     map[int64]memberPayView // members page: current pay + capacity
	Flash   string                  // success / error banner shown above the form
	FlashOK bool
	// Team settings: workspace currency and the menu of choices.
	Currency  string
	TimeZone  string // the workspace's own zone; blank: each member's own (ADM-07)
	WeekStart string // mon or sun; blank: each member's own
	// AutoLockDays closes past days for edits after this many days; 0 leaves them open (timesheet-autolock).
	AutoLockDays int
	Zones        []string // the zone menu the calendar card offers
	Currencies   []currencyOption
	Requisites   string
	VATNote      string
	// HideExecutorNames: the requisites card's switch for the members' names on invoices (FIN-15).
	HideExecutorNames bool
	VATRate           int
	// Stripe state for the money tab: set or not, never the values.
	StripeKeySet    bool
	StripeSecretSet bool
	Billing         billingRulesView
	RoundOpts       []int
	LogoURL         template.URL // data: URL, set only from our own upload check
	IsOwner         bool         // members page: only the owner changes roles
	CanManage       bool
	CSRFToken       string
	Lang            string
}

func (settingsPageData) isTemplateData() {}

func (p settingsPageData) usesReactApp() bool {
	return p.TeamSettingsReact || p.MembersReact || p.InvitesReact
}

func (p *settingsPageData) setCSRF(t string) { p.CSRFToken = t }
func (p *settingsPageData) setLang(l string) { p.Lang = l }
func (p *settingsPageData) setManage(v bool) { p.CanManage = v }

// T translates a dictionary key for this page's language.
func (p settingsPageData) T(key string) string { return i18n.T(i18n.Lang(p.Lang), key) }

type memberPayView struct {
	Rate     string // currency units, "" when unset
	Kind     string // "hourly" | "monthly" (FIN-26), hourly by default
	Monthly  string // the monthly salary, currency units, "" when unset
	Capacity int
	WorkDays string
	BillRate string // the member's hour for the client, currency units, "" when unset
	// EmployedFrom is the employment start, YYYY-MM-DD, "" when unset.
	EmployedFrom string
}

type memberView struct {
	UserID int64
	Email  string
	Name   string
	Role   string
}

// seatsView counts the people a hosted plan bills for, split by whether they
// put hours into the workspace (ADM-18). A viewer's seat is the cheaper kind,
// and the page says the two numbers instead of leaving them to be counted by
// eye.
type seatsView struct {
	WithHours    int
	WithoutHours int
}

func memberViews(members []model.TeamMember) []memberView {
	views := make([]memberView, 0, len(members))
	for _, member := range members {
		views = append(views, memberView{
			UserID: member.UserID, Email: member.Email,
			Name: member.Name, Role: string(member.Role),
		})
	}
	return views
}

// seatsOf splits the members the way a hosted plan prices them: a viewer puts
// no hours in, so its seat is not a seat with hours.
func seatsOf(members []model.TeamMember) seatsView {
	var seats seatsView
	for _, member := range members {
		if member.Role.TracksTime() {
			seats.WithHours++
			continue
		}
		seats.WithoutHours++
	}
	return seats
}

// formerMemberView is someone who left the workspace, as the members page lists them.
type formerMemberView struct {
	UserID int64  `json:"UserID"`
	Email  string `json:"Email"`
	Name   string `json:"Name"`
	LeftAt string `json:"LeftAt"`
}

// formerViews shows when each person left, in the viewer's zone and language.
func formerViews(r *http.Request, former []model.FormerMember) []formerMemberView {
	views := make([]formerMemberView, 0, len(former))
	for _, member := range former {
		views = append(views, formerMemberView{
			UserID: member.UserID, Email: member.Email, Name: member.Name,
			LeftAt: fmtWhen(resolveLang(r), member.LeftAt.In(userLoc(r)), userNow(r)),
		})
	}
	return views
}

type billingRulesView struct {
	RoundMinutes  int
	RoundMode     string
	InvoicePrefix string
	// Recurring is the invoice schedule the workspace chose (UX-20): "" off,
	// "1st" for the first of the month.
	Recurring string
	HasLogo   bool
}

type inviteView struct {
	Token     string
	CreatedAt time.Time
	ExpiresAt time.Time
	Used      bool
	Expired   bool
	Live      bool
}

func inviteViews(invites []appmodel.TeamInviteResult, now time.Time) []inviteView {
	views := make([]inviteView, 0, len(invites))
	for _, invite := range invites {
		views = append(views, inviteViewOf(invite, now))
	}
	return views
}

func inviteViewOf(invite appmodel.TeamInviteResult, now time.Time) inviteView {
	used := invite.Used()
	expired := !used && invite.ExpiredAt(now)
	return inviteView{
		Token: invite.Token, CreatedAt: invite.CreatedAt, ExpiresAt: invite.ExpiresAt,
		Used: used, Expired: expired, Live: !used && !expired,
	}
}

func (s *Server) handleTeamSettings(w http.ResponseWriter, r *http.Request) {
	team, _ := TeamFrom(r.Context())
	user, _ := UserFrom(r.Context())
	// /settings/money is the same data with the money sections in view.
	title, active := "Team settings", "settings-team"
	if r.URL.Path == "/settings/money" {
		title, active = "Money", "settings-money"
	}
	data := settingsPageData{
		Title:             title,
		Active:            active,
		TeamSettingsReact: true,
		Team:              teamView{ID: team.ID, Name: team.Name, CreatedAt: team.CreatedAt},
		User:              userViewOf(user),
	}
	settings, err := s.services.Teams.Settings.Settings(r.Context(), team.ID)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	data.Currency = settings.Currency
	data.Currencies = currencyOptions()
	data.TimeZone, data.WeekStart, data.Zones = team.TimeZone, team.WeekStart, zones
	data.AutoLockDays = team.AutoLockDays
	data.Requisites, data.VATNote = settings.Requisites, settings.VATNote
	data.HideExecutorNames = settings.HideExecutorNames
	data.VATRate = settings.VATRate
	data.StripeKeySet, data.StripeSecretSet = settings.StripeKeySet, settings.StripeSecretSet
	// Deleting the workspace is the owner's alone; the page says so and hides it from admins.
	data.IsOwner = RoleFrom(r.Context()) == model.TeamRoleOwner
	data.Billing = billingRulesView{
		RoundMinutes:  settings.Billing.RoundMinutes,
		RoundMode:     settings.Billing.RoundMode,
		InvoicePrefix: settings.Billing.InvoicePrefix,
		Recurring:     settings.Billing.Recurring,
		HasLogo:       settings.Billing.Logo != "",
	}
	data.RoundOpts = []int{0, 6, 15, 30, 60}
	data.LogoURL = logoURL(settings.Billing.Logo)
	if flash := r.URL.Query().Get("flash"); flash != "" {
		data.Flash, data.FlashOK = decodeFlash(flash, resolveLang(r))
	}
	s.renderPageForRequest(w, r, title, "settings", &data)
}

func (s *Server) handleTeamMembers(w http.ResponseWriter, r *http.Request) {
	team, _ := TeamFrom(r.Context())
	user, _ := UserFrom(r.Context())
	snapshot, err := s.services.MemberAdmin.Management(r.Context(), team.ID)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	data := settingsPageData{
		Title:        "Members",
		Active:       "settings-members",
		MembersReact: true,
		Team:         teamView{ID: team.ID, Name: team.Name, CreatedAt: team.CreatedAt},
		User:         userViewOf(user),
		Members:      memberViews(snapshot.Members),
		Seats:        seatsOf(snapshot.Members),
		Former:       formerViews(r, snapshot.Former),
		IsOwner:      RoleFrom(r.Context()) == model.TeamRoleOwner,
		Pay:          map[int64]memberPayView{},
	}
	for _, settings := range snapshot.PaySettings {
		view := memberPayView{Capacity: settings.CapacityMinutes, Kind: settings.Kind, WorkDays: settings.WorkDays, EmployedFrom: settings.EmployedFrom}
		if view.Kind == "" {
			view.Kind = "hourly"
		}
		if settings.PayCents > 0 {
			view.Rate = formatMoneyInput(resolveLang(r), settings.PayCents)
		}
		if settings.MonthlyPayCents > 0 {
			view.Monthly = formatMoneyInput(resolveLang(r), settings.MonthlyPayCents)
		}
		if settings.BillRateCents > 0 {
			view.BillRate = formatMoneyInput(resolveLang(r), settings.BillRateCents)
		}
		data.Pay[settings.UserID] = view
	}
	if flash := r.URL.Query().Get("flash"); flash != "" {
		data.Flash, data.FlashOK = decodeFlash(flash, resolveLang(r))
	}
	s.renderPageForRequest(w, r, "Members", "settings", &data)
}

func (s *Server) handleTeamInvites(w http.ResponseWriter, r *http.Request) {
	team, _ := TeamFrom(r.Context())
	user, _ := UserFrom(r.Context())
	invites, err := s.services.Teams.Invitations.InvitesForTeam(r.Context(), team.ID)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	data := settingsPageData{
		Title:        "Invites",
		Active:       "settings-invites",
		InvitesReact: true,
		Team:         teamView{ID: team.ID, Name: team.Name, CreatedAt: team.CreatedAt},
		User:         userViewOf(user),
		Invites:      inviteViews(invites, userNow(r)),
	}
	if flash := r.URL.Query().Get("flash"); flash != "" {
		data.Flash, data.FlashOK = decodeFlash(flash, resolveLang(r))
	}
	s.renderPageForRequest(w, r, "Invites", "settings", &data)
}

// invitePage is the /invites/{token} envelope. T() exposes i18n.
type invitePage struct {
	Flash       string
	FlashOK     bool
	InviteReact bool
	Title       string
	Token       string
	Invite      inviteView
	Team        teamView
	User        userView
	LoggedIn    bool
	AlreadyIn   bool
	CSRFToken   string
	Lang        string
}

func (invitePage) isTemplateData()      {}
func (p invitePage) usesReactApp() bool { return p.InviteReact }

func (p invitePage) T(key string) string { return i18n.T(i18n.Lang(p.Lang), key) }

func (p *invitePage) setCSRF(token string) { p.CSRFToken = token }
func (p *invitePage) setLang(lang string)  { p.Lang = lang }

func (s *Server) handleInviteAcceptPage(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.URL.Path, "/invites/")
	user, authed := UserFrom(r.Context())
	snapshot, err := s.services.Teams.Invitations.InvitePage(r.Context(), token)
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	data := invitePage{
		InviteReact: true,
		Title:       "Join team", Token: token, Invite: inviteViewOf(snapshot.Invite, userNow(r)),
		Team:     teamView{ID: snapshot.Team.ID, Name: snapshot.Team.Name, CreatedAt: snapshot.Team.CreatedAt},
		LoggedIn: authed, User: userViewOf(user),
		CSRFToken: ensureCSRF(w, r), Lang: string(resolveLang(r)),
	}
	if flash := r.URL.Query().Get("flash"); flash != "" {
		data.Flash, data.FlashOK = decodeFlash(flash, resolveLang(r))
	}
	// A member opening their own invite gets a way into the workspace, not a
	// second Join button that would only answer «already a member».
	if authed && data.Team.ID > 0 {
		_, member, err := s.services.Teams.Directory.IsMember(r.Context(), appmodel.TeamMembershipQuery{TeamID: data.Team.ID, UserID: user.ID})
		if err != nil {
			s.writeInternalError(w, err)
			return
		}
		data.AlreadyIn = member
	}
	s.renderPageForRequest(w, r, "Join team", "", &data)
}

// ----- POST handlers (settings actions) ----------------------------

func userViewOf(u appmodel.UserIdentity) userView {
	return userView{ID: u.ID, Email: u.Email, Name: u.Name}
}

// decodeFlash maps a flash code into (message, ok). Errors pass
// through verbatim, named codes map to friendly strings.
func decodeFlash(code string, lang i18n.Lang) (string, bool) {
	switch code {
	case "renamed":
		return i18n.T(lang, "flash.renamed"), true
	case "created":
		return i18n.T(lang, "flash.created"), true
	case "revoked":
		return i18n.T(lang, "flash.revoked"), true
	case "removed":
		return i18n.T(lang, "flash.removed"), true
	case "returned":
		return i18n.T(lang, "flash.returned"), true
	case "invoice_deleted":
		return i18n.T(lang, "inv.deleted"), true
	case "run_deleted":
		return i18n.T(lang, "pay.runDeleted"), true
	case "left":
		return i18n.T(lang, "flash.left"), true
	case "webhook.created":
		return i18n.T(lang, "flash.webhookCreated"), true
	case "webhook.removed":
		return i18n.T(lang, "flash.webhookRemoved"), true
	case "token.revoked":
		return i18n.T(lang, "flash.tokenRevoked"), true
	case "updated":
		return i18n.T(lang, "flash.updated"), true
	case "password_updated":
		return i18n.T(lang, "flash.passwordUpdated"), true
	case "email_updated":
		return i18n.T(lang, "flash.emailUpdated"), true
	case "joined":
		return i18n.T(lang, "flash.joined"), true
	case "team_deleted":
		return i18n.T(lang, "flash.teamDeleted"), true
	case "project_created":
		return i18n.T(lang, "flash.projectCreated"), true
	// Client directory. These carry the "e:" prefix because they are
	// refusals: the default branch strips it and reports the message as a
	// success, which would show a refused duplicate in the success colour.
	// Listed explicitly so both the wording and the polarity are decided here.
	case "e:clients.nameTaken":
		return i18n.T(lang, "clients.nameTaken"), false
	case "e:clients.nameRequired":
		return i18n.T(lang, "clients.nameRequired"), false
	case "e:clients.invalidEmail":
		return i18n.T(lang, "clients.invalidEmail"), false
	case "e:clients.notFound":
		return i18n.T(lang, "clients.notFound"), false
	case "e:clients.saveFailed":
		return i18n.T(lang, "clients.saveFailed"), false
	case "e:profile.passwordWrong":
		return i18n.T(lang, "profile.currentPasswordWrong"), false
	case "e:profile.emailTaken":
		return i18n.T(lang, "err.emailTaken"), false
	case "e:profile.emailInvalid":
		return i18n.T(lang, "err.badEmail"), false
	case "clients.created":
		return i18n.T(lang, "clients.created"), true
	case "clients.updated":
		return i18n.T(lang, "clients.updated"), true
	case "clients.archived":
		return i18n.T(lang, "clients.archived"), true
	case "clients.restored":
		return i18n.T(lang, "clients.restored"), true
	case "bad_request":
		return i18n.T(lang, "flash.badRequest"), false
	case "forbidden":
		return i18n.T(lang, "flash.forbidden"), false
	case "bad_team":
		return i18n.T(lang, "flash.badTeam"), false
	case "transferred":
		return i18n.T(lang, "flash.transferred"), true
	case "transfer_personal":
		return i18n.T(lang, "flash.transferPersonal"), false
	case "already_billed":
		return i18n.T(lang, "flash.alreadyBilled"), false
	case "logo_big":
		return i18n.T(lang, "flash.logoBig"), false
	case "logo_type":
		return i18n.T(lang, "flash.logoType"), false
	default:
		msg, ok := strings.CutPrefix(code, "e:")
		// Plain-text flashes ("bad period", "marked paid") translate via
		// flash.msg.<text>; anything else (a db error) shows as is.
		if t := i18n.T(lang, "flash.msg."+msg); t != "flash.msg."+msg {
			msg = t
		}
		return msg, !ok
	}
}

// encodeFlash builds the URL-safe flash value. The "e:" prefix marks an
// error message coming straight from the layer.
func logoURL(v string) template.URL {
	if strings.HasPrefix(v, "data:image/png;base64,") || strings.HasPrefix(v, "data:image/jpeg;base64,") {
		return template.URL(v)
	}
	return ""
}
