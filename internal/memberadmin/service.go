// Package memberadmin assembles the scoped read model for team member
// administration without coupling the teams and payroll workflows.
package memberadmin

import (
	"context"
	"errors"
	"fmt"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/depcheck"
	"github.com/aa-blinov/paratrack/internal/model"
)

type MemberReader interface {
	Members(context.Context, int64) ([]model.TeamMember, error)
}

type PayrollSettingsReader interface {
	MemberSettings(context.Context, int64) ([]model.MemberPayrollSettings, error)
}

// FormerMemberReader lists the people who left the workspace (ADM-04).
type FormerMemberReader interface {
	FormerMembers(context.Context, int64) ([]model.FormerMember, error)
}

type MemberPlanningReader interface {
	ListMemberPlanningSettings(context.Context, int64) ([]model.MemberPlanningSettings, error)
}

type Dependencies struct {
	Members  MemberReader
	Payroll  PayrollSettingsReader
	Former   FormerMemberReader
	Planning MemberPlanningReader
}

type Service struct {
	members  MemberReader
	payroll  PayrollSettingsReader
	former   FormerMemberReader
	planning MemberPlanningReader
}

var ErrIncompleteDependencies = errors.New("member administration dependencies are incomplete")

func New(deps Dependencies) (*Service, error) {
	if depcheck.IsNil(deps.Members) || depcheck.IsNil(deps.Payroll) || depcheck.IsNil(deps.Former) {
		return nil, ErrIncompleteDependencies
	}
	return &Service{members: deps.Members, payroll: deps.Payroll, former: deps.Former, planning: deps.Planning}, nil
}

// Planning returns capacity and working days without compensation fields.
func (s *Service) Planning(ctx context.Context, teamID int64) ([]model.MemberPlanningSettings, error) {
	if teamID <= 0 || s.planning == nil {
		return nil, model.ErrNotFound
	}
	return s.planning.ListMemberPlanningSettings(ctx, teamID)
}

func (s *Service) Management(ctx context.Context, teamID int64) (appmodel.TeamMemberManagementSnapshot, error) {
	if teamID <= 0 {
		return appmodel.TeamMemberManagementSnapshot{}, model.ErrNotFound
	}
	members, err := s.members.Members(ctx, teamID)
	if err != nil {
		return appmodel.TeamMemberManagementSnapshot{}, fmt.Errorf("list team members: %w", err)
	}
	paySettings, err := s.payroll.MemberSettings(ctx, teamID)
	if err != nil {
		return appmodel.TeamMemberManagementSnapshot{}, fmt.Errorf("load team member payroll settings: %w", err)
	}
	former, err := s.former.FormerMembers(ctx, teamID)
	if err != nil {
		return appmodel.TeamMemberManagementSnapshot{}, fmt.Errorf("list former team members: %w", err)
	}
	return appmodel.TeamMemberManagementSnapshot{Members: members, PaySettings: paySettings, Former: former}, nil
}
