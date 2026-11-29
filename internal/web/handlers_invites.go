package web

import (
	"errors"
	"fmt"
	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/mailport"
	"net/http"
	netmail "net/mail"
	"net/url"
	"strings"
)

func (s *Server) handleAPIInviteCreate(w http.ResponseWriter, r *http.Request) {
	if bulk := strings.TrimSpace(r.FormValue("emails")); bulk != "" {
		s.handleAPIInviteBulk(w, r, bulk)
		return
	}
	team, _ := TeamFrom(r.Context())
	user, _ := UserFrom(r.Context())
	lang := resolveLang(r)
	// The address is optional; one that does not parse counts as none.
	to := ""
	if addr, err := netmail.ParseAddress(r.FormValue("email")); err == nil {
		to = addr.Address
	}
	inv, err := s.services.Teams.Invitations.NewInvite(r.Context(), appmodel.TeamInviteCreateRequest{TeamID: team.ID, CallerID: user.ID, Email: to, Role: r.FormValue("role")})
	if errors.Is(err, appmodel.ErrInviteAddressLive) {
		// The address already has a link that still works: show it again
		// instead of issuing a second one.
		link := s.publicBaseURL(r) + "/invites/" + inv.Token
		query := url.Values{"flash": {flashCode(false, fmt.Sprintf(i18n.T(lang, "flash.inviteAlreadyLive"), to))}, "invite": {link}}
		http.Redirect(w, r, "/settings/invites?"+query.Encode(), http.StatusSeeOther)
		return
	}
	if err != nil {
		http.Redirect(w, r, "/settings/invites?flash="+encodeFlash(false, s.teamErrorMessage(r, err)), http.StatusSeeOther)
		return
	}
	link := s.publicBaseURL(r) + "/invites/" + inv.Token
	// With an address, the invitation goes out as a letter too. The flash names the
	// address whatever happened to the letter, so the owner knows whether to send the
	// link by hand (ADM-18).
	if to == "" {
		if strings.TrimSpace(r.FormValue("email")) != "" {
			redirectWithFreshInvite(w, r, i18n.T(lang, "flash.inviteBadAddress"), link)
			return
		}
		redirectWithFreshInvite(w, r, i18n.T(lang, "flash.inviteCreated"), link)
		return
	}
	if !mailport.Available(s.runtime.Mailer) {
		redirectWithFreshInvite(w, r, fmt.Sprintf(i18n.T(lang, "flash.inviteMailOff"), to), link)
		return
	}
	subj, ev := inviteEmail(lang, user.Name, team.Name, link)
	msg, err := s.buildEmail(r, to, subj, ev)
	if err == nil {
		err = s.deliverPostcommit(r.Context(), msg)
	}
	if err != nil {
		redirectWithFreshInvite(w, r, fmt.Sprintf(i18n.T(lang, "flash.inviteMailFailed"), to), link)
		return
	}
	redirectWithFreshInvite(w, r, i18n.T(lang, "flash.inviteMailed")+" "+to+".", link)
}

func (s *Server) handleAPIInviteBulk(w http.ResponseWriter, r *http.Request, raw string) {
	team, _ := TeamFrom(r.Context())
	user, _ := UserFrom(r.Context())
	lang := resolveLang(r)
	parts := strings.FieldsFunc(raw, func(c rune) bool {
		return c == '\n' || c == '\r' || c == ',' || c == ';'
	})
	var created, mailed, skipped int
	seen := map[string]bool{}
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		addr, err := netmail.ParseAddress(trimmed)
		if err != nil {
			skipped++
			continue
		}
		email := strings.ToLower(strings.TrimSpace(addr.Address))
		if seen[email] {
			continue
		}
		seen[email] = true
		inv, err := s.services.Teams.Invitations.NewInvite(r.Context(), appmodel.TeamInviteCreateRequest{
			TeamID: team.ID, CallerID: user.ID, Email: email,
		})
		if err != nil {
			skipped++
			continue
		}
		created++
		if mailport.Available(s.runtime.Mailer) {
			link := s.publicBaseURL(r) + "/invites/" + inv.Token
			subj, ev := inviteEmail(lang, user.Name, team.Name, link)
			if msg, err := s.buildEmail(r, email, subj, ev); err == nil && s.deliverPostcommit(r.Context(), msg) == nil {
				mailed++
			}
		}
	}
	msg := fmt.Sprintf(i18n.T(lang, "team.bulkSummary"), created, mailed, skipped)
	http.Redirect(w, r, "/settings/invites?flash="+encodeFlash(created > 0, msg), http.StatusSeeOther)
}

// redirectWithFreshInvite sends the owner back to the invitations page with
// the new link in its own parameter. The page needs the URL as a value of its
// own to offer a copy button; leaving it inside the flash sentence would keep
// it unselectable and uncopyable.
func redirectWithFreshInvite(w http.ResponseWriter, r *http.Request, message, link string) {
	query := url.Values{"flash": {flashCode(true, message)}, "invite": {link}}
	http.Redirect(w, r, "/settings/invites?"+query.Encode(), http.StatusSeeOther)
}

func (s *Server) handleAPIInviteRevoke(w http.ResponseWriter, r *http.Request) {
	team, _ := TeamFrom(r.Context())
	user, _ := UserFrom(r.Context())
	token := strings.TrimPrefix(r.URL.Path, "/api/team/invites/")
	token = strings.TrimSuffix(token, "/revoke")
	// Look up the invitation first: dropping a spent row is cleanup, and the
	// message must not read as if somebody's access had been taken back. A
	// failed lookup is not fatal here — the revoke below reports its own error.
	spent := false
	if invite, err := s.services.Teams.Invitations.FindInvite(r.Context(), token); err == nil {
		spent = invite.Used()
	}
	if err := s.services.Teams.Invitations.RevokeInvite(r.Context(), appmodel.TeamInviteRevokeRequest{TeamID: team.ID, CallerID: user.ID, Token: token}); err != nil {
		http.Redirect(w, r, "/settings/invites?flash="+encodeFlash(false, s.teamErrorMessage(r, err)), http.StatusSeeOther)
		return
	}
	flash := "revoked"
	if spent {
		flash = encodeFlash(true, i18n.T(resolveLang(r), "flash.inviteRemoved"))
	}
	http.Redirect(w, r, "/settings/invites?flash="+flash, http.StatusSeeOther)
}

func (s *Server) handleAPIInviteAccept(w http.ResponseWriter, r *http.Request) {
	user, ok := UserFrom(r.Context())
	if !ok {
		// Shouldn't happen because middleware blocks /invites/*, but
		// just in case, bounce to /login with the token preserved.
		http.Redirect(w, r, "/login?next=/invites/"+strings.TrimPrefix(r.URL.Path, "/api/invites/"), http.StatusSeeOther)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, "/api/invites/")
	token = strings.TrimSuffix(token, "/accept")
	team, err := s.services.Teams.Invitations.AcceptInvite(r.Context(), appmodel.TeamInviteAcceptRequest{Token: token, UserID: user.ID})
	if err != nil {
		http.Redirect(w, r, "/invites/"+token+"?flash="+encodeFlash(false, s.teamErrorMessage(r, err)), http.StatusSeeOther)
		return
	}
	setTeamCookie(w, r, team.ID)
	// Joining a studio is where someone starts working in it, so it
	// becomes the space a later login opens.
	s.rememberWorkspace(r, user.ID, team.ID)
	http.Redirect(w, r, "/?flash=joined", http.StatusSeeOther)
}

// ----- helpers -----------------------------------------------------
