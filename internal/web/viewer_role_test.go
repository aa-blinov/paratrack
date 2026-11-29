package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// A viewer is a seat without hours (ADM-18): the workspace is open to read and
// closed to write, and the person keeps only their own session and profile.
func TestAViewerReadsTheWorkspaceAndWritesNothing(t *testing.T) {
	owner := newAPIEnv(t)
	owner.register("own@viewer.test")
	watcher := newAPIEnvSharedDB(t, owner)
	watcher.register("watch@viewer.test")
	ids := joinStudio(t, owner, map[string]*apiEnv{"watch@viewer.test": watcher}, "watch@viewer.test")
	viewerID := ids[0]

	// Reading before the switch: the point is the refusal afterwards, and a
	// person with no seat answers 403 for another reason.
	if resp := watcher.do("GET", "/projects", nil, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("a member reads the projects: %d", resp.StatusCode)
	}

	resp := owner.do("POST", "/api/team/members/"+viewerID+"/role", url.Values{"role": {"viewer"}}, nil)
	location, _ := url.QueryUnescape(resp.Header.Get("Location"))
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		t.Fatalf("the owner makes a member a viewer: %d", resp.StatusCode)
	}
	var stored string
	owner.db.TestSQL().QueryRowContext(t.Context(), `SELECT role FROM memberships WHERE user_id = ? AND role <> 'owner'`, viewerID).Scan(&stored)
	if stored != "viewer" {
		t.Fatalf("the role is %q, redirect %q", stored, location)
	}

	// Reads stay open: a viewer's seat is the whole workspace to read.
	for _, path := range []string{"/", "/projects", "/clients", "/stats"} {
		answer := watcher.do("GET", path, nil, nil)
		answer.Body.Close()
		if answer.StatusCode != http.StatusOK {
			t.Fatalf("a viewer reads %s: %d", path, answer.StatusCode)
		}
	}

	// Writes are refused, and the refusal names the reason.
	answer := watcher.do("POST", "/api/start", url.Values{"activity": {"Работа"}}, nil)
	body := readBody(t, answer)
	if answer.StatusCode != http.StatusForbidden {
		t.Fatalf("a viewer starts a timer: %d, %s", answer.StatusCode, body)
	}
	if !strings.Contains(body, "только для чтения") {
		t.Fatalf("the refusal does not explain itself: %s", body)
	}

	// The seat's own session stays: signing out is not a workspace write.
	logout := watcher.do("POST", "/api/logout", nil, nil)
	logout.Body.Close()
	if logout.StatusCode >= 400 {
		t.Fatalf("a viewer signs out: %d", logout.StatusCode)
	}
}

// A timer a viewer could not stop would run forever, so the role change waits
// for it: the rule sits in the transaction that writes the role.
func TestAViewerNeedsAStoppedTimer(t *testing.T) {
	owner := newAPIEnv(t)
	owner.register("own2@viewer.test")
	member := newAPIEnvSharedDB(t, owner)
	member.register("dev@viewer.test")
	ids := joinStudio(t, owner, map[string]*apiEnv{"dev@viewer.test": member}, "dev@viewer.test")
	memberID := ids[0]

	if resp := member.do("POST", "/api/start", url.Values{"activity": {"Работа"}}, nil); resp.StatusCode >= 400 {
		t.Fatalf("the member starts a timer: %d", resp.StatusCode)
	}

	resp := owner.do("POST", "/api/team/members/"+memberID+"/role", url.Values{"role": {"viewer"}}, nil)
	location, _ := url.QueryUnescape(resp.Header.Get("Location"))
	resp.Body.Close()
	if !strings.Contains(location, "таймер") {
		t.Fatalf("the refusal does not name the timer: %q", location)
	}
	var role string
	owner.db.TestSQL().QueryRowContext(t.Context(), `SELECT role FROM memberships WHERE user_id = ? AND role <> 'owner'`, memberID).Scan(&role)
	if role != "member" {
		t.Fatalf("the role changed anyway: %q", role)
	}

	// Once the timer is stopped the same change goes through.
	member.do("POST", "/api/active/stop-all", nil, nil).Body.Close()
	resp = owner.do("POST", "/api/team/members/"+memberID+"/role", url.Values{"role": {"viewer"}}, nil)
	resp.Body.Close()
	owner.db.TestSQL().QueryRowContext(t.Context(), `SELECT role FROM memberships WHERE user_id = ? AND role <> 'owner'`, memberID).Scan(&role)
	if role != "viewer" {
		t.Fatalf("the role is %q after the timer stopped", role)
	}
}

// An invitation hands out the seat it was made for: a viewer link makes a
// viewer, not a member who then has to be switched by hand.
func TestAnInviteCarriesTheSeatItWasMadeFor(t *testing.T) {
	owner := newAPIEnv(t)
	owner.register("own3@viewer.test")
	guest := newAPIEnvSharedDB(t, owner)
	guest.register("guest@viewer.test")

	resp := owner.do("POST", "/api/team/invites", url.Values{"role": {"viewer"}}, nil)
	location, _ := url.QueryUnescape(resp.Header.Get("Location"))
	resp.Body.Close()
	if !strings.Contains(location, "/invites/") {
		t.Fatalf("no invite link in %q", location)
	}
	token := strings.TrimPrefix(location[strings.Index(location, "/invites/"):], "/invites/")
	if asked := guest.do("POST", "/api/invites/"+token+"/accept", nil, nil); asked.StatusCode >= 400 {
		t.Fatalf("accepting the invite: %d", asked.StatusCode)
	}

	var role string
	owner.db.TestSQL().QueryRowContext(t.Context(),
		`SELECT m.role FROM memberships m JOIN users u ON u.id = m.user_id
		  WHERE u.email = 'guest@viewer.test' AND m.role <> 'owner'`).Scan(&role)
	if role != "viewer" {
		t.Fatalf("the invitation made a %q", role)
	}
}
