package db

import (
	"context"

	"github.com/aa-blinov/paratrack/internal/model"
)

// ListMemberPlanningSettings reads only capacity and working-time fields.
// Compensation and client rates never enter this read model.
func (d *DB) ListMemberPlanningSettings(ctx context.Context, teamID int64) ([]model.MemberPlanningSettings, error) {
	if teamID <= 0 {
		return nil, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx, `
		SELECT user_id, COALESCE(capacity_minutes, 0), COALESCE(admin_minutes, 0),
		       COALESCE(NULLIF(work_days, ''), '12345')
		FROM memberships WHERE team_id = ? ORDER BY user_id`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.MemberPlanningSettings{}
	for rows.Next() {
		var item model.MemberPlanningSettings
		if err := rows.Scan(&item.UserID, &item.CapacityMinutes, &item.AdminMinutes, &item.WorkDays); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
