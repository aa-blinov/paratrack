package model

import (
	"strings"
	"time"
)

// TeamRole is a member's authorization level within one workspace.
type TeamRole string

const (
	TeamRoleOwner  TeamRole = "owner"
	TeamRoleAdmin  TeamRole = "admin"
	TeamRoleMember TeamRole = "member"
	// TeamRoleAccountant tracks their own time like a member and, besides,
	// reads the money: invoices, payouts and reports, their exports, records
	// the payments that came in and closes a month. They never edit time,
	// rates, documents or settings.
	TeamRoleAccountant TeamRole = "accountant"
	// TeamRoleProjectManager plans the team's work and reads its time, but never
	// sees or changes money: no rates, budgets, invoices, payroll or payments.
	TeamRoleProjectManager TeamRole = "project_manager"
	// TeamRoleViewer reads the workspace and never writes to it: a client who
	// is shown the time on their own work, an observer, a contractor who
	// appears once a month. It does not track time, so a hosted plan counts it
	// as a seat of its own rather than as a person with hours.
	TeamRoleViewer TeamRole = "viewer"
)

func (r TeamRole) CanManage() bool { return r == TeamRoleOwner || r == TeamRoleAdmin }

// CanReadTeam reports whether the role reads time and people across the workspace.
// It deliberately does not imply access to money.
func (r TeamRole) CanReadTeam() bool { return r.CanManage() || r == TeamRoleProjectManager }

// CanPlan reports whether the role may manage non-money operational work:
// schedules, project hours, timesheet approvals and task organisation.
func (r TeamRole) CanPlan() bool { return r.CanManage() || r == TeamRoleProjectManager }

// CanReadOwnPay is false for a project manager: the role has no payroll reach,
// including their own pay lines.
func (r TeamRole) CanReadOwnPay() bool { return r != TeamRoleProjectManager }

// ReadOnly reports a role that may not write to the workspace at all: every
// request of its own that changes something is refused, and only the person's
// own profile stays open.
func (r TeamRole) ReadOnly() bool { return r == TeamRoleViewer }

// TracksTime reports whether the role runs timers and fills a timesheet. A
// viewer does not, which is what makes its seat cheaper than a working one.
func (r TeamRole) TracksTime() bool { return r != TeamRoleViewer }

// CanReadFinance reports whether the role sees the invoices, the payouts and
// the reports, and may record a payment and close a month.
func (r TeamRole) CanReadFinance() bool { return r.CanManage() || r == TeamRoleAccountant }

// IsOwner reports whether the role is the workspace owner's, the only one that changes
// the currency, the invoice rules, Stripe and webhooks (ADM-15).
func (r TeamRole) IsOwner() bool { return r == TeamRoleOwner }

// Team is a workspace and its owner.
type Team struct {
	ID        int64
	Slug      string
	Name      string
	OwnerID   int64
	CreatedAt time.Time
	// TimeZone and WeekStart are the workspace's own calendar (ADM-07). Blank means
	// each member keeps their own choice.
	TimeZone  string
	WeekStart string
	// AutoLockDays closes time that starts more than this many days ago for
	// edits. Zero leaves the past open, as it was before the setting existed.
	AutoLockDays int
}

// TeamMember contains a user's workspace membership and display fields.
type TeamMember struct {
	UserID   int64
	Email    string
	Name     string
	Role     TeamRole
	JoinedAt time.Time
}

// MemberPlanningSettings is the non-money part of a member's capacity. It is
// safe to show a project manager without exposing compensation or client rates.
type MemberPlanningSettings struct {
	UserID          int64
	CapacityMinutes int
	AdminMinutes    int
	WorkDays        string
}

// FormerMember is someone who left the workspace and can be brought back: their
// sessions, tasks and payroll history stay (ADM-04).
type FormerMember struct {
	UserID int64
	Email  string
	Name   string
	LeftAt time.Time
}

// TeamMembership is one user's relationship to a workspace, used when the
// UI needs workspace identity and role together.
type TeamMembership struct {
	Team     Team
	Role     TeamRole
	JoinedAt time.Time
}

// TeamInvite is a single-use invitation to join a workspace.
type TeamInvite struct {
	Token      string `json:"-"`
	TeamID     int64
	Role       TeamRole
	CreatedBy  int64
	CreatedAt  time.Time
	ExpiresAt  time.Time
	AcceptedAt time.Time
	AcceptedBy int64
	// Email is the normalised address the invitation was made for, or "".
	Email string
}

func (i TeamInvite) ExpiredAt(at time.Time) bool {
	return !i.ExpiresAt.IsZero() && !at.Before(i.ExpiresAt)
}

func (i TeamInvite) Used() bool { return !i.AcceptedAt.IsZero() }

// DefaultWorkDays are Monday to Friday, as ISO weekday digits.
const DefaultWorkDays = "12345"

// WorksOn says whether a member with these work days works on a weekday. An
// empty set reads as the default week.
func WorksOn(workDays string, day time.Weekday) bool {
	if workDays == "" {
		workDays = DefaultWorkDays
	}
	iso := int(day)
	if iso == 0 {
		iso = 7
	}
	return strings.ContainsRune(workDays, rune('0'+iso))
}

// NormalizeWorkDays keeps the ISO weekday digits of a set once each, in
// order, and answers false when nothing is left.
func NormalizeWorkDays(raw string) (string, bool) {
	var out []byte
	for d := byte('1'); d <= '7'; d++ {
		if strings.IndexByte(raw, d) >= 0 {
			out = append(out, d)
		}
	}
	return string(out), len(out) > 0
}
