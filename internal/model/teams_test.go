package model

import "testing"

func TestProjectManagerCapabilitiesExcludeMoney(t *testing.T) {
	role := TeamRoleProjectManager
	if !role.CanReadTeam() || !role.CanPlan() || !role.TracksTime() {
		t.Fatal("project manager must read and plan team work and track their own time")
	}
	if role.CanManage() || role.CanReadFinance() || role.ReadOnly() {
		t.Fatal("project manager must not manage money, read finance or become read-only")
	}
	if role.CanReadOwnPay() {
		t.Fatal("project manager must not read their own payroll lines")
	}
}

func TestExistingRoleCapabilitiesStayStable(t *testing.T) {
	for _, role := range []TeamRole{TeamRoleOwner, TeamRoleAdmin} {
		if !role.CanManage() || !role.CanReadFinance() || !role.CanReadTeam() || !role.CanPlan() {
			t.Fatalf("%s lost management capabilities", role)
		}
	}
	if !TeamRoleAccountant.CanReadFinance() || TeamRoleAccountant.CanManage() || TeamRoleAccountant.CanPlan() {
		t.Fatal("accountant capabilities changed")
	}
	if TeamRoleMember.CanReadTeam() || TeamRoleMember.CanPlan() || TeamRoleMember.CanReadFinance() {
		t.Fatal("member capabilities changed")
	}
	if !TeamRoleViewer.ReadOnly() || TeamRoleViewer.TracksTime() || TeamRoleViewer.CanPlan() {
		t.Fatal("viewer capabilities changed")
	}
}
